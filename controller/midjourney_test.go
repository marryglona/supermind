package controller

import (
	"context"
	"errors"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// A Midjourney poll that cannot resolve a task's channel fails and refunds the
// task only when the database confirms the channel is gone. A failed lookup or
// a channel this node has not cached yet leaves the task pending and charged.
// A task upstream accepted without an ID can never be polled, so it fails and
// is refunded once as well.
// Set TEST_TASK_DB_DIALECT plus TEST_MYSQL_DSN or TEST_POSTGRES_DSN to run it
// on MySQL or PostgreSQL.
func TestMidjourneyPollMissingChannel(t *testing.T) {
	const channelID, chargedQuota, initialUserQuota = 987654, 100, 900
	const failReason = "Failed to get the channel information. Please contact the administrator"

	cases := []struct {
		name               string
		withoutMjID        bool
		channelInDB        bool
		memoryCache        bool
		failChannelLookup  bool
		wantStatus         string
		wantProgress       string
		wantFailReason     string
		wantTaskQuota      int
		wantUserQuota      int
		wantRefundLogCount int64
	}{
		{
			name:               "deleted channel fails and refunds once",
			wantStatus:         "FAILURE",
			wantProgress:       "100%",
			wantFailReason:     failReason,
			wantTaskQuota:      0,
			wantUserQuota:      initialUserQuota + chargedQuota,
			wantRefundLogCount: 1,
		},
		{
			name:               "task without upstream ID fails and refunds once",
			withoutMjID:        true,
			channelInDB:        true,
			wantStatus:         "FAILURE",
			wantProgress:       "100%",
			wantFailReason:     "Upstream returned no task ID",
			wantTaskQuota:      0,
			wantUserQuota:      initialUserQuota + chargedQuota,
			wantRefundLogCount: 1,
		},
		{
			name:              "transient lookup error leaves task pending",
			channelInDB:       true,
			failChannelLookup: true,
			wantStatus:        "IN_PROGRESS",
			wantProgress:      "10%",
			wantTaskQuota:     chargedQuota,
			wantUserQuota:     initialUserQuota,
		},
		{
			name:          "channel missing from memory cache leaves task pending",
			channelInDB:   true,
			memoryCache:   true,
			wantStatus:    "IN_PROGRESS",
			wantProgress:  "10%",
			wantTaskQuota: chargedQuota,
			wantUserQuota: initialUserQuota,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, dialect := openTaskDialectDatabase(t, &model.User{}, &model.Channel{}, &model.Midjourney{}, &model.Log{})
			oldDB, oldLogDB := model.DB, model.LOG_DB
			oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
			oldRedis, oldMemory, oldBatch := common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled
			model.DB, model.LOG_DB = db, db
			common.SetDatabaseTypes(dialect, dialect)
			common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled = false, tc.memoryCache, false
			t.Cleanup(func() {
				model.DB, model.LOG_DB = oldDB, oldLogDB
				common.SetDatabaseTypes(oldMain, oldLog)
				common.RedisEnabled, common.MemoryCacheEnabled, common.BatchUpdateEnabled = oldRedis, oldMemory, oldBatch
			})

			user := &model.User{Username: "mj_poll_user", Quota: initialUserQuota, Status: common.UserStatusEnabled}
			require.NoError(t, db.Create(user).Error)
			if tc.channelInDB {
				require.NoError(t, db.Create(&model.Channel{Id: channelID, Name: "mj", Key: "sk-mj", Status: common.ChannelStatusEnabled}).Error)
			}
			task := &model.Midjourney{UserId: user.Id, Action: "IMAGINE", MjId: "mj-missing-channel", Status: "IN_PROGRESS", Progress: "10%", ChannelId: channelID, Quota: chargedQuota, SubmitTime: 1}
			if tc.withoutMjID {
				task.MjId = ""
			}
			require.NoError(t, db.Create(task).Error)
			if tc.failChannelLookup {
				require.NoError(t, db.Callback().Query().Before("gorm:query").Register("test:fail-channel-lookup", func(tx *gorm.DB) {
					if tx.Statement.Schema != nil && tx.Statement.Schema.Name == "Channel" {
						_ = tx.AddError(errors.New("transient channel lookup failure"))
					}
				}))
			}

			// A second pass must not refund a task the first pass already ended.
			runMidjourneyTaskUpdateOnce(context.Background(), nil)
			runMidjourneyTaskUpdateOnce(context.Background(), nil)

			var gotTask model.Midjourney
			require.NoError(t, db.First(&gotTask, task.Id).Error)
			assert.Equal(t, tc.wantStatus, gotTask.Status)
			assert.Equal(t, tc.wantProgress, gotTask.Progress)
			assert.Equal(t, tc.wantFailReason, gotTask.FailReason)
			assert.Equal(t, tc.wantTaskQuota, gotTask.Quota)
			var gotUser model.User
			require.NoError(t, db.First(&gotUser, user.Id).Error)
			assert.Equal(t, tc.wantUserQuota, gotUser.Quota)
			var refundLogs int64
			require.NoError(t, db.Model(&model.Log{}).Where("type = ?", model.LogTypeRefund).Count(&refundLogs).Error)
			assert.Equal(t, tc.wantRefundLogCount, refundLogs)
		})
	}
}

package model

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestBillingAdjustmentsDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "sqlite":
				driver = sqlite.Open(filepath.Join(t.TempDir(), "quota.db") + "?_pragma=journal_mode(WAL)")
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "billing_adjust_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			oldDB, oldType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			tables := []any{&UserSubscription{}, &SubscriptionPreConsumeRecord{}, &SubscriptionPlan{}, &User{}, &Token{}}
			t.Cleanup(func() {
				DB = oldDB
				common.SetMainDatabaseType(oldType)
				assert.NoError(t, db.Migrator().DropTable(tables...))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(tables...))
			versionQuery := "SELECT version()"
			if dialect == "sqlite" {
				versionQuery = "SELECT sqlite_version()"
			}
			var version string
			require.NoError(t, db.Raw(versionQuery).Scan(&version).Error)
			t.Logf("database version: %s", version)
			t.Run("refund_rollback_and_retry", testSubscriptionRefundRollback)
			t.Run("quota_rows", testQuotaAdjustmentRows)
			t.Run("subscription_settle_overuse", testSubscriptionSettleOveruse)
			for _, mode := range []string{"direct", "batch"} {
				t.Run(mode, func(t *testing.T) {
					resetBatchUpdateTestState(t)
					common.BatchUpdateEnabled = mode == "batch"
					testQuotaWriteBoundaries(t)
				})
			}
		})
	}
}

func testQuotaWriteBoundaries(t *testing.T) {
	useUserCacheMiniRedis(t)
	user := createReserveTestUser(t, 100)
	token := createReserveTestToken(t, 100)
	require.NoError(t, populateUserCache(user))
	_, err := cacheInitToken(token)
	require.NoError(t, err)

	writeFailure := errors.New("write rejected")
	fail := true
	require.NoError(t, DB.Callback().Update().Before("gorm:update").Register("test:reject_quota_write", func(tx *gorm.DB) {
		if fail {
			_ = tx.AddError(writeFailure)
		}
	}))
	t.Cleanup(func() { assert.NoError(t, DB.Callback().Update().Remove("test:reject_quota_write")) })
	assert.ErrorIs(t, DecreaseUserQuota(user.Id, 7, false), writeFailure)
	assert.ErrorIs(t, IncreaseUserQuota(user.Id, 3, false), writeFailure)
	assert.ErrorIs(t, DecreaseTokenQuota(token.Id, token.Key, 9), writeFailure)
	assert.ErrorIs(t, IncreaseTokenQuota(token.Id, token.Key, 2), writeFailure)
	reserved, err := TryReserveUserQuota(user.Id, 11)
	assert.False(t, reserved)
	assert.ErrorIs(t, err, writeFailure)
	for _, unlimited := range []bool{false, true} {
		reserved, err = TryReserveTokenQuota(token.Id, token.Key, 13, unlimited)
		assert.False(t, reserved)
		assert.ErrorIs(t, err, writeFailure)
	}
	cachedUser, err := cacheGetUserBase(user.Id)
	require.NoError(t, err)
	assert.Equal(t, 100, cachedUser.Quota)
	cachedToken, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	assert.Equal(t, 100, cachedToken.RemainQuota)
	assert.Zero(t, cachedToken.UsedQuota)

	fail = false
	require.NoError(t, DecreaseUserQuota(user.Id, 7, false))
	require.NoError(t, IncreaseUserQuota(user.Id, 3, false))
	require.NoError(t, DecreaseTokenQuota(token.Id, token.Key, 9))
	require.NoError(t, IncreaseTokenQuota(token.Id, token.Key, 2))
	reserved, err = TryReserveUserQuota(user.Id, 11)
	require.NoError(t, err)
	require.True(t, reserved)
	for _, unlimited := range []bool{false, true} {
		reserved, err = TryReserveTokenQuota(token.Id, token.Key, 13, unlimited)
		require.NoError(t, err)
		require.True(t, reserved)
	}
	// The SQL state already includes every acknowledged change before any flush.
	// Flushing afterwards must not replay either rejected or committed money.
	for range 2 {
		assert.Equal(t, 85, getUserQuotaFromDB(t, user.Id))
		saved := getTokenFromDB(t, token.Id)
		assert.Equal(t, 67, saved.RemainQuota)
		assert.Equal(t, 33, saved.UsedQuota)
		batchUpdate()
	}

	// Model a lost acknowledgement *after* the database committed. The caller
	// cannot infer rollback from the error; the worker must never retry it.
	ackLost := errors.New("commit acknowledgement lost")
	require.NoError(t, DB.Callback().Update().After("gorm:commit_or_rollback_transaction").Register("test:lose_quota_ack", func(tx *gorm.DB) {
		_ = tx.AddError(ackLost)
	}))
	t.Cleanup(func() { assert.NoError(t, DB.Callback().Update().Remove("test:lose_quota_ack")) })
	assert.ErrorIs(t, DecreaseUserQuota(user.Id, 5, false), ackLost)
	assert.ErrorIs(t, DecreaseTokenQuota(token.Id, token.Key, 4), ackLost)
	batchUpdate()
	assert.Equal(t, 80, getUserQuotaFromDB(t, user.Id))
	saved := getTokenFromDB(t, token.Id)
	assert.Equal(t, 63, saved.RemainQuota)
	assert.Equal(t, 37, saved.UsedQuota)
}

func testSubscriptionRefundRollback(t *testing.T) {
	sub := UserSubscription{AmountUsed: 70, AmountTotal: 100}
	require.NoError(t, DB.Create(&sub).Error)
	record := SubscriptionPreConsumeRecord{RequestId: "refund-test", UserSubscriptionId: sub.Id, PreConsumed: 20, Status: "consumed"}
	require.NoError(t, DB.Create(&record).Error)

	writeFailure := errors.New("refund marker write failed")
	fail := true
	require.NoError(t, DB.Callback().Update().Before("gorm:update").Register("test:fail_refund_marker", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Model.(*SubscriptionPreConsumeRecord); ok && fail {
			_ = tx.AddError(writeFailure)
		}
	}))
	require.ErrorIs(t, RefundSubscriptionPreConsume(record.RequestId), writeFailure)
	require.NoError(t, DB.First(&sub, sub.Id).Error)
	require.NoError(t, DB.First(&record, record.Id).Error)
	assert.EqualValues(t, 70, sub.AmountUsed)
	assert.Equal(t, "consumed", record.Status)

	fail = false
	for range 2 { // Successful retry, then replay of the same request.
		require.NoError(t, RefundSubscriptionPreConsume(record.RequestId))
		require.NoError(t, DB.First(&sub, sub.Id).Error)
		require.NoError(t, DB.First(&record, record.Id).Error)
		assert.EqualValues(t, 50, sub.AmountUsed)
		assert.Equal(t, "refunded", record.Status)
	}
}

func testQuotaAdjustmentRows(t *testing.T) {
	user := User{Username: "quota-row", Quota: common.MaxWalletQuota}
	require.NoError(t, DB.Create(&user).Error)
	token := createReserveTestToken(t, 20)
	assert.ErrorIs(t, IncreaseUserQuota(user.Id, 1, true), ErrWalletQuotaLimitExceeded)
	require.NoError(t, IncreaseUserQuota(user.Id, 0, true))
	require.NoError(t, DecreaseUserQuota(user.Id, 0, true))
	require.NoError(t, DecreaseUserQuota(user.Id, 2, true))
	require.NoError(t, IncreaseUserQuota(user.Id, 1, true))
	assert.Equal(t, int(common.MaxWalletQuota)-1, getUserQuotaFromDB(t, user.Id))
	require.NoError(t, DecreaseTokenQuota(token.Id, token.Key, 2))
	require.NoError(t, IncreaseTokenQuota(token.Id, token.Key, 1))
	require.NoError(t, IncreaseTokenQuota(token.Id, token.Key, 0))
	require.NoError(t, DecreaseTokenQuota(token.Id, token.Key, 0))
	saved := getTokenFromDB(t, token.Id)
	assert.Equal(t, 19, saved.RemainQuota)
	assert.Equal(t, 1, saved.UsedQuota)

	require.NoError(t, DB.Delete(&user).Error)
	require.NoError(t, DB.Delete(&token).Error)
	assert.ErrorIs(t, IncreaseUserQuota(user.Id, 1, true), gorm.ErrRecordNotFound)
	assert.ErrorIs(t, DecreaseUserQuota(user.Id, 1, true), gorm.ErrRecordNotFound)
	assert.ErrorIs(t, IncreaseTokenQuota(token.Id, token.Key, 1), gorm.ErrRecordNotFound)
	assert.ErrorIs(t, DecreaseTokenQuota(token.Id, token.Key, 1), gorm.ErrRecordNotFound)
}

// Settlement past a subscription's total is never dropped: a wallet-overflow
// subscription takes what the wallet balance covers, the rest is overuse, and
// both reset paths keep overuse beyond the allowances of the passed periods.
func testSubscriptionSettleOveruse(t *testing.T) {
	plan := SubscriptionPlan{Id: 9701, Title: "overuse", TotalAmount: 100, QuotaResetPeriod: SubscriptionResetCustom, QuotaResetCustomSeconds: 3600}
	require.NoError(t, DB.Create(&plan).Error)
	now := GetDBTimestamp()

	// Wallet overflow: the part past the plan total is charged to the wallet in full, into debt if needed.
	user := createReserveTestUser(t, 30)
	sub := UserSubscription{UserId: user.Id, PlanId: plan.Id, AmountTotal: 100, AmountUsed: 90, AllowWalletOverflow: true, Status: "active", StartTime: now - 60, EndTime: now + 86400}
	require.NoError(t, DB.Create(&sub).Error)
	assert.Error(t, ReserveUserSubscriptionDelta(sub.Id, 20))
	charged, err := PostConsumeUserSubscriptionDelta(sub.Id, 50)
	require.NoError(t, err)
	assert.EqualValues(t, 40, charged)
	assert.Equal(t, -10, getUserQuotaFromDB(t, user.Id))
	require.NoError(t, DB.First(&sub, sub.Id).Error)
	assert.EqualValues(t, 100, sub.AmountUsed)
	// A refund on a full subscription is never refused.
	charged, err = PostConsumeUserSubscriptionDelta(sub.Id, -5)
	require.NoError(t, err)
	assert.Zero(t, charged)
	require.NoError(t, DB.First(&sub, sub.Id).Error)
	assert.EqualValues(t, 95, sub.AmountUsed)

	// Without wallet overflow the excess stays on the subscription, and a reset carries it over.
	strictUser := createReserveTestUser(t, 30)
	strict := UserSubscription{UserId: strictUser.Id, PlanId: plan.Id, AmountTotal: 100, AmountUsed: 90, Status: "active", StartTime: now - 60, EndTime: now + 86400}
	require.NoError(t, DB.Create(&strict).Error)
	charged, err = PostConsumeUserSubscriptionDelta(strict.Id, 20)
	require.NoError(t, err)
	assert.Zero(t, charged)
	assert.Equal(t, 30, getUserQuotaFromDB(t, strictUser.Id))
	require.NoError(t, DB.First(&strict, strict.Id).Error)
	assert.EqualValues(t, 110, strict.AmountUsed)
	_, err = AdminResetUserSubscriptionsByPlan(strictUser.Id, plan.Id, false)
	require.NoError(t, err)
	require.NoError(t, DB.First(&strict, strict.Id).Error)
	assert.EqualValues(t, 10, strict.AmountUsed)

	// Three reset boundaries have passed: 350 used leaves 50 owed in the new period.
	other := createReserveTestUser(t, 0)
	lagging := UserSubscription{UserId: other.Id, PlanId: plan.Id, AmountTotal: 100, AmountUsed: 350, Status: "active", StartTime: now - 4*3600, EndTime: now + 86400,
		LastResetTime: now - 3*3600 - 10, NextResetTime: now - 2*3600 - 10}
	require.NoError(t, DB.Create(&lagging).Error)
	_, err = PreConsumeUserSubscription("overuse-carry-1", other.Id, "m", 0, 51)
	require.Error(t, err)
	res, err := PreConsumeUserSubscription("overuse-carry-2", other.Id, "m", 0, 50)
	require.NoError(t, err)
	assert.EqualValues(t, 50, res.AmountUsedBefore)
	assert.EqualValues(t, 100, res.AmountUsedAfter)
}

func createReserveTestUser(t *testing.T, quota int) User {
	t.Helper()
	user := User{
		Username:    "reserve-user-" + common.GetRandomString(6),
		Password:    "unused-password-hash",
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		Group:       "default",
		AuthVersion: 1,
		Quota:       quota,
		AffCode:     "reserve-aff-" + common.GetRandomString(8),
	}
	require.NoError(t, DB.Create(&user).Error)
	return user
}

func createReserveTestToken(t *testing.T, remainQuota int) Token {
	t.Helper()
	token := Token{
		UserId:      1,
		Key:         "reserve-token-" + common.GetRandomString(8),
		Name:        "reserve-test",
		Status:      common.TokenStatusEnabled,
		ExpiredTime: -1,
		RemainQuota: remainQuota,
	}
	require.NoError(t, token.Insert())
	return token
}

func getUserQuotaFromDB(t *testing.T, id int) int {
	t.Helper()
	var user User
	require.NoError(t, DB.Select("quota").First(&user, id).Error)
	return user.Quota
}

func getTokenFromDB(t *testing.T, id int) Token {
	t.Helper()
	var token Token
	require.NoError(t, DB.First(&token, id).Error)
	return token
}

func resetBatchUpdateTestState(t *testing.T) {
	t.Helper()
	oldBatchEnabled := common.BatchUpdateEnabled
	common.BatchUpdateEnabled = false
	for i := range BatchUpdateTypeCount {
		batchUpdateLocks[i].Lock()
		batchUpdateStores[i] = make(map[int]int)
		batchUpdateLocks[i].Unlock()
	}
	t.Cleanup(func() {
		common.BatchUpdateEnabled = oldBatchEnabled
		for i := range BatchUpdateTypeCount {
			batchUpdateLocks[i].Lock()
			batchUpdateStores[i] = make(map[int]int)
			batchUpdateLocks[i].Unlock()
		}
	})
}

func TestTryReserveQuotaWithoutRedis(t *testing.T) {
	truncateTables(t)
	resetBatchUpdateTestState(t)

	user := createReserveTestUser(t, 100)
	reserved, err := TryReserveUserQuota(user.Id, 60)
	require.NoError(t, err)
	assert.True(t, reserved)
	assert.Equal(t, 40, getUserQuotaFromDB(t, user.Id))

	reserved, err = TryReserveUserQuota(user.Id, 41)
	require.NoError(t, err)
	assert.False(t, reserved)
	assert.Equal(t, 40, getUserQuotaFromDB(t, user.Id))

	token := createReserveTestToken(t, 80)
	reserved, err = TryReserveTokenQuota(token.Id, token.Key, 25, false)
	require.NoError(t, err)
	assert.True(t, reserved)
	reloaded := getTokenFromDB(t, token.Id)
	assert.Equal(t, 55, reloaded.RemainQuota)
	assert.Equal(t, 25, reloaded.UsedQuota)

	reserved, err = TryReserveTokenQuota(token.Id, token.Key, 56, false)
	require.NoError(t, err)
	assert.False(t, reserved)
	assert.Equal(t, 55, getTokenFromDB(t, token.Id).RemainQuota)
}

func TestRedisBatchReserveUsesCommittedBalance(t *testing.T) {
	truncateTables(t)
	resetBatchUpdateTestState(t)
	useUserCacheMiniRedis(t)
	common.BatchUpdateEnabled = true

	user := createReserveTestUser(t, 10)
	require.NoError(t, populateUserCache(user))
	reserved, err := TryReserveUserQuota(user.Id, 8)
	require.NoError(t, err)
	assert.True(t, reserved)
	assert.Equal(t, 2, getUserQuotaFromDB(t, user.Id))
	cachedUser, err := GetUserCache(user.Id)
	require.NoError(t, err)
	assert.Equal(t, 2, cachedUser.Quota)
	require.NoError(t, common.RDB.HSet(t.Context(), getUserCacheKey(user.Id), "Quota", user.Quota).Err())

	reserved, err = TryReserveUserQuota(user.Id, 3)
	require.NoError(t, err)
	assert.False(t, reserved, "stale Redis balance must not authorize a second spend")

	token := createReserveTestToken(t, 9)
	reserved, err = TryReserveTokenQuota(token.Id, token.Key, 7, false)
	require.NoError(t, err)
	assert.True(t, reserved)
	_, err = cacheInitToken(token) // Redis holds the pre-reservation snapshot.
	require.NoError(t, err)
	reserved, err = TryReserveTokenQuota(token.Id, token.Key, 3, false)
	require.NoError(t, err)
	assert.False(t, reserved)
	assert.Equal(t, 2, getTokenFromDB(t, token.Id).RemainQuota)

	batchUpdate()
	assert.Equal(t, 2, getUserQuotaFromDB(t, user.Id))
	reloadedToken := getTokenFromDB(t, token.Id)
	assert.Equal(t, 2, reloadedToken.RemainQuota)
	assert.Equal(t, 7, reloadedToken.UsedQuota)
}

func TestBatchModePersistsTwoMaximumRequestCharges(t *testing.T) {
	truncateTables(t)
	resetBatchUpdateTestState(t)
	common.BatchUpdateEnabled = true

	user := createReserveTestUser(t, common.MaxQuota*2+100)
	require.NoError(t, DecreaseUserQuota(user.Id, common.MaxQuota, false))
	require.NoError(t, DecreaseUserQuota(user.Id, common.MaxQuota, false))

	assert.Equal(t, 100, getUserQuotaFromDB(t, user.Id))
}

func TestBatchBalancesSurviveProcessExitBeforeFlush(t *testing.T) {
	const childArg = "--write-quota-and-exit"
	if os.Args[len(os.Args)-1] == childArg {
		db, err := gorm.Open(sqlite.Open("crash.db?mode=rw"), &gorm.Config{})
		require.NoError(t, err)
		DB = db
		common.BatchUpdateEnabled = true
		require.NoError(t, DecreaseUserQuota(1, 7, false))
		require.NoError(t, DecreaseTokenQuota(1, "crash-test", 9))
		UpdateUserUsedQuotaAndRequestCount(1, 7)
		os.Exit(0) // No graceful shutdown, deferred cleanup or batch flush.
	}
	path := filepath.Join(t.TempDir(), "crash.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&User{}, &Token{}))
	user := User{Id: 1, Username: "crash-user", Quota: 100}
	token := Token{Id: 1, Key: "crash-test", RemainQuota: 100}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&token).Error)
	binary, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), binary, "-test.run=^TestBatchBalancesSurviveProcessExitBeforeFlush$", "--", childArg)
	cmd.Dir = filepath.Dir(path)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", output)
	require.NoError(t, db.First(&user, user.Id).Error)
	require.NoError(t, db.First(&token, token.Id).Error)
	assert.Equal(t, 93, user.Quota)
	assert.Zero(t, user.RequestCount)
	assert.Zero(t, user.UsedQuota)
	assert.Equal(t, 91, token.RemainQuota)
	assert.Equal(t, 9, token.UsedQuota)
}

func TestBatchUpdateAccumulatorSaturatesOverflow(t *testing.T) {
	resetBatchUpdateTestState(t)

	addNewRecord(BatchUpdateTypeUsedQuota, 1, math.MaxInt)
	addNewRecord(BatchUpdateTypeUsedQuota, 1, 1)
	assert.Equal(t, math.MaxInt, batchUpdateStores[BatchUpdateTypeUsedQuota][1])

	addNewRecord(BatchUpdateTypeUsedQuota, 2, math.MinInt)
	addNewRecord(BatchUpdateTypeUsedQuota, 2, -1)
	assert.Equal(t, math.MinInt, batchUpdateStores[BatchUpdateTypeUsedQuota][2])
}

func TestReserveSucceedsWhenPostCommitInvalidationFails(t *testing.T) {
	truncateTables(t)
	resetBatchUpdateTestState(t)
	server := useUserCacheMiniRedis(t)

	user := createReserveTestUser(t, 20)
	require.NoError(t, populateUserCache(user))
	server.Close()

	reserved, err := TryReserveUserQuota(user.Id, 5)
	require.NoError(t, err)
	assert.True(t, reserved)
	assert.Equal(t, 15, getUserQuotaFromDB(t, user.Id))

	reserved, err = TryReserveUserQuota(user.Id, 16)
	require.NoError(t, err)
	assert.False(t, reserved)
	assert.Equal(t, 15, getUserQuotaFromDB(t, user.Id))
}

func TestDeletedBalancesCannotReserveFromStaleCache(t *testing.T) {
	truncateTables(t)
	resetBatchUpdateTestState(t)
	useUserCacheMiniRedis(t)

	user := createReserveTestUser(t, 10)
	require.NoError(t, populateUserCache(user))
	require.NoError(t, DB.Delete(&user).Error)

	reserved, err := TryReserveUserQuota(user.Id, 6)
	assert.False(t, reserved)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	cached, cacheErr := cacheGetUserBase(user.Id)
	require.NoError(t, cacheErr)
	assert.Equal(t, 10, cached.Quota)

	token := createReserveTestToken(t, 12)
	_, err = GetTokenByKey(token.Key, true)
	require.NoError(t, err)
	require.NoError(t, DB.Delete(&token).Error)
	reserved, err = TryReserveTokenQuota(token.Id, token.Key, 7, false)
	assert.False(t, reserved)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
	cachedToken, cacheErr := cacheGetTokenByKey(token.Key)
	require.NoError(t, cacheErr)
	assert.Equal(t, 12, cachedToken.RemainQuota)
	assert.Zero(t, cachedToken.UsedQuota)
}

func TestTokenCacheInitPreservesLiveQuotaAndFenceBlocksStaleSnapshot(t *testing.T) {
	truncateTables(t)
	resetBatchUpdateTestState(t)
	server := useUserCacheMiniRedis(t)

	token := createReserveTestToken(t, 100)
	loaded, err := GetTokenByKey(token.Key, true)
	require.NoError(t, err)
	stale := *loaded

	require.NoError(t, common.RDB.HSet(t.Context(), getTokenCacheKey(token.Key), "RemainQuota", 30, "UsedQuota", 70).Err())

	// Only refresh the TTL on an existing hash; a database snapshot must not overwrite a balance reduced by an atomic reservation.
	code, err := cacheInitToken(stale)
	require.NoError(t, err)
	assert.Equal(t, 2, code)
	cached, err := cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	assert.Equal(t, 30, cached.RemainQuota)

	// During an update, the fence evicts the cache entry and blocks stale snapshots held by concurrent readers.
	require.NoError(t, invalidateTokenCacheForMutation(token.Key))
	code, err = cacheInitToken(stale)
	require.NoError(t, err)
	assert.Zero(t, code, "the pre-mutation snapshot must not be published while fenced")
	_, err = cacheGetTokenByKey(token.Key)
	assert.Error(t, err)

	// Once the fence expires, the cache can be populated from the database again.
	server.FastForward(time.Duration(tokenCacheFenceSeconds+1) * time.Second)
	fresh, err := GetTokenByKey(token.Key, false)
	require.NoError(t, err)
	assert.Equal(t, 100, fresh.RemainQuota)
	cached, err = cacheGetTokenByKey(token.Key)
	require.NoError(t, err)
	assert.Equal(t, 100, cached.RemainQuota)
}

// Cache-integrity tests exercise hashes populated by older Redis-first nodes.
// Keep their legacy reservation script in the fixture, outside the billing path.
func cacheTryReserveTokenQuota(id int, key string, amount int64) (cacheQuotaResult, error) {
	const script = `
if tonumber(redis.call('HGET', KEYS[1], 'Id') or '0') ~= tonumber(ARGV[2])
  or redis.call('HEXISTS', KEYS[1], 'RemainQuota') == 0
  or redis.call('HEXISTS', KEYS[1], 'UsedQuota') == 0 then
  return -1
end
local remain = tonumber(redis.call('HGET', KEYS[1], 'RemainQuota'))
if remain == nil or remain < tonumber(ARGV[1]) then
  return 0
end
redis.call('HINCRBY', KEYS[1], 'RemainQuota', -tonumber(ARGV[1]))
redis.call('HINCRBY', KEYS[1], 'UsedQuota', tonumber(ARGV[1]))
redis.call('HSET', KEYS[1], 'AccessedTime', ARGV[3])
return 1`
	result, err := common.RDB.Eval(context.Background(), script, []string{getTokenCacheKey(key)}, amount, id, common.GetTimestamp()).Int()
	return quotaResultFromLua(result, err)
}

// TestConcurrentBillingWritesDatabaseMatrix races billing writes on MySQL and
// PostgreSQL through a pool of several connections, where SQLite's single
// test connection would serialize them: each contract holds only through its
// row lock or conditional update.
func TestConcurrentBillingWritesDatabaseMatrix(t *testing.T) {
	for _, dialect := range []string{"mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector
			switch dialect {
			case "mysql":
				dsn := os.Getenv("TEST_MYSQL_DSN")
				if dsn == "" {
					t.Skip("TEST_MYSQL_DSN is not configured")
				}
				driver = mysql.Open(dsn)
			case "postgres":
				dsn := os.Getenv("TEST_POSTGRES_DSN")
				if dsn == "" {
					t.Skip("TEST_POSTGRES_DSN is not configured")
				}
				driver = postgres.Open(dsn)
			}
			db, err := gorm.Open(driver, &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "concurrent_billing_test_"}})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(8)
			previousDB, previousType := DB, common.MainDatabaseType()
			DB = db
			common.SetMainDatabaseType(common.DatabaseType(dialect))
			tables := []any{&User{}, &Token{}, &Task{}, &TopUp{}, &SubscriptionPlan{}, &UserSubscription{}, &SubscriptionPreConsumeRecord{}}
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousType)
				assert.NoError(t, db.Migrator().DropTable(tables...))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.Migrator().DropTable(tables...))
			require.NoError(t, db.AutoMigrate(tables...))
			var version string
			require.NoError(t, db.Raw("SELECT version()").Scan(&version).Error)
			t.Logf("database version: %s", version)

			t.Run("quota reservations stop at the balance", testConcurrentQuotaReservations)
			t.Run("one task status update wins", testConcurrentTaskStatusUpdate)
			t.Run("an order is credited once", testConcurrentRecharge)
			t.Run("subscription reservations stop at the total", testConcurrentSubscriptionPreConsume)
			t.Run("overflow settlement releases the subscription before the wallet", testSubscriptionOverflowSettleLockOrder)
		})
	}
}

// raceConcurrently runs attempt n times at once and returns how many succeeded.
func raceConcurrently(t *testing.T, n int, attempt func(i int) (bool, error)) int {
	t.Helper()
	start := make(chan struct{})
	var succeeded atomic.Int32
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			ok, err := attempt(i)
			assert.NoError(t, err)
			if ok {
				succeeded.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	return int(succeeded.Load())
}

func testConcurrentQuotaReservations(t *testing.T) {
	const balance, charge, attempts = 100, 10, 24
	user := createReserveTestUser(t, balance)
	assert.Equal(t, balance/charge, raceConcurrently(t, attempts, func(int) (bool, error) {
		return TryReserveUserQuota(user.Id, charge)
	}))
	assert.Zero(t, getUserQuotaFromDB(t, user.Id))

	token := createReserveTestToken(t, balance)
	assert.Equal(t, balance/charge, raceConcurrently(t, attempts, func(int) (bool, error) {
		return TryReserveTokenQuota(token.Id, token.Key, charge, false)
	}))
	var stored Token
	require.NoError(t, DB.First(&stored, token.Id).Error)
	assert.Zero(t, stored.RemainQuota)
	assert.Equal(t, balance, stored.UsedQuota)
}

func testConcurrentTaskStatusUpdate(t *testing.T) {
	task := Task{TaskID: "task_concurrent_winner", Status: TaskStatusInProgress, Quota: 1000, Data: json.RawMessage(`{}`)}
	task.CreatedAt, task.UpdatedAt = time.Now().Unix(), time.Now().Unix()
	require.NoError(t, DB.Create(&task).Error)
	assert.Equal(t, 1, raceConcurrently(t, 8, func(i int) (bool, error) {
		update := task
		update.Status, update.Progress, update.UpdatedAt = TaskStatusSuccess, "100%", time.Now().Unix()+int64(i)
		return update.UpdateWithStatus(TaskStatusInProgress)
	}))
	var stored Task
	require.NoError(t, DB.First(&stored, task.ID).Error)
	assert.EqualValues(t, TaskStatusSuccess, stored.Status)
}

func testConcurrentRecharge(t *testing.T) {
	user := createReserveTestUser(t, 0)
	topUp := TopUp{UserId: user.Id, Amount: 2, Money: 2, TradeNo: "concurrent-recharge", PaymentMethod: PaymentMethodStripe, PaymentProvider: PaymentProviderStripe, CreateTime: common.GetTimestamp(), Status: common.TopUpStatusPending}
	require.NoError(t, DB.Create(&topUp).Error)
	assert.Equal(t, 1, raceConcurrently(t, 8, func(int) (bool, error) {
		return Recharge(topUp.TradeNo, "customer", "127.0.0.1") == nil, nil
	}))
	assert.Equal(t, int(2*common.QuotaPerUnit), getUserQuotaFromDB(t, user.Id))
	require.NoError(t, DB.First(&topUp, topUp.Id).Error)
	assert.Equal(t, common.TopUpStatusSuccess, topUp.Status)
}

func testConcurrentSubscriptionPreConsume(t *testing.T) {
	const total, charge, attempts = 100, 10, 24
	plan := SubscriptionPlan{Title: "concurrent", TotalAmount: total, QuotaResetPeriod: SubscriptionResetNever}
	require.NoError(t, DB.Create(&plan).Error)
	sub := UserSubscription{UserId: 7, PlanId: plan.Id, AmountTotal: total, Status: "active", StartTime: time.Now().Unix(), EndTime: time.Now().Add(time.Hour).Unix()}
	require.NoError(t, DB.Create(&sub).Error)
	assert.Equal(t, total/charge, raceConcurrently(t, attempts, func(i int) (bool, error) {
		_, err := PreConsumeUserSubscription(fmt.Sprintf("concurrent-subscription-%d", i), sub.UserId, "model", 0, charge)
		return err == nil, nil
	}))
	require.NoError(t, DB.First(&sub, sub.Id).Error)
	assert.EqualValues(t, total, sub.AmountUsed)
	var records int64
	require.NoError(t, DB.Model(&SubscriptionPreConsumeRecord{}).Where("user_subscription_id = ? AND status = ?", sub.Id, "consumed").Count(&records).Error)
	assert.EqualValues(t, total/charge, records)
}

// Purchases lock the user row and then insert a subscription, while pre-consume range-locks the
// user's subscriptions. Settlement that waited for the user row while holding a subscription row
// would close a lock cycle with them, and MySQL rolls the settlement back. Overflow settlement must
// commit and release the subscription row before it charges the wallet.
func testSubscriptionOverflowSettleLockOrder(t *testing.T) {
	plan := SubscriptionPlan{Title: "overflow-lock-order", TotalAmount: 100, QuotaResetPeriod: SubscriptionResetNever}
	require.NoError(t, DB.Create(&plan).Error)
	user := createReserveTestUser(t, 1000)
	sub := UserSubscription{UserId: user.Id, PlanId: plan.Id, AmountTotal: 100, AmountUsed: 90, AllowWalletOverflow: true, Status: "active",
		StartTime: time.Now().Unix(), EndTime: time.Now().Add(time.Hour).Unix()}
	require.NoError(t, DB.Create(&sub).Error)

	// Hold the user row as a purchase does.
	tx := DB.Begin()
	require.NoError(t, tx.Error)
	committed := false
	t.Cleanup(func() {
		if !committed {
			tx.Rollback()
		}
	})
	var locked User
	require.NoError(t, lockForUpdate(tx).Where("id = ?", user.Id).First(&locked).Error)

	type settled struct {
		charged int64
		err     error
	}
	done := make(chan settled, 1)
	go func() {
		charged, err := PostConsumeUserSubscriptionDelta(sub.Id, 30)
		done <- settled{charged, err}
	}()

	// The capped subscription usage is committed while the wallet charge still waits for the user row.
	require.Eventually(t, func() bool {
		var probe UserSubscription
		return DB.Select("amount_used").First(&probe, sub.Id).Error == nil && probe.AmountUsed == 100
	}, 5*time.Second, 20*time.Millisecond, "settlement kept the subscription row until it could lock the user row")
	// The purchase side can take the subscription row next without a deadlock.
	var relocked UserSubscription
	require.NoError(t, lockForUpdate(tx).Where("id = ?", sub.Id).First(&relocked).Error)
	require.NoError(t, tx.Commit().Error)
	committed = true

	select {
	case result := <-done:
		require.NoError(t, result.err)
		assert.EqualValues(t, 20, result.charged)
	case <-time.After(10 * time.Second):
		t.Fatal("settlement did not finish after the user row was released")
	}
	assert.Equal(t, 980, getUserQuotaFromDB(t, user.Id))
}

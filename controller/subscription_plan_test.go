package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCreateSubscriptionPlanRespectsVisibility(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SubscriptionPlan{}, &model.SystemTask{}))
	for _, tc := range []struct {
		body    string
		enabled bool
	}{
		{`{"plan":{"title":"Draft","enabled":false}}`, false},
		{`{"plan":{"title":"Published"}}`, true},
	} {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		AdminCreateSubscriptionPlan(ctx)
		var result struct {
			Success bool
			Data    model.SubscriptionPlan
		}
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &result))
		require.True(t, result.Success, rec.Body.String())
		var plan model.SubscriptionPlan
		require.NoError(t, db.First(&plan, result.Data.Id).Error)
		require.Equal(t, tc.enabled, plan.Enabled)
		require.Equal(t, tc.enabled, result.Data.Enabled)
	}
}

func TestSubscriptionSelfDoesNotReportMissingHistoryAsEmpty(t *testing.T) {
	db := setupManageUserTestDB(t)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Set("id", 7)
	// This fixture has users but no subscription storage.
	GetSubscriptionSelf(ctx)
	var result struct {
		Success bool
		Message string
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &result))
	require.False(t, result.Success)
	require.NotEmpty(t, result.Message)
	require.NoError(t, db.AutoMigrate(&model.UserSubscription{}))
	rec = httptest.NewRecorder()
	ctx, _ = gin.CreateTestContext(rec)
	ctx.Set("id", 7)
	GetSubscriptionSelf(ctx)
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &result))
	require.True(t, result.Success)
}

func TestSearchUsersReportsAssignedSubscriptions(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SubscriptionPlan{}, &model.UserSubscription{}))
	for _, name := range []string{"member-one", "member-two"} {
		require.NoError(t, db.Create(&model.User{Username: name, AffCode: name, Password: "hash"}).Error)
	}
	plan := model.SubscriptionPlan{Title: "Team"}
	require.NoError(t, db.Create(&plan).Error)
	require.NoError(t, db.Create(&model.UserSubscription{UserId: 2, PlanId: plan.Id, Status: "active", EndTime: common.GetTimestamp() + 3600}).Error)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/user/search?keyword=member&active_subscription=true&page_size=1", nil)
	SearchUsers(ctx)
	var result struct {
		Success bool
		Data    struct {
			Total int
			Items []model.UserListItem
		}
	}
	require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &result))
	require.True(t, result.Success, rec.Body.String())
	require.Equal(t, 1, result.Data.Total)
	require.Len(t, result.Data.Items, 1)
	user := result.Data.Items[0]
	require.Equal(t, "member-two", user.Username)
	require.Len(t, user.ActiveSubscriptions, 1)
	require.Equal(t, plan.Title, user.ActiveSubscriptions[0].Title)
}

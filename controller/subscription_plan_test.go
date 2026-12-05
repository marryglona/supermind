package controller

import (
	"net/http"
	"net/http/httptest"
	"strconv"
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

// Admin subscription and manual top-up actions change a user's quota or group,
// so they follow the same role hierarchy as other user management: an admin
// cannot apply them to their own account or to another admin or root.
func TestAdminSubscriptionActionsRespectRoleHierarchy(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SubscriptionPlan{}, &model.UserSubscription{}, &model.TopUp{}))
	admin := model.User{Username: "sub-admin", AffCode: "sub-admin", Password: "hash", Role: common.RoleAdminUser, Status: common.UserStatusEnabled}
	root := model.User{Username: "sub-root", AffCode: "sub-root", Password: "hash", Role: common.RoleRootUser, Status: common.UserStatusEnabled}
	member := model.User{Username: "sub-member", AffCode: "sub-member", Password: "hash", Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
	for _, user := range []*model.User{&admin, &root, &member} {
		require.NoError(t, db.Create(user).Error)
	}
	plan := model.SubscriptionPlan{Title: "Grant", Enabled: true, DurationUnit: "month", DurationValue: 1, TotalAmount: 1000}
	require.NoError(t, db.Create(&plan).Error)
	rootSub := model.UserSubscription{UserId: root.Id, PlanId: plan.Id, Status: "active", EndTime: common.GetTimestamp() + 3600}
	require.NoError(t, db.Create(&rootSub).Error)
	require.NoError(t, db.Create(&model.TopUp{UserId: admin.Id, Amount: 10, Money: 10, TradeNo: "admin-own-order", PaymentProvider: model.PaymentProviderEpay, Status: common.TopUpStatusPending, CreateTime: common.GetTimestamp()}).Error)

	call := func(handler gin.HandlerFunc, param string, body string) bool {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Set("id", admin.Id)
		ctx.Set("role", common.RoleAdminUser)
		ctx.Params = gin.Params{{Key: "id", Value: param}}
		ctx.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		handler(ctx)
		var result struct{ Success bool }
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &result), rec.Body.String())
		return result.Success
	}
	bind := func(userId int) string {
		return `{"user_id":` + strconv.Itoa(userId) + `,"plan_id":` + strconv.Itoa(plan.Id) + `}`
	}
	planBody := `{"plan_id":` + strconv.Itoa(plan.Id) + `}`

	require.False(t, call(AdminBindSubscription, "", bind(admin.Id)), "admin binds a plan to themselves")
	require.False(t, call(AdminBindSubscription, "", bind(root.Id)), "admin binds a plan to root")
	require.False(t, call(AdminCreateUserSubscription, strconv.Itoa(admin.Id), planBody))
	require.False(t, call(AdminResetUserSubscriptionsByPlan, strconv.Itoa(root.Id), planBody))
	require.False(t, call(AdminInvalidateUserSubscription, strconv.Itoa(rootSub.Id), ""))
	require.False(t, call(AdminDeleteUserSubscription, strconv.Itoa(rootSub.Id), ""))
	require.False(t, call(AdminCompleteTopUp, "", `{"trade_no":"admin-own-order"}`))

	var subscriptions int64
	require.NoError(t, db.Model(&model.UserSubscription{}).Where("user_id = ?", admin.Id).Count(&subscriptions).Error)
	require.Zero(t, subscriptions)
	var stored model.UserSubscription
	require.NoError(t, db.First(&stored, rootSub.Id).Error)
	require.Equal(t, "active", stored.Status)
	require.Equal(t, common.TopUpStatusPending, model.GetTopUpByTradeNo("admin-own-order").Status)

	require.True(t, call(AdminBindSubscription, "", bind(member.Id)), "admin manages an ordinary user")
}

package model

import (
	"fmt"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func insertUsersForPaginationTest(t *testing.T, total int) {
	t.Helper()
	for id := 1; id <= total; id++ {
		user := &User{
			Id:          id,
			Username:    fmt.Sprintf("user%02d", id),
			Password:    "password123",
			DisplayName: fmt.Sprintf("User %02d", id),
			Email:       fmt.Sprintf("user%02d@example.com", id),
			Role:        common.RoleCommonUser,
			Status:      common.UserStatusEnabled,
			Group:       "default",
			AffCode:     fmt.Sprintf("aff%02d", id),
		}
		require.NoError(t, DB.Create(user).Error)
	}
}

func collectUserIDs(users []UserListItem) []int {
	ids := make([]int, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.Id)
	}
	return ids
}

func TestGetAllUsersSortsBeforePagination(t *testing.T) {
	truncateTables(t)
	insertUsersForPaginationTest(t, 42)

	pageOne, total, err := ListUsers(UserListFilters{}, &common.PageInfo{Page: 1, PageSize: 20}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20}, collectUserIDs(pageOne))

	pageTwo, total, err := ListUsers(UserListFilters{}, &common.PageInfo{Page: 2, PageSize: 20}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40}, collectUserIDs(pageTwo))

	pageThree, total, err := ListUsers(UserListFilters{}, &common.PageInfo{Page: 3, PageSize: 20}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{41, 42}, collectUserIDs(pageThree))
}

func TestSearchUsersSortsBeforePagination(t *testing.T) {
	truncateTables(t)
	insertUsersForPaginationTest(t, 42)

	users, total, err := ListUsers(UserListFilters{Keyword: "user"}, &common.PageInfo{Page: 2, PageSize: 20}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(42), total)
	assert.Equal(t, []int{21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40}, collectUserIDs(users))
}

func TestUserListActiveSubscriptions(t *testing.T) {
	truncateTables(t)
	insertUsersForPaginationTest(t, 5)
	plan := SubscriptionPlan{Title: "Team monthly"}
	require.NoError(t, DB.Create(&plan).Error)
	now := common.GetTimestamp()
	require.NoError(t, DB.Create(&[]UserSubscription{
		{UserId: 2, PlanId: plan.Id, Status: "active", EndTime: now + 3600},
		{UserId: 2, PlanId: 999, Status: "active", EndTime: now + 1800},
		{UserId: 3, PlanId: plan.Id, Status: "active", EndTime: now},
		{UserId: 4, PlanId: plan.Id, Status: "cancelled", EndTime: now + 3600},
		{UserId: 5, PlanId: plan.Id, Status: "active", EndTime: now + 3600},
	}).Error)

	order := NewUserSortOptions("id", "asc")
	filters := UserListFilters{Keyword: "user", ActiveSubscription: common.GetPointer(true)}
	users, total, err := ListUsers(filters, &common.PageInfo{Page: 1, PageSize: 1}, order)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	require.Len(t, users, 1)
	assert.Equal(t, 2, users[0].Id)
	require.Len(t, users[0].ActiveSubscriptions, 2)
	assert.Equal(t, "Team monthly", users[0].ActiveSubscriptions[0].Title)
	assert.Equal(t, 999, users[0].ActiveSubscriptions[1].PlanId)
	assert.Empty(t, users[0].Password)

	users, total, err = ListUsers(filters, &common.PageInfo{Page: 2, PageSize: 1}, order)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	require.Len(t, users, 1)
	assert.Equal(t, 5, users[0].Id)

	filters.ActiveSubscription = common.GetPointer(false)
	users, total, err = ListUsers(filters, &common.PageInfo{Page: 1, PageSize: 5}, order)
	require.NoError(t, err)
	assert.EqualValues(t, 3, total)
	assert.Equal(t, []int{1, 3, 4}, collectUserIDs(users))
	for _, user := range users {
		assert.Empty(t, user.ActiveSubscriptions)
	}
}

func TestListUsersReportsWhichAccountsHaveTwoFactorEnabled(t *testing.T) {
	truncateTables(t)
	insertUsersForPaginationTest(t, 4)
	require.NoError(t, DB.Create(&[]TwoFA{
		{UserId: 2, Secret: "enabled", IsEnabled: true},
		{UserId: 3, Secret: "pending", IsEnabled: false},
		{UserId: 4, Secret: "removed", IsEnabled: true},
	}).Error)
	require.NoError(t, DB.Where("user_id = ?", 4).Delete(&TwoFA{}).Error)

	users, total, err := ListUsers(UserListFilters{}, &common.PageInfo{Page: 1, PageSize: 10}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.EqualValues(t, 4, total)
	enabled := map[int]bool{}
	for _, user := range users {
		enabled[user.Id] = user.TwoFAEnabled
	}
	assert.Equal(t, map[int]bool{1: false, 2: true, 3: false, 4: false}, enabled)
}

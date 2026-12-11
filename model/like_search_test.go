package model

import (
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A "_" or "%" typed into a search box is a character, not a LIKE wildcard.
func TestSearchesMatchWildcardCharactersLiterally(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&Redemption{}, &Vendor{}, &Model{}))
	t.Cleanup(func() {
		DB.Exec("DELETE FROM redemptions")
		DB.Exec("DELETE FROM vendors")
		DB.Exec("DELETE FROM models")
	})

	for i, name := range []string{"team_a", "teamXa", "50%off"} {
		require.NoError(t, DB.Create(&User{
			Id: i + 1, Username: name, Password: "password123", Role: common.RoleCommonUser,
			Status: common.UserStatusEnabled, Group: "default", AffCode: name,
		}).Error)
		require.NoError(t, DB.Create(&Redemption{Name: name, Key: name + "-key"}).Error)
		require.NoError(t, DB.Create(&Vendor{Name: name}).Error)
		require.NoError(t, DB.Create(&Model{ModelName: name}).Error)
		require.NoError(t, DB.Create(&Channel{Name: name, Key: name, Models: name}).Error)
	}

	users, total, err := ListUsers(UserListFilters{Keyword: "m_a"}, &common.PageInfo{Page: 1, PageSize: 10}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, []int{1}, collectUserIDs(users))
	_, total, err = ListUsers(UserListFilters{Keyword: "%"}, &common.PageInfo{Page: 1, PageSize: 10}, NewUserSortOptions("id", "asc"))
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)

	redemptions, total, err := SearchRedemptions("team_", "", 0, 10)
	require.NoError(t, err)
	require.Len(t, redemptions, 1)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "team_a", redemptions[0].Name)

	vendors, total, err := SearchVendors("m_a", 0, 10)
	require.NoError(t, err)
	require.Len(t, vendors, 1)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "team_a", vendors[0].Name)

	models, total, err := SearchModels("%", "", "", "", 0, 10)
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "50%off", models[0].ModelName)

	channels, err := SearchChannels("m_a", "", "", true, false)
	require.NoError(t, err)
	require.Len(t, channels, 1)
	assert.Equal(t, "team_a", channels[0].Name)
	channels, err = SearchChannels("", "", "m_a", true, false)
	require.NoError(t, err)
	require.Len(t, channels, 1)
	assert.Equal(t, "team_a", channels[0].Models)
}

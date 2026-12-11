package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/model"
	"github.com/SuperMind/supermind/oauth"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateOptionRejectsRetiredFrontendTheme(t *testing.T) {
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(
		http.MethodPut,
		"/api/option/",
		strings.NewReader(`{"key":"theme.frontend","value":"classic"}`),
	)

	UpdateOption(context)

	assert.Equal(t, http.StatusOK, response.Code)
	assert.JSONEq(t, `{"success":false,"message":"The Classic frontend has been removed. The theme can only be set to default","message_key":"The Classic frontend has been removed. The theme can only be set to default"}`, response.Body.String())
}

func TestGetStatusAdvertisesDefaultDashboard(t *testing.T) {
	// GetStatus reads the setup record until this node has seen the setup.
	setupManageUserTestDB(t)
	previousMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = previousMap })
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/status", nil)

	GetStatus(context)

	var payload struct {
		Success bool           `json:"success"`
		Data    map[string]any `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &payload))
	assert.True(t, payload.Success)
	assert.Equal(t, "default", payload.Data["theme"])
}

func TestUpdateOptionRejectsValuesWithoutTextForm(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousMap := common.OptionMap
	common.OptionMap = map[string]string{}
	t.Cleanup(func() { common.OptionMap = previousMap })

	for name, body := range map[string]string{
		"missing": `{"key":"Footer"}`,
		"null":    `{"key":"Footer","value":null}`,
		"object":  `{"key":"Footer","value":{"a":1}}`,
		"array":   `{"key":"Footer","value":[1,2]}`,
	} {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(body))

		UpdateOption(context)

		assert.Equal(t, http.StatusBadRequest, response.Code, name)
		var stored int64
		require.NoError(t, db.Model(&model.Option{}).Where(&model.Option{Key: "Footer"}).Count(&stored).Error)
		assert.Zero(t, stored, name)
	}
}

func TestUpdateOptionKeepsPasswordLoginUntilOperatorHasAnotherSignIn(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousMap, previousPasswordLogin := common.OptionMap, common.PasswordLoginEnabled
	common.OptionMap, common.PasswordLoginEnabled = map[string]string{}, true
	t.Cleanup(func() { common.OptionMap, common.PasswordLoginEnabled = previousMap, previousPasswordLogin })
	root := model.User{Username: "root-operator", Role: common.RoleRootUser, Status: common.UserStatusEnabled, AffCode: "root-operator-aff"}
	require.NoError(t, db.Create(&root).Error)

	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"PasswordLoginEnabled","value":"false"}`))
	context.Set("id", root.Id)
	UpdateOption(context)

	assert.Contains(t, response.Body.String(), `"success":false`)
	assert.True(t, common.PasswordLoginEnabled, "the only sign-in method must stay enabled")

	// With an enabled provider linked to the operator, password login may go.
	oauth.Register("password-login-oauth", &enrollmentOAuthProvider{externalID: "linked-root"})
	t.Cleanup(func() { oauth.Unregister("password-login-oauth") })
	require.NoError(t, db.Model(&root).Update("telegram_id", "linked-root").Error)
	response = httptest.NewRecorder()
	context, _ = gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"PasswordLoginEnabled","value":"false"}`))
	context.Set("id", root.Id)
	UpdateOption(context)

	assert.Contains(t, response.Body.String(), `"success":true`)
	assert.False(t, common.PasswordLoginEnabled)
}

func TestUpdateOptionKeepsTheEmailDomainRestrictionMatchable(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousMap := common.OptionMap
	previousEnabled, previousDomains := common.EmailDomainRestrictionEnabled, common.EmailDomainWhitelist
	common.OptionMap = map[string]string{}
	t.Cleanup(func() {
		common.OptionMap = previousMap
		common.EmailDomainRestrictionEnabled, common.EmailDomainWhitelist = previousEnabled, previousDomains
	})
	update := func(body string) string {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(body))
		UpdateOption(context)
		return response.Body.String()
	}

	common.EmailDomainRestrictionEnabled = false
	assert.Contains(t, update(`{"key":"EmailDomainWhitelist","value":" Example.com ,,"}`), `"success":true`)
	assert.Equal(t, []string{"example.com"}, common.EmailDomainWhitelist, "emails are compared in lower case")

	common.EmailDomainRestrictionEnabled = true
	assert.Contains(t, update(`{"key":"EmailDomainWhitelist","value":" , "}`), `"success":false`)
	assert.Equal(t, []string{"example.com"}, common.EmailDomainWhitelist)

	common.EmailDomainRestrictionEnabled = false
	assert.Contains(t, update(`{"key":"EmailDomainWhitelist","value":""}`), `"success":true`)
	assert.Empty(t, common.EmailDomainWhitelist)
	assert.Contains(t, update(`{"key":"EmailDomainRestrictionEnabled","value":"true"}`), `"success":false`,
		"an emptied list must not count as one empty domain")
	assert.False(t, common.EmailDomainRestrictionEnabled)
}

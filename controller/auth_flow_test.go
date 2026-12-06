package controller

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/model"
	"github.com/SuperMind/supermind/oauth"
	"github.com/SuperMind/supermind/service"
	"github.com/SuperMind/supermind/setting/system_setting"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis/v8"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSecurityLoginCodeCompletesOnce(t *testing.T) {
	for _, test := range []struct {
		path   string
		backup bool
	}{{"/api/user/login/verify", false}, {"/api/user/login/2fa", false}, {"/api/user/login/verify", true}} {
		t.Run(fmt.Sprintf("%s/backup=%t", test.path, test.backup), func(t *testing.T) {
			user, _ := setupSecurityEnrollmentTest(t)
			factor := &model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}
			require.NoError(t, model.DB.Create(factor).Error)
			challenge, err := service.StartLoginVerification(user, "password")
			require.NoError(t, err)
			require.NotNil(t, challenge)
			code, err := totp.GenerateCode(factor.Secret, time.Now())
			require.NoError(t, err)
			if test.backup {
				code = "ABCD-1234"
				hash, err := common.HashBackupCode(code)
				require.NoError(t, err)
				require.NoError(t, model.DB.Create(&model.TwoFABackupCode{UserId: user.Id, CodeHash: hash}).Error)
			}
			body, err := common.Marshal(map[string]string{"flow_token": challenge.FlowToken, "code": code})
			require.NoError(t, err)
			router := gin.New()
			router.POST("/api/user/login/verify", VerifyLogin)
			router.POST("/api/user/login/2fa", Verify2FALogin)
			for attempt := range 2 {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest("POST", test.path, strings.NewReader(string(body))))
				var result securityEnrollmentResponse
				require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
				assert.Equal(t, attempt == 0, result.Success, response.Body.String())
				if attempt == 0 {
					var bundle service.AuthBundle
					require.NoError(t, common.Unmarshal(result.Data, &bundle))
					assert.NotEmpty(t, bundle.AccessToken)
					assert.Equal(t, "password", bundle.Session.LoginMethod)
					assert.NotEmpty(t, response.Header().Values("Set-Cookie"))
				} else {
					assert.Empty(t, response.Header().Values("Set-Cookie"))
				}
			}
			count, err := model.CountActiveUserSessions(user.Id, time.Now().Unix())
			require.NoError(t, err)
			assert.EqualValues(t, 2, count)
		})
	}
}

func TestSecurityLoginRejectsChangedOrExpiredAuthorization(t *testing.T) {
	for _, change := range []string{"expired", "disabled user", "auth version", "factor removed", "factor locked", "legacy flow", "wrong method", "other purpose"} {
		t.Run(change, func(t *testing.T) {
			user, _ := setupSecurityEnrollmentTest(t)
			factor := &model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}
			require.NoError(t, model.DB.Create(factor).Error)
			challenge, err := service.StartLoginVerification(user, "password")
			require.NoError(t, err)
			method := "2fa"
			switch change {
			case "expired":
				require.NoError(t, model.DB.Model(&model.AuthFlow{}).Where("purpose = ?", model.AuthFlowPurposeLoginVerification).Update("expires_at", time.Now().Add(-time.Minute)).Error)
			case "disabled user":
				require.NoError(t, model.DB.Model(user).Update("status", common.UserStatusDisabled).Error)
			case "auth version":
				require.NoError(t, model.DB.Model(user).Update("auth_version", user.AuthVersion+1).Error)
			case "factor removed":
				require.NoError(t, model.DB.Delete(factor).Error)
			case "factor locked":
				require.NoError(t, model.DB.Model(factor).Update("locked_until", time.Now().Add(time.Minute)).Error)
			case "legacy flow":
				require.NoError(t, model.DB.Model(&model.AuthFlow{}).Where("purpose = ?", model.AuthFlowPurposeLoginVerification).Update("purpose", model.AuthFlowPurposeTwoFALogin).Error)
			case "wrong method":
				method = "password"
			case "other purpose":
				require.NoError(t, model.DB.Model(&model.AuthFlow{}).Where("purpose = ?", model.AuthFlowPurposeLoginVerification).Update("purpose", model.AuthFlowPurposeSecurityProof).Error)
			}
			code, err := totp.GenerateCode(factor.Secret, time.Now())
			require.NoError(t, err)
			body, err := common.Marshal(map[string]string{"flow_token": challenge.FlowToken, "code": code, "method": method})
			require.NoError(t, err)
			response := securityEnrollmentRequest("POST", "/api/user/login/verify", string(body), "", service.AuthIdentity{}, VerifyLogin)
			var result securityEnrollmentResponse
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
			assert.False(t, result.Success, change)
			if change == "factor locked" {
				// The person who already passed the password step learns why, so they wait instead of retrying.
				assert.Equal(t, "SECURITY_VERIFICATION_LOCKED", result.Code)
			}
			assert.Empty(t, response.Header().Values("Set-Cookie"))
			count, err := model.CountActiveUserSessions(user.Id, time.Now().Unix())
			require.NoError(t, err)
			assert.EqualValues(t, 1, count)
		})
	}
}

func TestSecurityLoginSessionFailureRollsBackChallengeConsumption(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	factor := &model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}
	require.NoError(t, model.DB.Create(factor).Error)
	pending, err := service.StartLoginVerification(user, "password")
	require.NoError(t, err)
	require.NoError(t, model.DB.Callback().Create().Before("gorm:create").Register("login_session_failure", func(tx *gorm.DB) {
		if tx.Statement.Table == "user_sessions" {
			_ = tx.AddError(errors.New("private session creation failure"))
		}
	}))
	t.Cleanup(func() { _ = model.DB.Callback().Create().Remove("login_session_failure") })
	for _, fail := range []bool{true, false} {
		code, err := totp.GenerateCode(factor.Secret, time.Now())
		require.NoError(t, err)
		body, err := common.Marshal(map[string]string{"flow_token": pending.FlowToken, "code": code, "method": "2fa"})
		require.NoError(t, err)
		response := securityEnrollmentRequest("POST", "/api/user/login/verify", string(body), "", service.AuthIdentity{}, VerifyLogin)
		var result securityEnrollmentResponse
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
		assert.Equal(t, !fail, result.Success, response.Body.String())
		if fail {
			assert.Empty(t, response.Header().Values("Set-Cookie"))
			assert.NotContains(t, response.Body.String(), "private")
			_, err = model.GetAuthFlow(pending.FlowToken, model.AuthFlowMatch{Purpose: model.AuthFlowPurposeLoginVerification})
			require.NoError(t, err, "a failed session transaction must leave the parent challenge usable")
			require.NoError(t, model.DB.Callback().Create().Remove("login_session_failure"))
		}
	}
	count, err := model.CountActiveUserSessions(user.Id, time.Now().Unix())
	require.NoError(t, err)
	assert.EqualValues(t, 2, count)
}

func TestSecurityLoginFactorStateDoesNotAddPasswordLoginQueries(t *testing.T) {
	user, _ := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.Create(&model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}).Error)
	previousPasswordLogin := common.PasswordLoginEnabled
	common.PasswordLoginEnabled = true
	t.Cleanup(func() { common.PasswordLoginEnabled = previousPasswordLogin })
	queries := 0
	require.NoError(t, model.DB.Callback().Query().After("gorm:query").Register("login_query_count", func(tx *gorm.DB) {
		if !tx.DryRun {
			queries++
		}
	}))
	t.Cleanup(func() { _ = model.DB.Callback().Query().Remove("login_query_count") })
	state, err := model.GetUserVerificationState(user.Id)
	require.NoError(t, err)
	assert.True(t, state.HasPassword)
	assert.True(t, state.HasTwoFA)
	assert.Equal(t, 1, queries, "factor availability must be one database round trip")
	queries = 0
	response := securityEnrollmentRequest("POST", "/api/user/login", `{"username":"enrollment-user","password":"enrollment-password"}`, "", service.AuthIdentity{}, Login)
	assert.Contains(t, response.Body.String(), `"require_verification":true`)
	assert.Equal(t, 2, queries, "only the existing credential lookup and the replacement factor-state lookup run before the challenge")
}

func TestSecurityLoginRequiresConfiguredFactors(t *testing.T) {
	for _, test := range []struct {
		name        string
		twoFA       bool
		locked      bool
		methods     []service.VerificationMethodOption
		unavailable bool
	}{
		{name: "password without additional factors"},
		{name: "twofa requires verification", twoFA: true, methods: []service.VerificationMethodOption{{Method: "2fa", Available: true}}},
		{name: "locked twofa blocks password", twoFA: true, locked: true, unavailable: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			user, _ := setupSecurityEnrollmentTest(t)
			previousPasswordLogin := common.PasswordLoginEnabled
			common.PasswordLoginEnabled = true
			t.Cleanup(func() { common.PasswordLoginEnabled = previousPasswordLogin })
			if test.twoFA {
				factor := &model.TwoFA{UserId: user.Id, Secret: "JBSWY3DPEHPK3PXP", IsEnabled: true}
				if test.locked {
					until := time.Now().Add(time.Minute)
					factor.LockedUntil = &until
				}
				require.NoError(t, model.DB.Create(factor).Error)
			}
			before, err := model.CountActiveUserSessions(user.Id, time.Now().Unix())
			require.NoError(t, err)
			response := securityEnrollmentRequest(http.MethodPost, "/api/user/login", `{"username":"enrollment-user","password":"enrollment-password"}`, "", service.AuthIdentity{}, Login)
			var result struct {
				Success bool `json:"success"`
				Data    struct {
					RequireVerification bool                               `json:"require_verification"`
					FlowToken           string                             `json:"flow_token"`
					ExpiresAt           int64                              `json:"expires_at"`
					AccessToken         string                             `json:"access_token"`
					Methods             []service.VerificationMethodOption `json:"methods"`
				} `json:"data"`
			}
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
			after, err := model.CountActiveUserSessions(user.Id, time.Now().Unix())
			require.NoError(t, err)
			if test.unavailable {
				assert.False(t, result.Success)
				assert.Equal(t, before, after)
				assert.Empty(t, response.Header().Values("Set-Cookie"))
				return
			}
			require.True(t, result.Success, response.Body.String())
			if len(test.methods) == 0 {
				assert.False(t, result.Data.RequireVerification)
				assert.NotEmpty(t, result.Data.AccessToken)
				assert.Equal(t, before+1, after)
				return
			}
			assert.True(t, result.Data.RequireVerification)
			assert.NotEmpty(t, result.Data.FlowToken)
			assert.Greater(t, result.Data.ExpiresAt, time.Now().Unix())
			assert.LessOrEqual(t, result.Data.ExpiresAt, time.Now().Add(5*time.Minute).Unix())
			assert.Equal(t, test.methods, result.Data.Methods)
			assert.Empty(t, result.Data.AccessToken)
			assert.Empty(t, response.Header().Values("Set-Cookie"))
			assert.Equal(t, before, after, "a pending challenge must not create a session")
		})
	}
}

type authFlowTestOAuthProvider struct {
	exchangeErr   error
	userInfoErr   error
	exchangeCalls int
	userInfoCalls int
}

func (*authFlowTestOAuthProvider) GetName() string { return "Auth Flow Test" }
func (*authFlowTestOAuthProvider) IsEnabled() bool { return true }
func (provider *authFlowTestOAuthProvider) ExchangeToken(context.Context, string, *gin.Context) (*oauth.OAuthToken, error) {
	provider.exchangeCalls++
	if provider.exchangeErr != nil {
		return nil, provider.exchangeErr
	}
	return &oauth.OAuthToken{}, nil
}
func (provider *authFlowTestOAuthProvider) GetUserInfo(context.Context, *oauth.OAuthToken) (*oauth.OAuthUser, error) {
	provider.userInfoCalls++
	if provider.userInfoErr != nil {
		return nil, provider.userInfoErr
	}
	return &oauth.OAuthUser{ProviderUserID: "external-user"}, nil
}
func (*authFlowTestOAuthProvider) IsUserIDTaken(string) bool                      { return false }
func (*authFlowTestOAuthProvider) FillUserByProviderID(*model.User, string) error { return nil }
func (*authFlowTestOAuthProvider) SetProviderUserID(*model.User, string)          {}
func (*authFlowTestOAuthProvider) GetProviderPrefix() string                      { return "flow_" }
func (*authFlowTestOAuthProvider) ProviderUserIDColumn() string                   { return "" }

func setupAuthFlowControllerTest(t *testing.T) *authFlowTestOAuthProvider {
	t.Helper()
	previousDB, previousLogDB := model.DB, model.LOG_DB
	previousRedis := common.RedisEnabled
	common.RedisEnabled = false
	previousType := common.MainDatabaseType()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.AuthFlow{}, &model.User{}, &model.UserSession{}, &model.AuditLog{}))
	model.DB, model.LOG_DB = db, db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	provider := &authFlowTestOAuthProvider{}
	oauth.Register("auth-flow-test", provider)
	t.Cleanup(func() {
		oauth.Unregister("auth-flow-test")
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.RedisEnabled = previousRedis
		common.SetMainDatabaseType(previousType)
	})
	return provider
}

func TestGenerateOAuthCodeCarriesAffiliateInLoginFlow(t *testing.T) {
	setupAuthFlowControllerTest(t)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/oauth/state", strings.NewReader(`{"provider":"auth-flow-test","intent":"login","aff":"invite-code"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	GenerateOAuthCode(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response struct {
		Success bool `json:"success"`
		Data    struct {
			FlowToken string `json:"flow_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	flow, err := model.GetAuthFlow(response.Data.FlowToken, model.AuthFlowMatch{
		Purpose: model.AuthFlowPurposeOAuth, Provider: "auth-flow-test", Intent: model.AuthFlowIntentLogin,
	})
	require.NoError(t, err)
	var payload oauthFlowPayload
	require.NoError(t, common.UnmarshalJsonStr(flow.Payload, &payload))
	assert.Equal(t, "invite-code", payload.AffiliateCode)
	assert.Zero(t, flow.UserId)
	assert.Empty(t, flow.SessionId)
}

// The provider returns to ServerAddress, where only host-only cookies of that
// host name arrive. A start from another host name (the desktop window on
// 127.0.0.1 with a localhost callback) is refused with the address to use, and
// leaves neither a flow nor a binding cookie; other ports of the same host and
// requests that name no origin still start.
func TestGenerateOAuthCodeRefusesHostThatCannotReceiveCallback(t *testing.T) {
	setupAuthFlowControllerTest(t)
	previousAddress := system_setting.ServerAddress
	t.Cleanup(func() { system_setting.ServerAddress = previousAddress })
	system_setting.ServerAddress = "http://localhost:3000/"

	for _, test := range []struct {
		name    string
		header  string
		value   string
		refused bool
	}{
		{name: "loopback address origin", header: "Origin", value: "http://127.0.0.1:3000", refused: true},
		{name: "other host referer", header: "Referer", value: "https://gateway.example/sign-in", refused: true},
		{name: "same host origin", header: "Origin", value: "http://localhost:3000"},
		{name: "same host other port", header: "Origin", value: "http://LOCALHOST:5173"},
		{name: "no origin"},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.NoError(t, model.DB.Where("1 = 1").Delete(&model.AuthFlow{}).Error)
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/oauth/state", strings.NewReader(`{"provider":"auth-flow-test","intent":"login"}`))
			c.Request.Header.Set("Content-Type", "application/json")
			if test.header != "" {
				c.Request.Header.Set(test.header, test.value)
			}

			GenerateOAuthCode(c)

			var response struct {
				Success       bool           `json:"success"`
				MessageKey    string         `json:"message_key"`
				MessageParams map[string]any `json:"message_params"`
			}
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			var flows int64
			require.NoError(t, model.DB.Model(&model.AuthFlow{}).Count(&flows).Error)
			if !test.refused {
				assert.True(t, response.Success, recorder.Body.String())
				assert.EqualValues(t, 1, flows)
				assert.Len(t, recorder.Result().Cookies(), 1)
				return
			}
			assert.False(t, response.Success)
			assert.Equal(t, "{{provider}} sign-in returns to {{address}}. Open the site at that address and try again.", response.MessageKey)
			assert.Equal(t, map[string]any{"provider": "Auth Flow Test", "address": "http://localhost:3000"}, response.MessageParams)
			assert.Zero(t, flows)
			assert.Empty(t, recorder.Result().Cookies())
		})
	}
}

func TestGenerateOAuthCodeBindsFlowToAuthenticatedSession(t *testing.T) {
	_, identity := setupSecurityEnrollmentTest(t)
	oauth.Register("auth-flow-test", &authFlowTestOAuthProvider{})
	t.Cleanup(func() { oauth.Unregister("auth-flow-test") })
	proof := issueSecurityEnrollmentProof(t, identity, service.VerificationOperation{Scope: service.VerificationScopeAccountBind, Context: []byte(`{"provider":"auth-flow-test"}`)}, service.VerificationMethodPassword)
	response := securityEnrollmentRequest(http.MethodPost, "/api/oauth/state", `{"provider":"auth-flow-test","intent":"bind"}`, proof, identity, GenerateOAuthCode)
	var result struct {
		Success bool `json:"success"`
		Data    struct {
			FlowToken string `json:"flow_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	require.True(t, result.Success, response.Body.String())
	flow, err := model.GetAuthFlow(result.Data.FlowToken, model.AuthFlowMatch{Purpose: model.AuthFlowPurposeOAuth, Provider: "auth-flow-test", Intent: model.AuthFlowIntentBind, UserId: identity.UserID, SessionId: identity.SessionID})
	require.NoError(t, err)
	assert.Equal(t, identity.UserID, flow.UserId)
	assert.Equal(t, identity.SessionID, flow.SessionId)
}

func TestOAuthLoginConsumesFlowOnlyAfterProviderIdentity(t *testing.T) {
	provider := setupAuthFlowControllerTest(t)

	tests := []struct {
		name        string
		exchangeErr error
		userInfoErr error
	}{
		{name: "exchange failure", exchangeErr: errors.New("exchange failed")},
		{name: "user info failure", userInfoErr: errors.New("user info failed")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider.exchangeErr = test.exchangeErr
			provider.userInfoErr = test.userInfoErr
			token, browser := startOAuthLogin(t, "auth-flow-test")

			router := gin.New()
			router.GET("/api/oauth/:provider", HandleOAuth)
			request := httptest.NewRequest(http.MethodGet, "/api/oauth/auth-flow-test?state="+token+"&code=test", nil)
			request.AddCookie(browser)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			flow, err := model.GetAuthFlow(token, model.AuthFlowMatch{
				Purpose: model.AuthFlowPurposeOAuth, Provider: "auth-flow-test", Intent: model.AuthFlowIntentLogin,
			})
			require.NoError(t, err)
			assert.Nil(t, flow.ConsumedAt)
		})
	}
}

func TestOAuthLoginConsumesFlowAfterProviderIdentityAndOnProviderError(t *testing.T) {
	provider := setupAuthFlowControllerTest(t)

	provider.exchangeErr = nil
	provider.userInfoErr = nil
	successToken, browser := startOAuthLogin(t, "auth-flow-test")
	router := gin.New()
	router.GET("/api/oauth/:provider", HandleOAuth)
	request := httptest.NewRequest(http.MethodGet, "/api/oauth/auth-flow-test?state="+successToken+"&code=test", nil)
	request.AddCookie(browser)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	_, err := model.GetAuthFlow(successToken, model.AuthFlowMatch{Purpose: model.AuthFlowPurposeOAuth})
	assert.ErrorIs(t, err, model.ErrAuthFlowConsumed)
	assert.Equal(t, 1, provider.exchangeCalls)
	assert.Equal(t, 1, provider.userInfoCalls)

	providerErrorToken, browser := startOAuthLogin(t, "auth-flow-test")
	request = httptest.NewRequest(http.MethodGet, "/api/oauth/auth-flow-test?state="+providerErrorToken+"&error=access_denied", nil)
	request.AddCookie(browser)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	_, err = model.GetAuthFlow(providerErrorToken, model.AuthFlowMatch{Purpose: model.AuthFlowPurposeOAuth})
	assert.ErrorIs(t, err, model.ErrAuthFlowConsumed)
	assert.Equal(t, 1, provider.exchangeCalls)
	assert.Equal(t, 1, provider.userInfoCalls)
}

// startOAuthLogin starts a sign-in flow the way the browser does and returns
// its state and the cookie that binds it to that browser.
func startOAuthLogin(t *testing.T, provider string) (string, *http.Cookie) {
	t.Helper()
	response := securityEnrollmentRequest(http.MethodPost, "/api/oauth/state", `{"provider":"`+provider+`","intent":"login"}`, "", service.AuthIdentity{}, GenerateOAuthCode)
	var result struct {
		Success bool `json:"success"`
		Data    struct {
			FlowToken string `json:"flow_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(response.Body.Bytes(), &result))
	require.True(t, result.Success, response.Body.String())
	cookies := response.Result().Cookies()
	require.Len(t, cookies, 1)
	return result.Data.FlowToken, cookies[0]
}

func TestOAuthLoginStateIsBoundToInitiatingBrowser(t *testing.T) {
	provider := setupAuthFlowControllerTest(t)
	previousSecure := common.SessionCookieSecure
	t.Cleanup(func() { common.SessionCookieSecure = previousSecure })

	common.SessionCookieSecure = false
	state, browser := startOAuthLogin(t, "auth-flow-test")
	assert.Equal(t, "oauth_login_binding", browser.Name)
	assert.True(t, browser.HttpOnly)
	assert.False(t, browser.Secure)
	assert.Equal(t, http.SameSiteLaxMode, browser.SameSite)
	assert.Equal(t, "/", browser.Path)
	assert.Equal(t, int(oauthAuthFlowTTL/time.Second), browser.MaxAge)
	var flow model.AuthFlow
	require.NoError(t, model.DB.Order("id DESC").First(&flow).Error)
	assert.NotContains(t, flow.Payload, browser.Value, "only a digest of the nonce is stored")
	_, otherBrowser := startOAuthLogin(t, "auth-flow-test")

	router := gin.New()
	router.GET("/api/oauth/:provider", HandleOAuth)
	callback := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/api/oauth/auth-flow-test?state="+state+"&code=attacker-code", nil)
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	// A victim who opens the attacker's callback link has no binding, or a
	// binding for a different flow: the flow is refused and left untouched.
	forged := *browser
	forged.Value = "forged"
	for name, cookie := range map[string]*http.Cookie{"no cookie": nil, "other flow": otherBrowser, "forged": &forged} {
		response := callback(cookie)
		assert.Equal(t, http.StatusForbidden, response.Code, name)
		assert.Zero(t, provider.exchangeCalls, name)
		_, err := model.GetAuthFlow(state, model.AuthFlowMatch{Purpose: model.AuthFlowPurposeOAuth})
		assert.NoError(t, err, name)
	}
	// The browser that started the flow completes it once, and the binding is cleared.
	response := callback(browser)
	assert.Equal(t, 1, provider.exchangeCalls)
	_, err := model.GetAuthFlow(state, model.AuthFlowMatch{Purpose: model.AuthFlowPurposeOAuth})
	assert.ErrorIs(t, err, model.ErrAuthFlowConsumed)
	cleared := response.Result().Cookies()
	require.Len(t, cleared, 1)
	assert.Equal(t, browser.Name, cleared[0].Name)
	assert.Negative(t, cleared[0].MaxAge)
	assert.Equal(t, http.StatusForbidden, callback(browser).Code, "replay")
	assert.Equal(t, 1, provider.exchangeCalls)

	// Over TLS the binding is Secure and host-only.
	common.SessionCookieSecure = true
	_, secureBrowser := startOAuthLogin(t, "auth-flow-test")
	assert.Equal(t, "__Host-oauth_login_binding", secureBrowser.Name)
	assert.True(t, secureBrowser.Secure)
	assert.Equal(t, "/", secureBrowser.Path)
}

func TestOAuthBindProviderErrorConsumesSessionBoundFlow(t *testing.T) {
	_, identity := setupSecurityEnrollmentTest(t)
	provider := &authFlowTestOAuthProvider{}
	oauth.Register("auth-flow-test", provider)
	t.Cleanup(func() { oauth.Unregister("auth-flow-test") })
	proof := issueSecurityEnrollmentProof(t, identity, service.VerificationOperation{Scope: service.VerificationScopeAccountBind, Context: []byte(`{"provider":"auth-flow-test"}`)}, service.VerificationMethodPassword)
	started := securityEnrollmentRequest(http.MethodPost, "/api/oauth/state", `{"provider":"auth-flow-test","intent":"bind"}`, proof, identity, GenerateOAuthCode)
	var result struct {
		Data struct {
			FlowToken string `json:"flow_token"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(started.Body.Bytes(), &result))
	require.NotEmpty(t, result.Data.FlowToken)
	response := securityEnrollmentRequest(http.MethodGet, "/api/oauth/auth-flow-test?state="+result.Data.FlowToken+"&error=access_denied&error_description=cancelled", "", "", identity, func(c *gin.Context) {
		c.Params = gin.Params{{Key: "provider", Value: "auth-flow-test"}}
		HandleOAuth(c)
	})
	assert.Equal(t, http.StatusOK, response.Code)
	_, err := model.GetAuthFlow(result.Data.FlowToken, model.AuthFlowMatch{Purpose: model.AuthFlowPurposeOAuth})
	assert.ErrorIs(t, err, model.ErrAuthFlowConsumed)
	assert.Zero(t, provider.exchangeCalls)
	assert.Zero(t, provider.userInfoCalls)
}

func TestLoginThrottlesFailedPasswordsPerAccount(t *testing.T) {
	t.Run("memory", func(t *testing.T) { testLoginThrottlesFailedPasswordsPerAccount(t, false) })
	t.Run("redis", func(t *testing.T) { testLoginThrottlesFailedPasswordsPerAccount(t, true) })
}

func testLoginThrottlesFailedPasswordsPerAccount(t *testing.T, useRedis bool) {
	enrollment, _ := setupSecurityEnrollmentTest(t)
	if useRedis {
		server := miniredis.RunT(t)
		previousRDB := common.RDB
		common.RDB = redis.NewClient(&redis.Options{Addr: server.Addr()})
		common.RedisEnabled = true
		t.Cleanup(func() { common.RDB = previousRDB })
	}
	previousPasswordLogin := common.PasswordLoginEnabled
	common.PasswordLoginEnabled = true
	t.Cleanup(func() { common.PasswordLoginEnabled = previousPasswordLogin })
	password, err := common.Password2Hash("throttle-password")
	require.NoError(t, err)
	// The in-memory counters outlive this test's database, so the account
	// gets an ID no other test uses.
	throttled := &model.User{Id: 910001, Username: "throttle-user", Email: "throttle@example.com", Password: password, Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, AffCode: "throttle-aff"}
	if useRedis {
		throttled.Id = 910002
	}
	require.NoError(t, model.DB.Create(throttled).Error)
	login := func(username, password string) *httptest.ResponseRecorder {
		body, err := common.Marshal(map[string]string{"username": username, "password": password})
		require.NoError(t, err)
		return securityEnrollmentRequest(http.MethodPost, "/api/user/login", string(body), "", service.AuthIdentity{}, Login)
	}
	// browserRequest sends a request from a browser that keeps the cookies
	// the gateway sets, from its own address.
	browserRequest := func(browser http.CookieJar, address, path, body string, handler gin.HandlerFunc) *httptest.ResponseRecorder {
		target, err := url.Parse("https://panel.example.com" + path)
		require.NoError(t, err)
		response := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(response)
		c.Request = httptest.NewRequest(http.MethodPost, target.String(), strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Request.RemoteAddr = address + ":40000"
		for _, cookie := range browser.Cookies(target) {
			c.Request.AddCookie(cookie)
		}
		handler(c)
		browser.SetCookies(target, response.Result().Cookies())
		return response
	}
	browserLogin := func(browser http.CookieJar, address, username, password string) *httptest.ResponseRecorder {
		body, err := common.Marshal(map[string]string{"username": username, "password": password})
		require.NoError(t, err)
		return browserRequest(browser, address, "/api/user/login", string(body), Login)
	}
	newBrowser := func() http.CookieJar {
		browser, err := cookiejar.New(nil)
		require.NoError(t, err)
		return browser
	}
	// The owner has signed in from this browser before; another browser has
	// signed in to a different account.
	ownerBrowser, otherBrowser := newBrowser(), newBrowser()
	require.Contains(t, browserLogin(ownerBrowser, "198.51.100.9", "throttle-user", "throttle-password").Body.String(), `"success":true`)
	require.Contains(t, browserLogin(otherBrowser, "198.51.100.10", "enrollment-user", "enrollment-password").Body.String(), `"success":true`)

	// Guesses through the username and the email address count against the
	// same account.
	for i := range service.LoginFailureLimit {
		identifier := "throttle-user"
		if i%2 == 1 {
			identifier = "throttle@example.com"
		}
		response := login(identifier, fmt.Sprintf("wrong-%d", i))
		require.Contains(t, response.Body.String(), "Username or password is incorrect", "attempt %d", i+1)
	}
	// Further guesses from clients that have not signed in to the account are
	// refused without checking the password, whatever the identifier or client
	// address, and also for the right password.
	for _, identifier := range []string{"throttle-user", "throttle@example.com"} {
		response := login(identifier, "throttle-password")
		assert.Equal(t, http.StatusTooManyRequests, response.Code, identifier)
		assert.NotEmpty(t, response.Header().Get("Retry-After"), identifier)
	}
	// Other accounts are not affected.
	assert.NotEqual(t, http.StatusTooManyRequests, login("enrollment-user", "enrollment-password").Code)

	// The guesses do not lock the owner out of a browser that signed in
	// before.
	assert.Contains(t, browserLogin(ownerBrowser, "198.51.100.9", "throttle@example.com", "throttle-password").Body.String(), `"success":true`)
	// A device cookie admits only the account it was issued for, and only
	// with its signature intact.
	assert.Equal(t, http.StatusTooManyRequests, browserLogin(otherBrowser, "198.51.100.10", "throttle-user", "throttle-password").Code)
	forgedBrowser := newBrowser()
	loginURL, err := url.Parse("https://panel.example.com/api/user/login")
	require.NoError(t, err)
	enrollmentPrefix, throttledPrefix := strconv.Itoa(enrollment.Id)+".", strconv.Itoa(throttled.Id)+"."
	for _, cookie := range otherBrowser.Cookies(loginURL) {
		if value, found := strings.CutPrefix(cookie.Value, enrollmentPrefix); found {
			cookie.Value = throttledPrefix + value
		}
		forgedBrowser.SetCookies(loginURL, []*http.Cookie{{Name: cookie.Name, Value: cookie.Value, Path: "/api/user/login"}})
	}
	assert.Equal(t, http.StatusTooManyRequests, browserLogin(forgedBrowser, "198.51.100.11", "throttle-user", "throttle-password").Code)

	// Completing a password reset proves control of the account, so the
	// browser that did it can sign in with the new password.
	resetBrowser := newBrowser()
	require.NoError(t, common.RegisterVerificationCodeWithKey("throttle@example.com", "throttle-reset-code", common.PasswordResetPurpose))
	resetResponse := browserRequest(resetBrowser, "198.51.100.12", "/api/user/reset", `{"email":"throttle@example.com","token":"throttle-reset-code"}`, ResetPassword)
	var reset struct {
		Success bool   `json:"success"`
		Data    string `json:"data"`
	}
	require.NoError(t, common.Unmarshal(resetResponse.Body.Bytes(), &reset))
	require.True(t, reset.Success, resetResponse.Body.String())
	assert.Equal(t, http.StatusTooManyRequests, login("throttle-user", reset.Data).Code)
	assert.Contains(t, browserLogin(resetBrowser, "198.51.100.12", "throttle-user", reset.Data).Body.String(), `"success":true`)

	// A browser that signed in before is limited on its own, so a stolen
	// device cookie allows no more guesses than any client.
	for i := range service.LoginFailureLimit {
		require.Contains(t, browserLogin(resetBrowser, "198.51.100.12", "throttle-user", "wrong").Body.String(), "Username or password is incorrect", "attempt %d", i+1)
	}
	assert.Equal(t, http.StatusTooManyRequests, browserLogin(resetBrowser, "198.51.100.12", "throttle-user", reset.Data).Code)
	assert.Contains(t, browserLogin(ownerBrowser, "198.51.100.9", "throttle-user", reset.Data).Body.String(), `"success":true`)

	// Failures under another letter case of an identifier also count against
	// the identifier itself, whether or not it names an account, so the
	// throttle does not reveal which identifiers do: on a case-sensitive
	// database only the exact spelling resolves the account.
	for _, identifier := range []string{fmt.Sprintf("case-user-%t", useRedis), fmt.Sprintf("case-ghost-%t", useRedis)} {
		if strings.Contains(identifier, "user") {
			require.NoError(t, model.DB.Create(&model.User{Id: throttled.Id + 10, Username: identifier, Password: password, Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, AffCode: identifier}).Error)
		}
		for i := range service.LoginFailureLimit {
			require.Contains(t, login(strings.ToUpper(identifier), "wrong").Body.String(), "Username or password is incorrect", "attempt %d", i+1)
		}
		assert.Equal(t, http.StatusTooManyRequests, login(identifier, "wrong").Code, identifier)
	}

	// Checks still in flight hold their slot, so concurrent guesses cannot
	// all pass the limit before the first failure is recorded. Identifiers
	// that name no account are limited too.
	unknown := fmt.Sprintf("nobody-%t@example.com", useRedis)
	attempts := make([]*service.LoginAttempt, 0, service.LoginFailureLimit)
	for i := range service.LoginFailureLimit {
		attempt, _ := service.BeginLoginAttempt(0, unknown)
		require.NotNil(t, attempt, "attempt %d", i+1)
		attempts = append(attempts, attempt)
	}
	attempt, retryAfter := service.BeginLoginAttempt(0, unknown)
	assert.Nil(t, attempt)
	assert.Positive(t, retryAfter)
	// A correct password frees its slot; a failure keeps it.
	attempts[0].Finish(false)
	attempts[1].Finish(true)
	attempt, _ = service.BeginLoginAttempt(0, unknown)
	require.NotNil(t, attempt)
	attempt.Finish(true)
	attempt, _ = service.BeginLoginAttempt(0, unknown)
	assert.Nil(t, attempt)
	for _, pending := range attempts[2:] {
		pending.Finish(false)
	}
}

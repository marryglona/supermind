package controller

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/i18n"
	"github.com/SuperMind/supermind/model"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type emailHTTPTransport func(*http.Request) (*http.Response, error)

func (transport emailHTTPTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func configureEmailDelivery(t *testing.T, options map[string]string) {
	t.Helper()
	common.OptionMapRWMutex.Lock()
	original := common.OptionMap
	common.OptionMap = options
	common.OptionMapRWMutex.Unlock()
	originalTransport := http.DefaultTransport
	originalFrom, originalAccount, originalServer := common.SMTPFrom, common.SMTPAccount, common.SMTPServer
	common.SMTPFrom, common.SMTPAccount, common.SMTPServer = "", "", ""
	// Mail tests send to the same addresses repeatedly; the per-address mail
	// interval is turned on by the test that covers it.
	originalInterval := common.VerificationMailInterval
	common.VerificationMailInterval = 0
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		common.OptionMap = original
		common.OptionMapRWMutex.Unlock()
		http.DefaultTransport = originalTransport
		common.SMTPFrom, common.SMTPAccount, common.SMTPServer = originalFrom, originalAccount, originalServer
		common.VerificationMailInterval = originalInterval
	})
}

func TestResendDeliversThroughSelectedProvider(t *testing.T) {
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "SuperMind <sender@example.com>"})
	calls := 0
	http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
		calls++
		assert.Equal(t, "https://api.resend.com/emails", request.URL.String())
		assert.Equal(t, http.MethodPost, request.Method)
		assert.Equal(t, "Bearer test-key", request.Header.Get("Authorization"))
		assert.Equal(t, "application/json", request.Header.Get("Content-Type"))
		_, hasDeadline := request.Context().Deadline()
		assert.True(t, hasDeadline, "email delivery must have a bounded wait")
		var body struct {
			From    string   `json:"from"`
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			HTML    string   `json:"html"`
		}
		require.NoError(t, common.DecodeJson(request.Body, &body))
		assert.Equal(t, `"SuperMind" <sender@example.com>`, body.From)
		assert.Equal(t, []string{"one@example.com", "two@example.com"}, body.To)
		assert.Equal(t, "Verification code", body.Subject)
		assert.Equal(t, "<p>123456</p>", body.HTML)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"email-test-id"}`)), Header: make(http.Header)}, nil
	})
	require.NoError(t, common.SendEmail("Verification code", "one@example.com; two@example.com", "<p>123456</p>"))
	assert.Equal(t, 1, calls, "no SMTP configuration is needed and no duplicate request is made")
}

func TestResendFailuresDoNotRetryFallbackOrExposeSensitiveContent(t *testing.T) {
	for _, status := range []int{302, 400, 401, 403, 429, 500} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
			calls := 0
			http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{"https://untrusted.example/emails"}}, Body: io.NopCloser(strings.NewReader(`{"message":"test-key 123456 reset-token"}`))}, nil
			})
			err := common.SendEmail("verification", "one@example.com", "123456 reset-token")
			require.EqualError(t, err, "Resend email delivery failed (HTTP "+strconv.Itoa(status)+")")
			assert.Equal(t, 1, calls, "do not retry or follow redirects")
		})
	}
}

func TestResendRejectsIncompleteOrInvalidConfigurationBeforeSending(t *testing.T) {
	tests := []struct{ name, key, from, receiver string }{
		{"missing key", "", "sender@example.com", "one@example.com"},
		{"header injection", "key\r\nInjected: value", "sender@example.com", "one@example.com"},
		{"missing sender", "test-key", "", "one@example.com"},
		{"invalid sender", "test-key", "bad-address", "one@example.com"},
		{"invalid recipient", "test-key", "sender@example.com", "bad-address"},
		{"empty recipient", "test-key", "sender@example.com", ""},
		{"too many recipients", "test-key", "sender@example.com", strings.Repeat("one@example.com;", 50) + "two@example.com"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": test.key, "ResendFrom": test.from})
			http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid settings must not make a request")
				return nil, errors.New("unexpected request")
			})
			err := common.SendEmail("verification", test.receiver, "123456")
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "123456")
			assert.NotContains(t, err.Error(), "test-key")
		})
	}
}

func TestResendRejectsMalformedSuccessAndSanitizesTransportErrors(t *testing.T) {
	for _, body := range []string{`{}`, `not json`, `{"id":false}`, `{"id":""}`} {
		t.Run(body, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
			http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})
			require.EqualError(t, common.SendEmail("verification", "one@example.com", "123456"), "Invalid Resend delivery response")
		})
	}
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
	http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("test-key 123456 reset-token") })
	require.EqualError(t, common.SendEmail("verification", "one@example.com", "123456"), "Resend request failed")
}

func TestSMTPAndLegacyConfigurationNeverUseResend(t *testing.T) {
	for _, provider := range []string{"", "smtp", "invalid"} {
		t.Run("provider="+provider, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": provider, "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
			http.DefaultTransport = emailHTTPTransport(func(*http.Request) (*http.Response, error) {
				t.Fatal("SMTP and unknown providers must not invoke Resend")
				return nil, errors.New("unexpected request")
			})
			require.Error(t, common.SendEmail("verification", "one@example.com", "123456"))
		})
	}
}

func TestEmailDeliveryConfiguredMatchesSelectedProvider(t *testing.T) {
	tests := []struct {
		name            string
		options         map[string]string
		server, account string
		expected        bool
	}{
		{name: "fresh install", options: map[string]string{"EmailProvider": "smtp"}},
		{name: "smtp account without server", options: map[string]string{"EmailProvider": "smtp"}, account: "sender@example.com"},
		{name: "smtp server without sender", options: map[string]string{"EmailProvider": "smtp"}, server: "smtp.example.com"},
		{name: "smtp", options: map[string]string{"EmailProvider": "smtp"}, server: "smtp.example.com", account: "sender@example.com", expected: true},
		{name: "legacy empty provider", options: map[string]string{}, server: "smtp.example.com", account: "sender@example.com", expected: true},
		{name: "resend ignores smtp", options: map[string]string{"EmailProvider": "resend"}, server: "smtp.example.com", account: "sender@example.com"},
		{name: "resend", options: map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"}, expected: true},
		{name: "unknown provider", options: map[string]string{"EmailProvider": "invalid"}, server: "smtp.example.com", account: "sender@example.com"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configureEmailDelivery(t, test.options)
			common.SMTPServer, common.SMTPAccount = test.server, test.account
			assert.Equal(t, test.expected, common.EmailDeliveryConfigured())
		})
	}
}

func TestEmailOptionsNeverReturnResendCredentials(t *testing.T) {
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "private-email-credential", "ResendFrom": "sender@example.com"})
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/option/", nil)
	GetOptions(context)
	require.Equal(t, http.StatusOK, response.Code)
	assert.NotContains(t, response.Body.String(), "private-email-credential")
	assert.NotContains(t, response.Body.String(), "ResendApiKey")
	assert.Contains(t, response.Body.String(), "ResendFrom")
	assert.Contains(t, response.Body.String(), `"key":"ResendKeyConfigured","value":"true"`)
}

func TestEmailProviderOptionRejectsInvalidValues(t *testing.T) {
	for _, provider := range []string{"", "both", "SMTP", "smtp,resend"} {
		t.Run(provider, func(t *testing.T) {
			configureEmailDelivery(t, map[string]string{"EmailProvider": "smtp"})
			body, err := common.Marshal(OptionUpdateRequest{Key: "EmailProvider", Value: provider})
			require.NoError(t, err)
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(string(body)))
			UpdateOption(context)
			assert.Contains(t, response.Body.String(), `"success":false`)
			assert.Contains(t, response.Body.String(), `"message_key":"Email sending method must be SMTP or Resend"`)
			assert.Equal(t, "smtp", common.OptionMap["EmailProvider"])
		})
	}
}

func TestEmailProviderCannotActivateIncompleteResend(t *testing.T) {
	for name, settings := range map[string]map[string]string{
		"missing key":    {"ResendFrom": "sender@example.com"},
		"missing sender": {"ResendApiKey": "test-key"},
		"invalid sender": {"ResendApiKey": "test-key", "ResendFrom": "invalid"},
		"invalid key":    {"ResendApiKey": "key\r\nInjected: value", "ResendFrom": "sender@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			settings["EmailProvider"] = "smtp"
			configureEmailDelivery(t, settings)
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"EmailProvider","value":"resend"}`))
			require.NotPanics(t, func() { UpdateOption(context) }, "invalid activation must fail before accessing storage")
			assert.Contains(t, response.Body.String(), `"success":false`)
			assert.Contains(t, response.Body.String(), `"message_key":"Resend `)
			assert.Equal(t, "smtp", common.OptionMap["EmailProvider"])
			assert.NotContains(t, response.Body.String(), "test-key")
		})
	}
}

func TestResendSettingsChangesKeepActiveDeliveryWorking(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousDB, previousRedis := model.DB, common.RedisEnabled
	model.DB, common.RedisEnabled = db, false
	t.Cleanup(func() { model.DB, common.RedisEnabled = previousDB, previousRedis })

	tests := []struct {
		name, provider, key, value string
		saved                      bool
	}{
		{"active sender the parser rejects", "resend", "ResendFrom", "notify..team@example.com", false},
		{"active key cleared", "resend", "ResendApiKey", " ", false},
		{"active sender renamed", "resend", "ResendFrom", `"SuperMind" <notify@example.com>`, true},
		{"inactive sender saved before its key", "smtp", "ResendFrom", "notify@example.com", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings := map[string]string{"EmailProvider": test.provider, "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"}
			if test.provider == "smtp" {
				settings["ResendApiKey"] = ""
			}
			configureEmailDelivery(t, settings)
			before := settings[test.key]
			body, err := common.Marshal(OptionUpdateRequest{Key: test.key, Value: test.value})
			require.NoError(t, err)
			response := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(response)
			context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(string(body)))
			UpdateOption(context)
			if test.saved {
				assert.Contains(t, response.Body.String(), `"success":true`)
				assert.Equal(t, test.value, common.OptionMap[test.key])
				return
			}
			assert.Contains(t, response.Body.String(), `"message_key":"Resend `)
			assert.Equal(t, before, common.OptionMap[test.key])
		})
	}
}

func TestEmailVerificationRequiresEmailDelivery(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Option{}))
	previousDB, previousRedis, previousEnabled := model.DB, common.RedisEnabled, common.EmailVerificationEnabled
	model.DB, common.RedisEnabled, common.EmailVerificationEnabled = db, false, false
	t.Cleanup(func() {
		model.DB, common.RedisEnabled, common.EmailVerificationEnabled = previousDB, previousRedis, previousEnabled
	})
	update := func(value bool) string {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"EmailVerificationEnabled","value":`+strconv.FormatBool(value)+`}`))
		UpdateOption(context)
		return response.Body.String()
	}

	configureEmailDelivery(t, map[string]string{"EmailProvider": "smtp"})
	body := update(true)
	assert.Contains(t, body, `"message_key":"Cannot enable email verification. Configure email delivery first."`)
	assert.False(t, common.EmailVerificationEnabled)

	common.SMTPServer, common.SMTPAccount = "smtp.example.com", "sender@example.com"
	assert.Contains(t, update(true), `"success":true`)
	assert.True(t, common.EmailVerificationEnabled)

	common.SMTPServer = ""
	assert.Contains(t, update(false), `"success":true`, "turning verification off must stay possible")
	assert.False(t, common.EmailVerificationEnabled)
}

func TestEmailKeyStatusIsDerivedAndReadOnly(t *testing.T) {
	configureEmailDelivery(t, map[string]string{"EmailProvider": "smtp", "ResendKeyConfigured": "true"})
	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/option/", nil)
	GetOptions(context)
	assert.Contains(t, response.Body.String(), `"key":"ResendKeyConfigured","value":"false"`)
	assert.NotContains(t, response.Body.String(), `"value":"true"`)

	response = httptest.NewRecorder()
	context, _ = gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/option/", strings.NewReader(`{"key":"ResendKeyConfigured","value":true}`))
	UpdateOption(context)
	assert.Contains(t, response.Body.String(), `"success":false`)
	assert.Contains(t, response.Body.String(), "read-only")
}

func TestEmailVerificationHidesDeliveryFailureDetails(t *testing.T) {
	setupManageUserTestDB(t)
	require.NoError(t, i18n.Init())
	configureEmailDelivery(t, map[string]string{})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().(*net.TCPAddr)
	require.NoError(t, listener.Close())
	previousPort := common.SMTPPort
	common.SMTPServer, common.SMTPPort, common.SMTPFrom = "127.0.0.1", address.Port, "sender@example.com"
	t.Cleanup(func() { common.SMTPPort = previousPort })

	response := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(response)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/verification?email=new-user@example.com", nil)
	SendEmailVerification(context)

	assert.JSONEq(t, `{"success":false,"message":"Failed to send verification email","message_key":"Failed to send verification email"}`, response.Body.String())
	assert.NotContains(t, response.Body.String(), "127.0.0.1")
}

// Server logs about verification and password reset mail name the address by
// its reference, never the address itself, even where the mail provider echoes
// it back in another letter case; the failure reason is kept.
func TestEmailFlowsKeepAddressesOutOfServerLogs(t *testing.T) {
	setupManageUserTestDB(t)
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
	http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
		var body struct {
			To []string `json:"to"`
		}
		if err := common.DecodeJson(request.Body, &body); err != nil {
			return nil, err
		}
		reply := `{"name":"validation_error","message":"The recipient ` + strings.ToUpper(strings.Join(body.To, ",")) + ` is suppressed"}`
		return &http.Response{StatusCode: http.StatusUnprocessableEntity, Body: io.NopCloser(strings.NewReader(reply)), Header: make(http.Header)}, nil
	})
	var logs bytes.Buffer
	previousWriter, previousErrorWriter := gin.DefaultWriter, gin.DefaultErrorWriter
	gin.DefaultWriter, gin.DefaultErrorWriter = &logs, &logs
	t.Cleanup(func() { gin.DefaultWriter, gin.DefaultErrorWriter = previousWriter, previousErrorWriter })
	// Log writers hold the read lock, so reading under the write lock does not
	// overlap the background reset mail's writes.
	logText := func() string {
		common.LogWriterMu.Lock()
		defer common.LogWriterMu.Unlock()
		return logs.String()
	}
	for _, user := range []model.User{
		{Username: "person", Email: "person@example.com"},
		{Username: "twin-upper", Email: "Twin@example.com"},
		{Username: "twin-lower", Email: "twin@example.com"},
	} {
		user.Status, user.AffCode = common.UserStatusEnabled, user.Username+"-aff"
		require.NoError(t, model.DB.Create(&user).Error)
	}
	request := func(handler gin.HandlerFunc, path string) {
		context, _ := gin.CreateTestContext(httptest.NewRecorder())
		context.Request = httptest.NewRequest(http.MethodGet, path, nil)
		handler(context)
	}

	// The reset mail is sent in the background; its log lines are written
	// before the next request writes any.
	request(SendPasswordResetEmail, "/api/reset_password?email=Person@Example.com")
	require.Eventually(t, func() bool { return strings.Contains(logText(), "failed to send password reset email") }, 5*time.Second, 10*time.Millisecond)
	request(SendEmailVerification, "/api/verification?email=Stranger@Example.com")
	request(SendPasswordResetEmail, "/api/reset_password?email=TWIN@example.com")

	logged := logText()
	for _, line := range []string{
		"failed to send verification email " + common.EmailLogReference("stranger@example.com") + ": Resend email delivery failed",
		"failed to send password reset email user_id=",
		"skip password reset email " + common.EmailLogReference("twin@example.com") + ": email matches multiple users",
		"The recipient " + common.EmailLogReference("person@example.com") + " is suppressed",
	} {
		assert.Contains(t, logged, line)
	}
	for _, address := range []string{"stranger@example.com", "person@example.com", "twin@example.com"} {
		assert.NotContains(t, strings.ToLower(logged), address)
	}
}

// captureResendEmails sends mail through a Resend stub, which waits for hold
// when it is set, and returns each delivered recipient and HTML body.
func captureResendEmails(t *testing.T, hold <-chan struct{}) <-chan [2]string {
	t.Helper()
	configureEmailDelivery(t, map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.com"})
	delivered := make(chan [2]string, 4)
	http.DefaultTransport = emailHTTPTransport(func(request *http.Request) (*http.Response, error) {
		if hold != nil {
			<-hold
		}
		var body struct {
			To   []string `json:"to"`
			HTML string   `json:"html"`
		}
		if err := common.DecodeJson(request.Body, &body); err != nil {
			return nil, err
		}
		delivered <- [2]string{strings.Join(body.To, ","), body.HTML}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"email-test-id"}`)), Header: make(http.Header)}, nil
	})
	return delivered
}

func nextEmail(t *testing.T, delivered <-chan [2]string) [2]string {
	t.Helper()
	select {
	case mail := <-delivered:
		return mail
	case <-time.After(5 * time.Second):
		require.FailNow(t, "no email was sent")
		return [2]string{}
	}
}

func TestEmailVerificationDoesNotRevealRegisteredAddresses(t *testing.T) {
	setupManageUserTestDB(t)
	delivered := captureResendEmails(t, nil)
	require.NoError(t, model.DB.Create(&model.User{Username: "registered", Email: "taken@example.com", Status: common.UserStatusEnabled, AffCode: "registered-aff"}).Error)
	send := func(email string) string {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodGet, "/api/verification?email="+email, nil)
		SendEmailVerification(context)
		return response.Body.String()
	}

	// Both addresses get the same response and one email each.
	assert.Equal(t, send("new-user@example.com"), send("taken@example.com"))
	fresh, registered := nextEmail(t, delivered), nextEmail(t, delivered)
	assert.Equal(t, "new-user@example.com", fresh[0])
	assert.Contains(t, fresh[1], "Your verification code is")
	// The registered address is told about its account and gets no code.
	assert.Equal(t, "taken@example.com", registered[0])
	assert.Contains(t, registered[1], "already has a")
	assert.NotContains(t, registered[1], "verification code is")

	// While the shared code store is down, both addresses fail alike and neither gets mail.
	useVerificationStore(t, "redis")
	server := miniredis.RunT(t)
	outage := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = outage.Close() })
	server.Close()
	common.RDB = outage
	unknownResponse, takenResponse := send("new-user@example.com"), send("taken@example.com")
	assert.Contains(t, unknownResponse, `"success":false`)
	assert.Equal(t, unknownResponse, takenResponse)
	select {
	case mail := <-delivered:
		assert.Fail(t, "an email was sent while no code could be stored", mail[0])
	default:
	}
}

func TestPasswordResetEmailDoesNotRevealRegisteredAddresses(t *testing.T) {
	setupManageUserTestDB(t)
	hold := make(chan struct{})
	delivered := captureResendEmails(t, hold)
	require.NoError(t, model.DB.Create(&model.User{Username: "registered", Email: "reset@example.com", Status: common.UserStatusEnabled, AffCode: "registered-aff"}).Error)
	send := func(email string) string {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+email, nil)
		SendPasswordResetEmail(context)
		return response.Body.String()
	}

	unknown := send("nobody@example.com")
	// The response for a registered address does not wait for the mail
	// server, which is still holding the reset email.
	responded := make(chan string, 1)
	go func() { responded <- send("reset@example.com") }()
	select {
	case registered := <-responded:
		assert.Equal(t, unknown, registered)
	case <-time.After(5 * time.Second):
		close(hold)
		require.FailNow(t, "the response waited for email delivery")
	}
	close(hold)
	mail := nextEmail(t, delivered)
	assert.Equal(t, "reset@example.com", mail[0])
	assert.Contains(t, mail[1], "/user/reset?email=reset%40example.com")
}

// A reset requested in any letter case reaches the account's own address, and
// its link names that address, escaped, so the reset applies to that account.
// Of older accounts whose addresses differ only in case, only the one spelled
// as typed can be reset, and an address matching none of them exactly gets no
// mail and the same response.
func TestPasswordResetMatchesAddressCaseAndNamesTheAccount(t *testing.T) {
	setupManageUserTestDB(t)
	delivered := captureResendEmails(t, nil)
	accounts := []model.User{
		{Username: "tagged", Email: "tag+box@example.com"},
		{Username: "legacy-upper", Email: "Twin@example.com", Password: "upper-hash"},
		{Username: "legacy-lower", Email: "twin@example.com", Password: "lower-hash"},
	}
	for i := range accounts {
		accounts[i].Status, accounts[i].AffCode = common.UserStatusEnabled, accounts[i].Username+"-aff"
		require.NoError(t, model.DB.Create(&accounts[i]).Error)
	}
	send := func(email string) string {
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+url.QueryEscape(email), nil)
		SendPasswordResetEmail(context)
		return response.Body.String()
	}
	linkPattern := regexp.MustCompile(`/user/reset\?email=([^&"]+)&(?:amp;)?token=([0-9a-f]+)`)
	reset := func(mail [2]string) string {
		match := linkPattern.FindStringSubmatch(mail[1])
		require.Len(t, match, 3, mail[1])
		email, err := url.QueryUnescape(match[1])
		require.NoError(t, err)
		body, err := common.Marshal(map[string]string{"email": email, "token": match[2]})
		require.NoError(t, err)
		response := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(response)
		context.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(string(body)))
		ResetPassword(context)
		return response.Body.String()
	}
	unknown := send("nobody@example.com")

	assert.Equal(t, unknown, send(" TAG+Box@Example.com "))
	mail := nextEmail(t, delivered)
	assert.Equal(t, "tag+box@example.com", mail[0])
	assert.Contains(t, mail[1], "/user/reset?email=tag%2Bbox%40example.com")
	assert.Contains(t, reset(mail), `"success":true`)

	assert.Equal(t, unknown, send("TWIN@example.com"))
	assert.Equal(t, unknown, send("Twin@example.com"))
	mail = nextEmail(t, delivered)
	assert.Equal(t, "Twin@example.com", mail[0])
	assert.Contains(t, reset(mail), `"success":true`)
	select {
	case extra := <-delivered:
		assert.Fail(t, "an ambiguous address was sent a reset email", extra[0])
	default:
	}
	var upper, lower model.User
	require.NoError(t, model.DB.First(&upper, accounts[1].Id).Error)
	require.NoError(t, model.DB.First(&lower, accounts[2].Id).Error)
	assert.NotEqual(t, "upper-hash", upper.Password)
	assert.Equal(t, "lower-hash", lower.Password)
}

// useVerificationStore runs a verification test against the in-memory store
// or the Redis store that several gateway instances share. It returns a
// function that lets the codes stored so far expire.
func useVerificationStore(t *testing.T, store string) (expire func()) {
	t.Helper()
	previousEnabled, previousClient, previousMinutes := common.RedisEnabled, common.RDB, common.VerificationValidMinutes
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB, common.VerificationValidMinutes = previousEnabled, previousClient, previousMinutes
	})
	if store == "memory" {
		common.RedisEnabled = false
		return func() { common.VerificationValidMinutes = 0 }
	}
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { assert.NoError(t, client.Close()) })
	common.RedisEnabled, common.RDB = true, client
	return func() { server.FastForward(time.Duration(common.VerificationValidMinutes) * time.Minute) }
}

func TestRegistrationEmailCodeIsRandomSingleUseAndAttemptLimited(t *testing.T) {
	for _, store := range []string{"memory", "redis"} {
		t.Run(store, func(t *testing.T) {
			setupManageUserTestDB(t)
			expire := useVerificationStore(t, store)
			delivered := captureResendEmails(t, nil)
			previous := []bool{common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled}
			common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled = true, true, true
			t.Cleanup(func() {
				common.RegisterEnabled, common.PasswordRegisterEnabled, common.EmailVerificationEnabled = previous[0], previous[1], previous[2]
			})
			codePattern := regexp.MustCompile(`<strong>([^<]*)</strong>`)
			sendCode := func(email string) string {
				response := httptest.NewRecorder()
				context, _ := gin.CreateTestContext(response)
				context.Request = httptest.NewRequest(http.MethodGet, "/api/verification?email="+email, nil)
				SendEmailVerification(context)
				require.Contains(t, response.Body.String(), `"success":true`)
				match := codePattern.FindStringSubmatch(nextEmail(t, delivered)[1])
				require.Len(t, match, 2)
				return match[1]
			}
			register := func(username, email, code string) string {
				body, err := common.Marshal(map[string]string{"username": username, "password": "register-password", "email": email, "verification_code": code})
				require.NoError(t, err)
				response := httptest.NewRecorder()
				context, _ := gin.CreateTestContext(response)
				context.Request = httptest.NewRequest(http.MethodPost, "/api/user/register", strings.NewReader(string(body)))
				Register(context)
				return response.Body.String()
			}
			const rejected = "Verification code is incorrect or has expired"

			code := sendCode("first@example.com")
			assert.Regexp(t, `^[0-9]{8}$`, code)
			if store == "redis" {
				// Another instance sees the code only through Redis, which
				// keeps its digest rather than the code.
				keys := common.RDB.Keys(t.Context(), "verification:*").Val()
				require.Len(t, keys, 1)
				assert.NotContains(t, fmt.Sprint(common.RDB.HGetAll(t.Context(), keys[0]).Val()), code)
				// Nothing outside Redis can accept the code either.
				require.NoError(t, common.RDB.FlushAll(t.Context()).Err())
				assert.Contains(t, register("first", "first@example.com", code), rejected)
				code = sendCode("first@example.com")
			}
			assert.Contains(t, register("first", "first@example.com", code), `"success":true`)
			// A used code cannot be replayed, even for a different username.
			assert.Contains(t, register("replayed", "first@example.com", code), rejected)

			// A sign-up refused for a taken username keeps its code for the retry,
			// and without a valid code the username check is not reached.
			code = sendCode("second@example.com")
			assert.Contains(t, register("first", "second@example.com", "x0000000"), rejected)
			assert.Contains(t, register("first", "second@example.com", code), "Username already exists")
			assert.Contains(t, register("second", "second@example.com", code), `"success":true`)
			assert.Contains(t, register("second-replay", "second@example.com", code), rejected)

			// Wrong codes are counted per address; the limit invalidates the real code.
			code = sendCode("guessed@example.com")
			for i := range common.VerificationCodeMaxFailures {
				assert.Contains(t, register("guessed", "guessed@example.com", fmt.Sprintf("x%07d", i)), rejected)
			}
			assert.Contains(t, register("guessed", "guessed@example.com", code), rejected)
			// A new code starts a new count.
			code = sendCode("guessed@example.com")
			assert.Contains(t, register("guessed", "guessed@example.com", "x0000000"), rejected)
			assert.Contains(t, register("guessed", "guessed@example.com", code), `"success":true`)

			// Expired codes are refused.
			code = sendCode("late@example.com")
			expire()
			assert.Contains(t, register("late", "late@example.com", code), rejected)
		})
	}
}

// A reset token carries 256 random bits, so wrong guesses cannot find it and
// must not void it either: anyone who knows the address could otherwise keep
// its owner from resetting the password. It works only once, also when the
// same link is submitted concurrently, and only until it expires.
func TestPasswordResetTokenSurvivesWrongGuessesAndWorksOnce(t *testing.T) {
	for _, store := range []string{"memory", "redis"} {
		t.Run(store, func(t *testing.T) {
			setupManageUserTestDB(t)
			expire := useVerificationStore(t, store)
			require.NoError(t, model.DB.Create(&model.User{Username: "resetting", Email: "resetting@example.com", Status: common.UserStatusEnabled, AffCode: "resetting-aff"}).Error)
			reset := func(token string) string {
				body, err := common.Marshal(map[string]string{"email": "resetting@example.com", "token": token})
				require.NoError(t, err)
				response := httptest.NewRecorder()
				context, _ := gin.CreateTestContext(response)
				context.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(string(body)))
				ResetPassword(context)
				return response.Body.String()
			}
			const rejected = "Password reset link is invalid or has expired"

			token := common.GenerateVerificationCode(0)
			require.NoError(t, common.RegisterVerificationCodeWithKey("resetting@example.com", token, common.PasswordResetPurpose))
			for i := range common.VerificationCodeMaxFailures + 1 {
				assert.Contains(t, reset(fmt.Sprintf("wrong-%d", i)), rejected)
			}
			assert.Contains(t, reset(token), `"success":true`)
			assert.Contains(t, reset(token), rejected)

			token = common.GenerateVerificationCode(0)
			require.NoError(t, common.RegisterVerificationCodeWithKey("resetting@example.com", token, common.PasswordResetPurpose))
			const submissions = 4
			var consumed atomic.Int32
			var wg sync.WaitGroup
			for range submissions {
				wg.Go(func() {
					if common.ConsumeVerificationCode("resetting@example.com", token, common.PasswordResetPurpose) {
						consumed.Add(1)
					}
				})
			}
			wg.Wait()
			assert.EqualValues(t, 1, consumed.Load())

			token = common.GenerateVerificationCode(0)
			require.NoError(t, common.RegisterVerificationCodeWithKey("resetting@example.com", token, common.PasswordResetPurpose))
			expire()
			assert.Contains(t, reset(token), rejected)
		})
	}
}

// Anyone who knows an address can ask for mail to it, limited only per
// client. Within the address's mail interval, in any letter case, a request
// is answered as usual but sends nothing and keeps the code already sent, and
// a later reset request does not void the link the owner already holds; using
// any reset link voids them all.
func TestVerificationMailsArePacedPerAddressAndKeepEarlierLinks(t *testing.T) {
	for _, store := range []string{"memory", "redis"} {
		t.Run(store, func(t *testing.T) {
			setupManageUserTestDB(t)
			useVerificationStore(t, store)
			delivered := captureResendEmails(t, nil)
			common.VerificationMailInterval = time.Minute
			// The in-memory store outlives the test; fresh addresses keep a
			// repeated run from meeting the mail interval of an earlier one.
			suffix := common.GenerateVerificationCode(8) + "@example.com"
			fresh, paced := "fresh-"+suffix, "paced-"+suffix
			require.NoError(t, model.DB.Create(&model.User{Username: "paced", Email: paced, Status: common.UserStatusEnabled, AffCode: "paced-aff"}).Error)
			request := func(handler gin.HandlerFunc, path string) string {
				response := httptest.NewRecorder()
				context, _ := gin.CreateTestContext(response)
				context.Request = httptest.NewRequest(http.MethodGet, path, nil)
				handler(context)
				return response.Body.String()
			}
			assertNoMail := func() {
				select {
				case mail := <-delivered:
					assert.Fail(t, "a mail was sent within the address's mail interval", mail[0])
				default:
				}
			}
			reset := func(token string) string {
				body, err := common.Marshal(map[string]string{"email": paced, "token": token})
				require.NoError(t, err)
				response := httptest.NewRecorder()
				context, _ := gin.CreateTestContext(response)
				context.Request = httptest.NewRequest(http.MethodPost, "/api/user/reset", strings.NewReader(string(body)))
				ResetPassword(context)
				return response.Body.String()
			}
			codePattern := regexp.MustCompile(`<strong>([^<]*)</strong>`)
			linkPattern := regexp.MustCompile(`/user/reset\?email=[^&"]+&(?:amp;)?token=([0-9a-f]+)`)

			// Registration codes, for free and registered addresses alike.
			sent := request(SendEmailVerification, "/api/verification?email="+fresh)
			mail := nextEmail(t, delivered)
			code := codePattern.FindStringSubmatch(mail[1])
			require.Len(t, code, 2)
			assert.Equal(t, sent, request(SendEmailVerification, "/api/verification?email="+strings.ToUpper(fresh)))
			assertNoMail()
			assert.True(t, common.CheckVerificationCode(fresh, code[1], common.EmailVerificationPurpose))
			assert.Equal(t, sent, request(SendEmailVerification, "/api/verification?email="+paced))
			assert.Equal(t, paced, nextEmail(t, delivered)[0])
			assert.Equal(t, sent, request(SendEmailVerification, "/api/verification?email="+paced))
			assertNoMail()

			// Password reset links.
			sent = request(SendPasswordResetEmail, "/api/reset_password?email="+paced)
			first := linkPattern.FindStringSubmatch(nextEmail(t, delivered)[1])
			require.Len(t, first, 2)
			assert.Equal(t, sent, request(SendPasswordResetEmail, "/api/reset_password?email="+strings.ToUpper(paced)))
			// The reset mail goes out in the background, so the paced request
			// is checked by its token instead: with these further tokens and
			// the next link the address holds exactly PasswordResetMaxTokens,
			// and a token stored by the paced request would evict the first.
			for range common.PasswordResetMaxTokens - 2 {
				require.NoError(t, common.RegisterVerificationCodeWithKey(paced, common.GenerateVerificationCode(0), common.PasswordResetPurpose))
			}
			// Once the interval has passed, a new request sends a new link
			// and the earlier one keeps working.
			common.VerificationMailInterval = 0
			assert.Equal(t, sent, request(SendPasswordResetEmail, "/api/reset_password?email="+paced))
			second := linkPattern.FindStringSubmatch(nextEmail(t, delivered)[1])
			require.Len(t, second, 2)
			assert.NotEqual(t, first[1], second[1])
			assertNoMail()
			assert.Contains(t, reset(first[1]), `"success":true`)
			assert.Contains(t, reset(second[1]), "Password reset link is invalid or has expired")

			// The tokens kept per address are bounded; the oldest goes first.
			tokens := make([]string, common.PasswordResetMaxTokens+1)
			for i := range tokens {
				tokens[i] = common.GenerateVerificationCode(0)
				require.NoError(t, common.RegisterVerificationCodeWithKey(paced, tokens[i], common.PasswordResetPurpose))
			}
			assert.False(t, common.CheckVerificationCode(paced, tokens[0], common.PasswordResetPurpose))
			assert.True(t, common.CheckVerificationCode(paced, tokens[1], common.PasswordResetPurpose))
			assert.True(t, common.CheckVerificationCode(paced, tokens[len(tokens)-1], common.PasswordResetPurpose))
		})
	}
}

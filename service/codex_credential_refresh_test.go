package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/constant"
	"github.com/SuperMind/supermind/model"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// The OAuth server rotates the refresh token on every use. Callers that found
// the same credential expired at once refresh it once and share the result;
// none of them spends the rotated refresh token again.
func TestRefreshCodexChannelCredentialRefreshesOnceForConcurrentCallers(t *testing.T) {
	previousDB, previousURL := model.DB, codexOAuthTokenURL
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}))
	model.DB = db
	t.Cleanup(func() {
		model.DB, codexOAuthTokenURL = previousDB, previousURL
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	var (
		serverMu     sync.Mutex
		validToken   = "rt-0"
		refreshCalls int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		serverMu.Lock()
		defer serverMu.Unlock()
		refreshCalls++
		w.Header().Set("Content-Type", "application/json")
		if r.PostForm.Get("refresh_token") != validToken {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		validToken = fmt.Sprintf("rt-%d", refreshCalls)
		_, _ = fmt.Fprintf(w, `{"access_token":"at-%d","refresh_token":%q,"expires_in":3600}`, refreshCalls, validToken)
	}))
	t.Cleanup(server.Close)
	codexOAuthTokenURL = server.URL

	channel := &model.Channel{
		Type:   constant.ChannelTypeCodex,
		Name:   "codex",
		Status: common.ChannelStatusEnabled,
		Key:    `{"access_token":"at-0","refresh_token":"rt-0","account_id":"acct"}`,
	}
	require.NoError(t, db.Create(channel).Error)

	const callers = 8
	start := make(chan struct{})
	results := make([]*CodexOAuthKey, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			<-start
			results[i], _, errs[i] = RefreshCodexChannelCredential(t.Context(), channel.Id, CodexCredentialRefreshOptions{StaleRefreshToken: "rt-0"})
		})
	}
	close(start)
	wg.Wait()

	assert.Equal(t, 1, refreshCalls)
	for i := range callers {
		require.NoError(t, errs[i])
		assert.Equal(t, "at-1", results[i].AccessToken)
		assert.Equal(t, "rt-1", results[i].RefreshToken)
	}
	stored, err := model.GetChannelById(channel.Id, true)
	require.NoError(t, err)
	storedKey, err := parseCodexOAuthKey(strings.TrimSpace(stored.Key))
	require.NoError(t, err)
	assert.Equal(t, "rt-1", storedKey.RefreshToken)
	assert.Equal(t, "acct", storedKey.AccountID)

	// A caller that holds the current credential refreshes it again.
	refreshed, _, err := RefreshCodexChannelCredential(t.Context(), channel.Id, CodexCredentialRefreshOptions{StaleRefreshToken: "rt-1"})
	require.NoError(t, err)
	assert.Equal(t, "at-2", refreshed.AccessToken)
	assert.Equal(t, 2, refreshCalls)
}

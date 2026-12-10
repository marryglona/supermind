package controller

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/middleware"
	"github.com/SuperMind/supermind/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type playgroundConversationResponse struct {
	ID        int             `json:"id"`
	Title     string          `json:"title"`
	Revision  int64           `json:"revision"`
	CreatedAt int64           `json:"created_at"`
	UpdatedAt int64           `json:"updated_at"`
	Messages  json.RawMessage `json:"messages"`
}

type playgroundConversationErrorResponse struct {
	Success bool   `json:"success"`
	Code    string `json:"code"`
}

// openPlaygroundConversationTestDB opens an empty database of dialect with the
// tables that conversations and account deletion use.
func openPlaygroundConversationTestDB(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	var db *gorm.DB
	if dialect == "sqlite" {
		var err error
		// The DSN parameters of a production SQLite database (common.SQLitePath).
		db, err = gorm.Open(sqlite.Open(t.TempDir()+"/playground.db?_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)&_txlock=immediate"), &gorm.Config{})
		require.NoError(t, err)
		previousDB, previousLogDB := model.DB, model.LOG_DB
		previousMain, previousLog := common.MainDatabaseType(), common.LogDatabaseType()
		t.Cleanup(func() {
			model.DB, model.LOG_DB = previousDB, previousLogDB
			common.SetDatabaseTypes(previousMain, previousLog)
			if sqlDB, err := db.DB(); err == nil {
				_ = sqlDB.Close()
			}
		})
		common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
		model.DB, model.LOG_DB = db, db
	} else {
		dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
		if dsn == "" {
			t.Skipf("TEST_%s_DSN is not configured", strings.ToUpper(dialect))
		}
		db = openTokenControllerExternalDB(t, dialect, dsn)
	}
	gin.SetMode(gin.TestMode)
	previousRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = previousRedis })
	db.Logger = logger.Default.LogMode(logger.Silent)
	require.NoError(t, db.AutoMigrate(
		&model.User{}, &model.PlaygroundConversation{},
		&model.UserSession{}, &model.TwoFA{}, &model.TwoFABackupCode{}, &model.AuthFlow{},
		&model.Token{}, &model.ExternalIdentityClaim{}, &model.UserAccessToken{}, &model.CasbinRule{},
	))
	// A second run must find nothing to change.
	require.NoError(t, db.AutoMigrate(&model.PlaygroundConversation{}))
	return db
}

// openIdleConnections opens n connections and returns them to db's pool, so
// the requests of a race test do not wait to dial the database one by one.
func openIdleConnections(t *testing.T, db *gorm.DB, n int) {
	t.Helper()
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxIdleConns(n)
	conns := make([]*sql.Conn, n)
	for i := range conns {
		conns[i], err = sqlDB.Conn(context.Background())
		require.NoError(t, err)
	}
	for _, conn := range conns {
		require.NoError(t, conn.Close())
	}
}

// concurrentTabs is how many requests a race test sends at once. On
// PostgreSQL each statement sees the latest commit, so two requests rarely
// overlap: with the row locks removed, two requests failed none of 20 runs,
// and sixteen failed 12 or more.
const concurrentTabs = 16

// sendFromTabs runs request once per tab, all released together, and counts
// the response statuses.
func sendFromTabs(t *testing.T, db *gorm.DB, request func(tab int) int) map[int]int {
	t.Helper()
	openIdleConnections(t, db, concurrentTabs)
	statuses := make([]int, concurrentTabs)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			<-start
			statuses[i] = request(i)
		})
	}
	close(start)
	wg.Wait()
	counts := map[int]int{}
	for _, status := range statuses {
		counts[status]++
	}
	return counts
}

func createPlaygroundConversationTestUser(t *testing.T, db *gorm.DB, name string) *model.User {
	t.Helper()
	user := &model.User{Username: name, Password: "unused-password", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1, AffCode: name}
	require.NoError(t, db.Create(user).Error)
	return user
}

// servePlaygroundConversation runs handler as userID. A []byte body is sent as
// is; any other body is sent as JSON.
func servePlaygroundConversation(t *testing.T, handler gin.HandlerFunc, method string, id int, body any, userID int) *httptest.ResponseRecorder {
	target := "/api/playground/conversations"
	if id != 0 {
		target += "/" + strconv.Itoa(id)
	}
	payload, ok := body.([]byte)
	if !ok && body != nil {
		var err error
		payload, err = common.Marshal(body)
		if err != nil {
			t.Errorf("marshal request body: %v", err)
		}
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(method, target, bytes.NewReader(payload))
	ctx.Request.Header.Set("Content-Type", "application/json")
	if id != 0 {
		ctx.Params = gin.Params{{Key: "id", Value: strconv.Itoa(id)}}
	}
	ctx.Set("id", userID)
	handler(ctx)
	return recorder
}

// callPlaygroundConversation runs handler as userID and returns the status and
// the response's data, or the whole body when the request failed.
func callPlaygroundConversation(t *testing.T, handler gin.HandlerFunc, method string, id int, body any, userID int) (int, []byte) {
	t.Helper()
	recorder := servePlaygroundConversation(t, handler, method, id, body, userID)
	response := decodeAPIResponse(t, recorder)
	if !response.Success {
		return recorder.Code, recorder.Body.Bytes()
	}
	return recorder.Code, response.Data
}

func playgroundConversationErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var response playgroundConversationErrorResponse
	require.NoError(t, common.Unmarshal(body, &response))
	assert.False(t, response.Success)
	return response.Code
}

func TestPlaygroundConversationRoutesRejectAccessTokens(t *testing.T) {
	for _, key := range []string{
		"GET /api/playground/conversations",
		"POST /api/playground/conversations",
		"GET /api/playground/conversations/:id",
		"PUT /api/playground/conversations/:id",
		"DELETE /api/playground/conversations/:id",
	} {
		rule, ok := middleware.AccessTokenRouteRule(key)
		require.True(t, ok, key)
		assert.Equal(t, "session", rule.Kind(), key)
	}
}

func TestPlaygroundConversations(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			db := openPlaygroundConversationTestDB(t, dialect)
			alice := createPlaygroundConversationTestUser(t, db, "pg-alice")
			bob := createPlaygroundConversationTestUser(t, db, "pg-bob")
			first := `[{"key":"m1","from":"user","versions":[{"id":"v1","content":"Привет"}]}]`
			second := `[{"key":"m1","from":"user","versions":[{"id":"v1","content":"Привет"}]},{"key":"m2","from":"assistant","versions":[{"id":"v2","content":"Здравствуйте"}]}]`

			status, data := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"title": "  Первый  ", "messages": json.RawMessage(first)}, alice.Id)
			require.Equal(t, http.StatusOK, status, string(data))
			var created playgroundConversationResponse
			require.NoError(t, common.Unmarshal(data, &created))
			assert.Equal(t, "Первый", created.Title, "the title is trimmed")
			assert.EqualValues(t, 1, created.Revision)

			t.Run("each user sees only their own conversations", func(t *testing.T) {
				status, data := callPlaygroundConversation(t, ListPlaygroundConversations, http.MethodGet, 0, nil, alice.Id)
				require.Equal(t, http.StatusOK, status)
				var list struct {
					Items []map[string]any `json:"items"`
				}
				require.NoError(t, common.Unmarshal(data, &list))
				require.Len(t, list.Items, 1)
				assert.EqualValues(t, created.ID, list.Items[0]["id"])
				assert.NotContains(t, list.Items[0], "messages", "the list leaves the messages out")

				status, data = callPlaygroundConversation(t, ListPlaygroundConversations, http.MethodGet, 0, nil, bob.Id)
				require.Equal(t, http.StatusOK, status)
				require.NoError(t, common.Unmarshal(data, &list))
				assert.Empty(t, list.Items)

				for _, call := range []struct {
					handler gin.HandlerFunc
					method  string
					body    any
				}{
					{GetPlaygroundConversation, http.MethodGet, nil},
					{UpdatePlaygroundConversation, http.MethodPut, map[string]any{"title": "taken", "messages": json.RawMessage(`[]`), "revision": 1}},
					{DeletePlaygroundConversation, http.MethodDelete, nil},
				} {
					status, body := callPlaygroundConversation(t, call.handler, call.method, created.ID, call.body, bob.Id)
					assert.Equal(t, http.StatusNotFound, status, call.method)
					assert.Equal(t, "PLAYGROUND_CONVERSATION_NOT_FOUND", playgroundConversationErrorCode(t, body), call.method)
				}

				status, data = callPlaygroundConversation(t, GetPlaygroundConversation, http.MethodGet, created.ID, nil, alice.Id)
				require.Equal(t, http.StatusOK, status)
				var stored playgroundConversationResponse
				require.NoError(t, common.Unmarshal(data, &stored))
				assert.JSONEq(t, first, string(stored.Messages), "bob changed nothing")
				assert.Equal(t, "Первый", stored.Title)
			})

			t.Run("a save based on an older revision is refused", func(t *testing.T) {
				status, data := callPlaygroundConversation(t, UpdatePlaygroundConversation, http.MethodPut, created.ID, map[string]any{"title": "Первый", "messages": json.RawMessage(second), "revision": created.Revision}, alice.Id)
				require.Equal(t, http.StatusOK, status, string(data))
				var saved playgroundConversationResponse
				require.NoError(t, common.Unmarshal(data, &saved))
				assert.Equal(t, created.Revision+1, saved.Revision)
				assert.Equal(t, created.CreatedAt, saved.CreatedAt)

				status, body := callPlaygroundConversation(t, UpdatePlaygroundConversation, http.MethodPut, created.ID, map[string]any{"title": "Другая вкладка", "messages": json.RawMessage(`[]`), "revision": created.Revision}, alice.Id)
				assert.Equal(t, http.StatusConflict, status)
				assert.Equal(t, "PLAYGROUND_CONVERSATION_STALE", playgroundConversationErrorCode(t, body))

				status, data = callPlaygroundConversation(t, GetPlaygroundConversation, http.MethodGet, created.ID, nil, alice.Id)
				require.Equal(t, http.StatusOK, status)
				var stored playgroundConversationResponse
				require.NoError(t, common.Unmarshal(data, &stored))
				assert.JSONEq(t, second, string(stored.Messages))
				assert.Equal(t, saved.Revision, stored.Revision)
				created = stored
			})

			t.Run("of saves based on the same revision one lands", func(t *testing.T) {
				counts := sendFromTabs(t, db, func(tab int) int {
					body := map[string]any{"title": "tab " + strconv.Itoa(tab), "messages": json.RawMessage(`[]`), "revision": created.Revision}
					return servePlaygroundConversation(t, UpdatePlaygroundConversation, http.MethodPut, created.ID, body, alice.Id).Code
				})
				assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: concurrentTabs - 1}, counts)
				var stored model.PlaygroundConversation
				require.NoError(t, db.First(&stored, created.ID).Error)
				assert.Equal(t, created.Revision+1, stored.Revision)
			})

			t.Run("a long conversation is stored whole", func(t *testing.T) {
				// 300,000 UTF-8 bytes: more than a MySQL text column holds.
				long := `[{"key":"m1","from":"user","versions":[{"id":"v1","content":"` + strings.Repeat("ж", 150_000) + `"}]}]`
				status, data := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": json.RawMessage(long)}, bob.Id)
				require.Equal(t, http.StatusOK, status, string(data))
				var saved playgroundConversationResponse
				require.NoError(t, common.Unmarshal(data, &saved))
				status, data = callPlaygroundConversation(t, GetPlaygroundConversation, http.MethodGet, saved.ID, nil, bob.Id)
				require.Equal(t, http.StatusOK, status)
				var stored playgroundConversationResponse
				require.NoError(t, common.Unmarshal(data, &stored))
				assert.JSONEq(t, long, string(stored.Messages))
			})

			t.Run("invalid bodies are refused", func(t *testing.T) {
				for name, test := range map[string]struct {
					body   any
					status int
					code   string
				}{
					"messages missing":    {map[string]any{"title": "x"}, http.StatusBadRequest, "INVALID_REQUEST"},
					"messages not a list": {map[string]any{"title": "x", "messages": json.RawMessage(`{"key":"m1"}`)}, http.StatusBadRequest, "INVALID_REQUEST"},
					"title too long":      {map[string]any{"title": strings.Repeat("я", playgroundConversationMaxTitleRunes+1), "messages": json.RawMessage(`[]`)}, http.StatusBadRequest, "PLAYGROUND_CONVERSATION_TITLE_INVALID"},
					"messages over 1 MiB": {map[string]any{"title": "x", "messages": json.RawMessage(`["` + strings.Repeat("a", playgroundConversationMaxMessagesBytes) + `"]`)}, http.StatusRequestEntityTooLarge, "PLAYGROUND_CONVERSATION_TOO_LARGE"},
					"body over the limit": {map[string]any{"title": "x", "messages": json.RawMessage(`["` + strings.Repeat("a", playgroundConversationMaxBodyBytes) + `"]`)}, http.StatusRequestEntityTooLarge, "PLAYGROUND_CONVERSATION_TOO_LARGE"},
					"messages not JSON":   {[]byte(`{"title":"x","messages":[}`), http.StatusBadRequest, "INVALID_REQUEST"},
				} {
					status, body := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, test.body, alice.Id)
					assert.Equal(t, test.status, status, name)
					assert.Equal(t, test.code, playgroundConversationErrorCode(t, body), name)
				}
				var count int64
				require.NoError(t, db.Model(&model.PlaygroundConversation{}).Where("user_id = ?", alice.Id).Count(&count).Error)
				assert.EqualValues(t, 1, count, "no refused body was stored")
			})

			t.Run("one user keeps at most the limit", func(t *testing.T) {
				seeded := make([]model.PlaygroundConversation, playgroundConversationLimit-2)
				for i := range seeded {
					seeded[i] = model.PlaygroundConversation{UserId: alice.Id, Messages: "[]", Revision: 1, CreatedAt: 1, UpdatedAt: 1}
				}
				require.NoError(t, db.CreateInBatches(seeded, 100).Error)
				// One place is left; several tabs take it at once.
				counts := sendFromTabs(t, db, func(int) int {
					return servePlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": json.RawMessage(`[]`)}, alice.Id).Code
				})
				assert.Equal(t, map[int]int{http.StatusOK: 1, http.StatusConflict: concurrentTabs - 1}, counts)
				status, body := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": json.RawMessage(`[]`)}, alice.Id)
				assert.Equal(t, http.StatusConflict, status)
				assert.Equal(t, "PLAYGROUND_CONVERSATION_LIMIT", playgroundConversationErrorCode(t, body))
				status, _ = callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": json.RawMessage(`[]`)}, bob.Id)
				assert.Equal(t, http.StatusOK, status, "another user's limit is their own")

				status, data := callPlaygroundConversation(t, ListPlaygroundConversations, http.MethodGet, 0, nil, alice.Id)
				require.Equal(t, http.StatusOK, status)
				var list struct {
					Items []playgroundConversationResponse `json:"items"`
				}
				require.NoError(t, common.Unmarshal(data, &list))
				require.Len(t, list.Items, playgroundConversationLimit)
				assert.Equal(t, created.ID, list.Items[1].ID, "most recently saved first: the new one, then the one saved above")
			})

			t.Run("one user's conversations share a byte limit", func(t *testing.T) {
				// sized returns a message list of exactly n bytes.
				sized := func(n int) json.RawMessage { return json.RawMessage(`["` + strings.Repeat("a", n-4) + `"]`) }
				dave := createPlaygroundConversationTestUser(t, db, "pg-dave")
				status, data := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": sized(20)}, dave.Id)
				require.Equal(t, http.StatusOK, status, string(data))
				var own playgroundConversationResponse
				require.NoError(t, common.Unmarshal(data, &own))
				// Another conversation leaves exactly 10 bytes free.
				filler := model.PlaygroundConversation{UserId: dave.Id, Messages: "[]", Size: playgroundConversationLimits.Bytes - 30, Revision: 1, CreatedAt: 1, UpdatedAt: 1}
				require.NoError(t, db.Create(&filler).Error)

				status, body := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": sized(11)}, dave.Id)
				assert.Equal(t, http.StatusConflict, status)
				assert.Equal(t, "PLAYGROUND_CONVERSATION_STORAGE_FULL", playgroundConversationErrorCode(t, body))
				status, body = callPlaygroundConversation(t, UpdatePlaygroundConversation, http.MethodPut, own.ID, map[string]any{"messages": sized(31), "revision": own.Revision}, dave.Id)
				assert.Equal(t, http.StatusConflict, status, "a save counts its new size, not its old one twice")
				assert.Equal(t, "PLAYGROUND_CONVERSATION_STORAGE_FULL", playgroundConversationErrorCode(t, body))
				status, data = callPlaygroundConversation(t, UpdatePlaygroundConversation, http.MethodPut, own.ID, map[string]any{"messages": sized(30), "revision": own.Revision}, dave.Id)
				require.Equal(t, http.StatusOK, status, "a save that fills the limit exactly fits: %s", data)
				require.NoError(t, common.Unmarshal(data, &own))
				status, data = callPlaygroundConversation(t, UpdatePlaygroundConversation, http.MethodPut, own.ID, map[string]any{"messages": sized(10), "revision": own.Revision}, dave.Id)
				require.Equal(t, http.StatusOK, status, string(data))
				status, _ = callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": sized(20)}, dave.Id)
				assert.Equal(t, http.StatusOK, status, "the freed bytes can be used again")
			})

			t.Run("deleting a conversation", func(t *testing.T) {
				status, _ := callPlaygroundConversation(t, DeletePlaygroundConversation, http.MethodDelete, created.ID, nil, alice.Id)
				require.Equal(t, http.StatusOK, status)
				status, body := callPlaygroundConversation(t, GetPlaygroundConversation, http.MethodGet, created.ID, nil, alice.Id)
				assert.Equal(t, http.StatusNotFound, status)
				assert.Equal(t, "PLAYGROUND_CONVERSATION_NOT_FOUND", playgroundConversationErrorCode(t, body))
			})

			t.Run("deleting an account deletes its conversations", func(t *testing.T) {
				count := func(userID int) int64 {
					var count int64
					require.NoError(t, db.Model(&model.PlaygroundConversation{}).Where("user_id = ?", userID).Count(&count).Error)
					return count
				}
				carol := createPlaygroundConversationTestUser(t, db, "pg-carol")
				status, _ := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": json.RawMessage(`[]`)}, carol.Id)
				require.Equal(t, http.StatusOK, status)
				require.NotZero(t, count(alice.Id))
				require.NotZero(t, count(carol.Id))
				bobBefore := count(bob.Id)

				_, err := model.DeleteUserById(alice.Id)
				require.NoError(t, err)
				assert.Zero(t, count(alice.Id), "soft delete")
				_, err = model.HardDeleteUserById(carol.Id)
				require.NoError(t, err)
				assert.Zero(t, count(carol.Id), "hard delete")
				assert.Equal(t, bobBefore, count(bob.Id), "other accounts keep theirs")

				// A request already past authentication when the account went.
				status, body := callPlaygroundConversation(t, CreatePlaygroundConversation, http.MethodPost, 0, map[string]any{"messages": json.RawMessage(`[]`)}, alice.Id)
				assert.Equal(t, http.StatusNotFound, status)
				assert.Equal(t, "PLAYGROUND_CONVERSATION_NOT_FOUND", playgroundConversationErrorCode(t, body))
			})
		})
	}
}

package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/SuperMind/supermind/common"
	"github.com/SuperMind/supermind/model"
	"github.com/gin-gonic/gin"
)

const (
	// playgroundConversationLimit is how many conversations one user can keep.
	playgroundConversationLimit = 200
	// playgroundConversationStorageMiB bounds the message bytes of all of one
	// user's conversations together.
	playgroundConversationStorageMiB = 20
	// playgroundConversationMaxMessagesBytes bounds the stored message list.
	// The console keeps at most 100 messages and 120,000 characters.
	playgroundConversationMaxMessagesBytes = 1 << 20
	// playgroundConversationMaxBodyBytes leaves room for the title and the
	// JSON around the message list.
	playgroundConversationMaxBodyBytes  = playgroundConversationMaxMessagesBytes + 16<<10
	playgroundConversationMaxTitleRunes = 120
)

var playgroundConversationLimits = model.PlaygroundConversationLimits{
	Count: playgroundConversationLimit,
	Bytes: playgroundConversationStorageMiB << 20,
}

type playgroundConversationRequest struct {
	Title    string            `json:"title"`
	Messages common.RawMessage `json:"messages"`
	Revision int64             `json:"revision"`
}

type playgroundConversationItem struct {
	model.PlaygroundConversation
	Messages common.RawMessage `json:"messages"`
}

// writePlaygroundConversationError responds with a stable code and a web
// console message.
func writePlaygroundConversationError(c *gin.Context, status int, code, key string, params ...map[string]any) {
	common.ApiErrorStatus(c, status, common.NewMessage(key, params...), gin.H{"code": code})
}

func writePlaygroundConversationNotFound(c *gin.Context) {
	writePlaygroundConversationError(c, http.StatusNotFound, "PLAYGROUND_CONVERSATION_NOT_FOUND", "Conversation not found.")
}

func writePlaygroundConversationStorageFull(c *gin.Context) {
	writePlaygroundConversationError(c, http.StatusConflict, "PLAYGROUND_CONVERSATION_STORAGE_FULL", "Your saved conversations have reached the {{size}} MB limit. Delete old ones to save more.", map[string]any{"size": playgroundConversationStorageMiB})
}

// writePlaygroundConversationStorageError logs a database failure and keeps
// its text out of the response.
func writePlaygroundConversationStorageError(c *gin.Context, err error) {
	common.SysError(common.LogText("playground conversation storage failed: %v", err))
	writePlaygroundConversationError(c, http.StatusInternalServerError, "PLAYGROUND_CONVERSATION_STORAGE_FAILED", "Database error, please contact the administrator")
}

func playgroundConversationID(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	return id, err == nil && id > 0
}

// readPlaygroundConversationRequest decodes and checks a create or save body.
// It writes the error response and returns false when the body is rejected.
func readPlaygroundConversationRequest(c *gin.Context) (playgroundConversationRequest, bool) {
	var req playgroundConversationRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, playgroundConversationMaxBodyBytes)
	if err := common.DecodeJsonBody(c.Request.Body, &req); err != nil {
		if common.IsRequestBodyTooLargeError(err) {
			writePlaygroundConversationError(c, http.StatusRequestEntityTooLarge, "PLAYGROUND_CONVERSATION_TOO_LARGE", "This conversation is too large to save.")
			return req, false
		}
		writePlaygroundConversationError(c, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body.")
		return req, false
	}
	req.Title = strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(req.Title) > playgroundConversationMaxTitleRunes {
		writePlaygroundConversationError(c, http.StatusBadRequest, "PLAYGROUND_CONVERSATION_TITLE_INVALID", "Conversation title must be at most {{max}} characters.", map[string]any{"max": playgroundConversationMaxTitleRunes})
		return req, false
	}
	if common.GetJsonType(req.Messages) != "array" {
		writePlaygroundConversationError(c, http.StatusBadRequest, "INVALID_REQUEST", "Invalid request body.")
		return req, false
	}
	if len(req.Messages) > playgroundConversationMaxMessagesBytes {
		writePlaygroundConversationError(c, http.StatusRequestEntityTooLarge, "PLAYGROUND_CONVERSATION_TOO_LARGE", "This conversation is too large to save.")
		return req, false
	}
	return req, true
}

// ListPlaygroundConversations returns the caller's conversations without
// their messages, most recently saved first.
func ListPlaygroundConversations(c *gin.Context) {
	conversations, err := model.ListPlaygroundConversations(c.GetInt("id"), playgroundConversationLimit)
	if err != nil {
		writePlaygroundConversationStorageError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": conversations})
}

func GetPlaygroundConversation(c *gin.Context) {
	id, ok := playgroundConversationID(c)
	if !ok {
		writePlaygroundConversationNotFound(c)
		return
	}
	conversation, err := model.GetPlaygroundConversation(c.GetInt("id"), id)
	if errors.Is(err, model.ErrPlaygroundConversationNotFound) {
		writePlaygroundConversationNotFound(c)
		return
	}
	if err != nil {
		writePlaygroundConversationStorageError(c, err)
		return
	}
	common.ApiSuccess(c, playgroundConversationItem{
		PlaygroundConversation: *conversation,
		Messages:               common.RawMessage(conversation.Messages),
	})
}

func CreatePlaygroundConversation(c *gin.Context) {
	req, ok := readPlaygroundConversationRequest(c)
	if !ok {
		return
	}
	conversation, err := model.CreatePlaygroundConversation(c.GetInt("id"), req.Title, string(req.Messages), playgroundConversationLimits)
	switch {
	case errors.Is(err, model.ErrPlaygroundConversationLimit):
		writePlaygroundConversationError(c, http.StatusConflict, "PLAYGROUND_CONVERSATION_LIMIT", "You can keep up to {{limit}} conversations. Delete old ones to start a new one.", map[string]any{"limit": playgroundConversationLimit})
	case errors.Is(err, model.ErrPlaygroundConversationStorageFull):
		writePlaygroundConversationStorageFull(c)
	case errors.Is(err, model.ErrPlaygroundConversationNotFound):
		writePlaygroundConversationNotFound(c)
	case err != nil:
		writePlaygroundConversationStorageError(c, err)
	default:
		common.ApiSuccess(c, conversation)
	}
}

// UpdatePlaygroundConversation replaces the title and messages of a
// conversation saved at the request's revision. A save based on an older
// revision is refused, so a second tab cannot silently overwrite the first.
func UpdatePlaygroundConversation(c *gin.Context) {
	id, ok := playgroundConversationID(c)
	if !ok {
		writePlaygroundConversationNotFound(c)
		return
	}
	req, ok := readPlaygroundConversationRequest(c)
	if !ok {
		return
	}
	conversation, err := model.UpdatePlaygroundConversation(c.GetInt("id"), id, req.Revision, req.Title, string(req.Messages), playgroundConversationLimits)
	switch {
	case errors.Is(err, model.ErrPlaygroundConversationStorageFull):
		writePlaygroundConversationStorageFull(c)
	case errors.Is(err, model.ErrPlaygroundConversationNotFound):
		writePlaygroundConversationNotFound(c)
	case errors.Is(err, model.ErrPlaygroundConversationStale):
		writePlaygroundConversationError(c, http.StatusConflict, "PLAYGROUND_CONVERSATION_STALE", "This conversation was changed in another tab. Reload it to continue.")
	case err != nil:
		writePlaygroundConversationStorageError(c, err)
	default:
		common.ApiSuccess(c, conversation)
	}
}

func DeletePlaygroundConversation(c *gin.Context) {
	id, ok := playgroundConversationID(c)
	if !ok {
		writePlaygroundConversationNotFound(c)
		return
	}
	err := model.DeletePlaygroundConversation(c.GetInt("id"), id)
	if errors.Is(err, model.ErrPlaygroundConversationNotFound) {
		writePlaygroundConversationNotFound(c)
		return
	}
	if err != nil {
		writePlaygroundConversationStorageError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

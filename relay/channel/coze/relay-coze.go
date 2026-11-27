package coze

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/SuperMind/supermind/common"
	relaycommon "github.com/SuperMind/supermind/relay/common"
	"github.com/SuperMind/supermind/relay/helper"
	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/relaykit/types"
	"github.com/SuperMind/supermind/service"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
)

func convertCozeChatRequest(c *gin.Context, request dto.GeneralOpenAIRequest) *CozeChatRequest {
	var messages []CozeEnterMessage
	// Convert the content of user messages to CozeMessage entries.
	for _, message := range request.Messages {
		if message.Role == "user" {
			messages = append(messages, CozeEnterMessage{
				Role:    "user",
				Content: message.Content,
				// TODO: support more content type
				ContentType: "text",
			})
		}
	}
	user := request.User
	if len(user) == 0 {
		user = json.RawMessage(helper.GetResponseID(c))
	}
	cozeRequest := &CozeChatRequest{
		BotId:              c.GetString("bot_id"),
		UserId:             user,
		AdditionalMessages: messages,
		Stream:             lo.FromPtrOr(request.Stream, false),
	}
	return cozeRequest
}

func cozeChatHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.SuperMindError) {
	if resp == nil {
		return nil, types.NewError(errors.New("nil response"), types.ErrorCodeBadResponseBody)
	}
	if resp.Body == nil {
		return nil, types.NewError(errors.New("nil response body"), types.ErrorCodeBadResponseBody)
	}
	defer service.CloseResponseBodyGracefully(resp)
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	// convert coze response to openai response
	var response dto.TextResponse
	var cozeResponse CozeChatDetailResponse
	response.Model = info.UpstreamModelName
	err = common.Unmarshal(responseBody, &cozeResponse)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, types.NewError(fmt.Errorf("coze response status: %d", resp.StatusCode), types.ErrorCodeBadResponseBody)
	}
	if cozeResponse.Code != 0 {
		return nil, types.NewError(errors.New(cozeResponse.Msg), types.ErrorCodeBadResponseBody)
	}
	// Read usage from the context.
	var usage dto.Usage
	usage.PromptTokens = c.GetInt("coze_input_count")
	usage.CompletionTokens = c.GetInt("coze_output_count")
	usage.TotalTokens = c.GetInt("coze_token_count")
	response.Usage = usage
	response.Id = helper.GetResponseID(c)

	var responseContent json.RawMessage
	for _, data := range cozeResponse.Data {
		if data.Type == "answer" {
			responseContent = data.Content
			response.Created = data.CreatedAt
		}
	}
	// Populate response.Choices.
	response.Choices = []dto.OpenAITextResponseChoice{
		{
			Index:        0,
			Message:      dto.Message{Role: "assistant", Content: responseContent},
			FinishReason: "stop",
		},
	}
	jsonResponse, err := common.Marshal(response)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	c.Writer.Header().Set("Content-Type", "application/json")
	c.Writer.WriteHeader(resp.StatusCode)
	_, _ = c.Writer.Write(jsonResponse)

	return &usage, nil
}

func cozeChatStreamHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*dto.Usage, *types.SuperMindError) {
	scanner := helper.NewStreamScanner(resp.Body)
	scanner.Split(bufio.ScanLines)
	helper.SetEventStreamHeaders(c)
	id := helper.GetResponseID(c)
	var responseText string

	var currentEvent string
	var currentData string
	var usage = &dto.Usage{}

	for scanner.Scan() {
		line := scanner.Text()

		if line == "" {
			if currentEvent != "" && currentData != "" {
				// handle last event
				handleCozeEvent(c, currentEvent, currentData, &responseText, usage, id, info)
				currentEvent = ""
				currentData = ""
			}
			continue
		}

		if strings.HasPrefix(line, "event:") {
			currentEvent = strings.TrimSpace(line[6:])
			continue
		}

		if strings.HasPrefix(line, "data:") {
			currentData = strings.TrimSpace(line[5:])
			continue
		}
	}

	// Last event
	if currentEvent != "" && currentData != "" {
		handleCozeEvent(c, currentEvent, currentData, &responseText, usage, id, info)
	}

	if err := scanner.Err(); err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	helper.Done(c)

	if usage.TotalTokens == 0 {
		usage = service.ResponseText2Usage(c, responseText, info.UpstreamModelName, c.GetInt("coze_input_count"))
	}

	return usage, nil
}

func handleCozeEvent(c *gin.Context, event string, data string, responseText *string, usage *dto.Usage, id string, info *relaycommon.RelayInfo) {
	switch event {
	case "conversation.chat.completed":
		// Decode the data as CozeChatResponseData.
		var chatData CozeChatResponseData
		err := common.Unmarshal([]byte(data), &chatData)
		if err != nil {
			common.SysLog(common.LogText("error_unmarshalling_stream_response: %s", err.Error()))
			return
		}

		usage.PromptTokens = chatData.Usage.InputCount
		usage.CompletionTokens = chatData.Usage.OutputCount
		usage.TotalTokens = chatData.Usage.TokenCount

		finishReason := "stop"
		stopResponse := helper.GenerateStopResponse(id, common.GetTimestamp(), info.UpstreamModelName, finishReason)
		_ = helper.ObjectData(c, stopResponse)

	case "conversation.message.delta":
		// Decode the data as CozeChatV3MessageDetail.
		var messageData CozeChatV3MessageDetail
		err := common.Unmarshal([]byte(data), &messageData)
		if err != nil {
			common.SysLog(common.LogText("error_unmarshalling_stream_response: %s", err.Error()))
			return
		}

		var content string
		err = common.Unmarshal(messageData.Content, &content)
		if err != nil {
			common.SysLog(common.LogText("error_unmarshalling_stream_response: %s", err.Error()))
			return
		}

		*responseText += content

		openaiResponse := dto.ChatCompletionsStreamResponse{
			Id:      id,
			Object:  "chat.completion.chunk",
			Created: common.GetTimestamp(),
			Model:   info.UpstreamModelName,
		}

		choice := dto.ChatCompletionsStreamResponseChoice{
			Index: 0,
		}
		choice.Delta.SetContentString(content)
		openaiResponse.Choices = append(openaiResponse.Choices, choice)

		_ = helper.ObjectData(c, openaiResponse)

	case "error":
		var errorData CozeError
		err := common.Unmarshal([]byte(data), &errorData)
		if err != nil {
			common.SysLog(common.LogText("error_unmarshalling_stream_response: %s", err.Error()))
			return
		}

		common.SysLog(common.LogText("stream event error: %v %v", errorData.Code, errorData.Message))
	}
}

func checkIfChatComplete(a *Adaptor, c *gin.Context, info *relaycommon.RelayInfo) (error, bool) {
	requestURL := fmt.Sprintf("%s/v3/chat/retrieve", info.ChannelBaseUrl)
	query := url.Values{}
	query.Set("conversation_id", c.GetString("coze_conversation_id"))
	query.Set("chat_id", c.GetString("coze_chat_id"))
	requestURL += "?" + query.Encode()
	// Include the conversation and chat IDs as query parameters in the GET request.
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, requestURL, nil)
	if err != nil {
		return err, false
	}
	err = a.SetupRequestHeader(c, &req.Header, info)
	if err != nil {
		return err, false
	}

	resp, err := doRequest(req, info) // Send the request.
	if err != nil {
		return err, false
	}
	if resp == nil { // Guard against a nil response from doRequest.
		return fmt.Errorf("resp is nil"), false
	}
	if resp.Body == nil {
		return fmt.Errorf("resp body is nil"), false
	}
	defer func() { _ = resp.Body.Close() }() // Close the response body on return.

	// Decode the response as CozeChatResponse.
	var cozeResponse CozeChatResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response body failed: %w", err), false
	}
	err = common.Unmarshal(responseBody, &cozeResponse)
	if err != nil {
		return fmt.Errorf("unmarshal response body failed: %w", err), false
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		if cozeResponse.Msg != "" {
			return fmt.Errorf("retrieve chat failed with status %d: %s", resp.StatusCode, cozeResponse.Msg), false
		}
		return fmt.Errorf("retrieve chat failed with status %d", resp.StatusCode), false
	}
	if cozeResponse.Code != 0 {
		if cozeResponse.Msg != "" {
			return fmt.Errorf("retrieve chat failed with code %d: %s", cozeResponse.Code, cozeResponse.Msg), false
		}
		return fmt.Errorf("retrieve chat failed with code %d", cozeResponse.Code), false
	}
	switch cozeResponse.Data.Status {
	case "completed":
		// Store usage in the context.
		c.Set("coze_token_count", cozeResponse.Data.Usage.TokenCount)
		c.Set("coze_output_count", cozeResponse.Data.Usage.OutputCount)
		c.Set("coze_input_count", cozeResponse.Data.Usage.InputCount)
		return nil, true
	case "failed", "canceled", "requires_action":
		if cozeResponse.Data.LastError.Message != "" {
			return fmt.Errorf("chat status: %s: %s", cozeResponse.Data.Status, cozeResponse.Data.LastError.Message), false
		}
		return fmt.Errorf("chat status: %s", cozeResponse.Data.Status), false
	case "":
		return errors.New("retrieve chat response missing status"), false
	default:
		return nil, false
	}
}

func getChatDetail(a *Adaptor, c *gin.Context, info *relaycommon.RelayInfo) (*http.Response, error) {
	requestURL := fmt.Sprintf("%s/v3/chat/message/list", info.ChannelBaseUrl)
	query := url.Values{}
	query.Set("conversation_id", c.GetString("coze_conversation_id"))
	query.Set("chat_id", c.GetString("coze_chat_id"))
	requestURL += "?" + query.Encode()
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("new request failed: %w", err)
	}
	err = a.SetupRequestHeader(c, &req.Header, info)
	if err != nil {
		return nil, fmt.Errorf("setup request header failed: %w", err)
	}
	resp, err := doRequest(req, info)
	if err != nil {
		return nil, fmt.Errorf("do request failed: %w", err)
	}
	if resp == nil || resp.Body == nil {
		if resp == nil {
			return nil, errors.New("message list returned nil response")
		}
		return nil, errors.New("message list returned nil response body")
	}
	return resp, nil
}

func doRequest(req *http.Request, info *relaycommon.RelayInfo) (*http.Response, error) {
	client, err := service.GetHttpClientWithProxySettings(info.ChannelSetting.Proxy, info.ChannelSetting)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil { // Handle errors from client.Do(req).
		return nil, fmt.Errorf("client.Do failed: %w", err)
	}
	// _ = resp.Body.Close()
	return resp, nil
}

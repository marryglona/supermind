package tencent

type TencentMessage struct {
	Role    string `json:"Role"`
	Content string `json:"Content"`
}

type TencentChatRequest struct {
	// Model name, e.g. hunyuan-lite, hunyuan-standard, hunyuan-standard-256K or hunyuan-pro.
	// See the [product overview](https://cloud.tencent.com/document/product/1729/104753) for model descriptions.
	//
	// Pricing varies by model; see the [purchasing guide](https://cloud.tencent.com/document/product/1729/97731).
	Model *string `json:"Model"`
	// Conversation history, oldest first.
	// Supply at most 40 messages. An optional system message must come first.
	// The remaining messages alternate between user and assistant, starting and ending with user.
	// Every user and assistant message must have nonempty content.
	// If the combined content exceeds the model's input limit, the oldest content is truncated (see the product overview).
	Messages []*TencentMessage `json:"Messages"`
	// Enable streaming responses. Defaults to false.
	// With streaming enabled, the API sends incremental results over SSE.
	// Concatenate Choices[n].Delta values to obtain the full result.
	// Without streaming, an ordinary HTTP request returns the final result
	// in Choices[n].Message once generation finishes.
	// Enable streaming for lower latency.
	//
	// SDKs read streaming and non-streaming responses differently; see examples/hunyuan/v20230901/ in the relevant SDK.
	Stream *bool `json:"Stream,omitempty"`
	// Nucleus sampling threshold.
	// Higher values increase output diversity.
	// Range: [0.0, 1.0]. If omitted, the model uses its recommended value.
	// Override only when needed; unsuitable values can reduce output quality.
	TopP *float64 `json:"TopP,omitempty"`
	// Sampling temperature.
	// Higher values make output more random; lower values make it more focused and deterministic.
	// Range: [0.0, 2.0]. If omitted, the model uses its recommended value.
	// Override only when needed; unsuitable values can reduce output quality.
	Temperature *float64 `json:"Temperature,omitempty"`
}

type TencentError struct {
	Code    int    `json:"Code"`
	Message string `json:"Message"`
}

type TencentUsage struct {
	PromptTokens     int `json:"PromptTokens"`
	CompletionTokens int `json:"CompletionTokens"`
	TotalTokens      int `json:"TotalTokens"`
}

type TencentResponseChoices struct {
	FinishReason string         `json:"FinishReason,omitempty"` // A value of "stop" marks the last stream event.
	Messages     TencentMessage `json:"Message"`                // Non-streaming content (up to 1,024 tokens); null when streaming.
	Delta        TencentMessage `json:"Delta"`                  // Streaming content (up to 1,024 tokens in total); null when not streaming.
}

type TencentChatResponse struct {
	Choices []TencentResponseChoices `json:"Choices,omitempty"` // Result choices.
	Created int64                    `json:"Created,omitempty"` // Unix timestamp.
	Id      string                   `json:"Id,omitempty"`      // Conversation ID.
	Usage   TencentUsage             `json:"Usage"`             // Token counts.
	Error   TencentError             `json:"Error"`             // Error details; may be null when unavailable.
	Note    string                   `json:"Note,omitempty"`    // Response note.
	ReqID   string                   `json:"Req_id,omitempty"`  // Unique ID returned for each request; include it when reporting issues with request parameters.
}

type TencentChatResponseSB struct {
	Response TencentChatResponse `json:"Response"`
}

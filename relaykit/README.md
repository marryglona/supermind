# RelayKit

RelayKit is a Go module that converts requests, non-streaming responses, and streaming events between OpenAI Chat Completions, OpenAI Responses, Anthropic Messages, and Gemini `generateContent`.

Originally part of [supermind](https://github.com/SuperMind/supermind), the module is available at `github.com/SuperMind/supermind/relaykit`. Its runtime dependencies are uuid, lo, gjson, and sjson. You can embed RelayKit in a Go gateway or proxy: RelayKit models and converts protocol data, and the host handles HTTP, SSE, channel selection, authentication, and billing.

## Supported conversions

All four protocols can be converted to one another. The same table applies to requests, non-streaming responses, and streaming responses:

| From / To | OpenAI Chat | OpenAI Responses | Claude Messages | Gemini |
|---|---:|---:|---:|---:|
| OpenAI Chat | | `good` | `fair` | `fair` |
| OpenAI Responses | `good` | | `fair` | `fair` |
| Claude Messages | `fair` | `fair` | | `discouraged` |
| Gemini | `fair` | `fair` | `discouraged` | |

`good` means the protocol structures are similar and most fields map directly. `fair` means the main content converts and diagnostics identify protocol-specific fields that cannot be represented. Gemini-to-Responses requests and responses, Claude-to-Responses responses, and Responses-to-Gemini responses go through OpenAI Chat. `discouraged` applies to requests and responses between Claude and Gemini: both directions need two steps through OpenAI Chat, so more fields may be lost. The result's `Steps` field gives the actual route and `Quality` gives its rating.

## Features

### Route selection

`ConvertRequest` and `ConvertResponse` infer the source protocol from the concrete DTO type; `NewResponseStreamState` takes the source and target formats explicitly. Each looks up a direct converter or a multi-step route. The result includes the source and target formats, converter ID, quality rating, steps taken, and diagnostics. To specify a route, use `ConvertRequestVia`. To select a converter by ID, use `ConvertRequestByID`, `ConvertResponseByID`, or `NewResponseStreamStateByID`.

### Tool calls

RelayKit converts function tool definitions, calls, and results across all four protocols. For Chat, Claude, and Gemini upstreams, it converts Responses custom tools and namespaced tools into ordinary function tools. It records the encoding in `convmeta.ResponsesToolState` so response conversion can restore the original Responses representation. Hosted web search uses `web_search_options` for Chat and the native web search tool definition for Responses, Claude, or Gemini. The host can override the encoding for a particular upstream with `Options.WebSearch`. If the target cannot represent part of another hosted tool, RelayKit reports the loss in diagnostics.

### Reasoning settings

`dto.ReasoningConversionState` carries reasoning effort, thinking budget, and whether to return thinking content. Each step of a multi-step route can read the original budget and effort. RelayKit adjusts Claude's `max_tokens` and budget to fit model limits and normalizes Gemini's `thinkingConfig` for the model. Diagnostics such as `claude_max_tokens_raised` and `claude_budget_adjusted` report these changes.

### Multimodal content

RelayKit converts image and file content blocks across protocols. When conversion requires fetching a URL or decoding a data URL, it calls the functions the host registered with `SetMediaResolver`. If no resolver is registered, conversion returns an error.

### Usage

Each response conversion returns a `dto.Usage` with input, output, and cache-hit counts. For Claude, it also breaks down cache writes by the 5-minute and 1-hour lifetimes. `Usage.BillingUsage` includes the original upstream usage structure and its protocol so the host can bill according to the provider's rules. Streaming conversions collect usage from multiple events in `ResponseStreamState`. When merging two usage records, functions such as `dto.MergeUsageNonZero` replace existing counts only when the incoming field is nonzero.

### Streaming

Each upstream stream has one `ResponseStreamState`, which assembles tool calls across events and tracks usage and completion. When the upstream ends, call `FinalizeStreamResponse` to emit any remaining terminal events and final usage. If the target is Responses and the upstream fails midstream, `FailResponsesStream` produces Responses error events. Set `ResponseStreamOptions.EmitSequenceNumber` to include `sequence_number` on each event.

### Host hooks

JSON encoding and decoding default to `encoding/json`. The host can install another codec at startup with `kitutil.SetCodec`; custom DTO `MarshalJSON` and `UnmarshalJSON` methods use the same codec. Use `kitutil.SetLogging` and `kitutil.SetSystemErrorLogging` to route messages about unexpected data structures to the host's logs. By default they go to stderr.

## Installation

RelayKit requires Go 1.25.1 or later. Releases are tagged `relaykit/vX.Y.Z`; `@latest` resolves to the latest release.

```bash
go get github.com/SuperMind/supermind/relaykit@latest
```

| Package | Contents |
|---|---|
| `relaykit/dto` | Request, response, streaming event, and usage types for all four protocols; channel, pricing, and user settings shared with the supermind host |
| `relaykit/types` | Shared types for protocol formats, errors, diagnostics, and file sources |
| `relaykit/relayconvert` | Entry points for request, response, and streaming conversions |
| `relaykit/relayconvert/convmeta` | Conversion context interface `Meta`, default implementation `Values`, and `Options` |
| `relaykit/relayconvert/reasoning` | Parsing, merging, and rendering reasoning settings, including parsing model name suffixes |
| `relaykit/relayconvert/kitutil` | JSON codec and logging hooks |
| `relaykit/reasonmap` | Finish reason mappings between Claude and OpenAI |

## Quick start

This example converts an OpenAI Chat Completions request to a Claude Messages request:

```go
package main

import (
	"context"
	"fmt"

	"github.com/SuperMind/supermind/relaykit/dto"
	"github.com/SuperMind/supermind/relaykit/relayconvert"
	"github.com/SuperMind/supermind/relaykit/relayconvert/convmeta"
	"github.com/SuperMind/supermind/relaykit/types"
)

func main() {
	maxTokens := uint(1024)
	request := &dto.GeneralOpenAIRequest{
		Model: "claude-sonnet-4-5",
		Messages: []dto.Message{
			{Role: "user", Content: "Hello!"},
		},
		MaxTokens: &maxTokens,
	}

	meta := &convmeta.Values{
		OriginModelName:     "client-model",
		UpstreamModelName:   request.Model,
		ChannelMetaAttached: true,
	}

	result, err := relayconvert.ConvertRequest(
		context.Background(),
		meta,
		types.RelayFormatClaude,
		request,
	)
	if err != nil {
		panic(err)
	}

	claudeRequest, ok := result.Value.(*dto.ClaudeRequest)
	if !ok {
		panic(fmt.Sprintf("unexpected result type %T", result.Value))
	}

	fmt.Printf("model=%s messages=%d\n", claudeRequest.Model, len(claudeRequest.Messages))
}
```

`ConvertRequest` infers the source format from the concrete request DTO type. It returns an error for `nil`, raw JSON, `map[string]any`, or other unsupported types.

### Non-streaming responses

Response conversion takes the same target format argument:

```go
result, err := relayconvert.ConvertResponse(
	ctx,
	meta,
	types.RelayFormatOpenAI,
	claudeResponse,
)
if err != nil {
	return err
}

openAIResponse := result.Value.(*dto.OpenAITextResponse)
usage := result.Usage
```

Supported response DTOs:

| Format | Non-streaming response | Streaming event |
|---|---|---|
| OpenAI Chat | `dto.OpenAITextResponse` | `dto.ChatCompletionsStreamResponse` |
| OpenAI Responses | `dto.OpenAIResponsesResponse` | `dto.ResponsesStreamResponse` |
| Claude Messages | `dto.ClaudeResponse` | `dto.ClaudeResponse` |
| Gemini | `dto.GeminiChatResponse` | `dto.GeminiChatResponse` |

### Streaming responses

Create a `ResponseStreamState` for each upstream stream and call `FinalizeStreamResponse` when it ends:

```go
state, err := relayconvert.NewResponseStreamState(
	types.RelayFormatOpenAI,
	types.RelayFormatOpenAIResponses,
	relayconvert.ResponseStreamOptions{
		ID:                 "resp_123",
		Model:              "gpt-4.1",
		IncludeUsage:       true,
		EmitSequenceNumber: true,
	},
)
if err != nil {
	return err
}

for _, chunk := range upstreamChunks {
	results, err := relayconvert.ConvertStreamResponseChunk(ctx, meta, state, chunk)
	if err != nil {
		return err
	}
	for _, result := range results {
		emit(result.Value)
	}
}

finalResults, err := relayconvert.FinalizeStreamResponse(ctx, meta, state)
if err != nil {
	return err
}
for _, result := range finalResults {
	emit(result.Value)
}

usage := state.Usage()
diagnostics := state.Diagnostics()
```

The host reads and writes SSE: decode each upstream event into the corresponding DTO, pass it to the converter, then encode and send the results downstream. Call `FinalizeStreamResponse` for every stream. Some converters emit their terminal events and final usage only at this point.

## Conversion context

Most basic conversions accept `nil` for `convmeta.Meta`. When you need model names, reasoning settings, tool encoding records, or streaming state, use `convmeta.Values` or implement `convmeta.Meta` in the host. In a custom implementation, each pointer-receiver method must return its zero value when the receiver is nil; the interface documentation explains why.

Pass per-request options in `convmeta.Options`:

```go
meta := &convmeta.Values{
	Options: &convmeta.Options{
		Claude: convmeta.ClaudeOptions{
			DefaultMaxTokens: func(model string) int {
				return 4096
			},
		},
		Gemini: convmeta.GeminiOptions{
			ThinkingAdapterEnabled: true,
		},
	},
}
```

| Option | Purpose |
|---|---|
| `Claude.DefaultMaxTokens` | Supplies `max_tokens` when converting to Claude if the source omits it |
| `Claude.ThinkingAdapterEnabled`, `Gemini.ThinkingAdapterEnabled` | Enable model name suffix handling (see below) |
| `Claude.ThinkingAdapterBudgetTokensPercentage`, `Gemini.ThinkingAdapterBudgetTokensPercentage` | Set the thinking budget as a percentage of `max_tokens` when suffix handling applies |
| `Claude.WebSearchToolVersion` | Selects the web search tool version for Claude; defaults to `web_search_20250305` |
| `Gemini.FunctionCallThoughtSignatureEnabled` | Attaches `thoughtSignature` to function call parts |
| `Gemini.SupportsImagine` | Checks whether the model supports image generation so the converter can switch response modalities |
| `Gemini.SafetySetting` | Returns the `safetySettings` threshold for each category |
| `ToolLossPolicy` | Controls how to handle tool behavior lost during conversion (see below) |
| `OpenRouterDialect` | Enables additional output fields that OpenRouter accepts; use for OpenRouter upstreams |
| `WebSearch` | Overrides hosted web search encoding for an upstream |
| `PreserveThinkingSuffix`, `PreserveEffortTail` | Select which model names retain their suffixes verbatim |

Claude requests require `max_tokens`. If the source omits it, RelayKit calls `Claude.DefaultMaxTokens`. If neither is available, conversion returns an error.

Set the request's `Model` to the upstream model name before calling RelayKit. For Claude and Gemini names with suffixes such as `-thinking`, `-nothinking`, `-thinking-<budget>`, or `-high`, call `reasoning.ParseClaudeModelSuffix` or `reasoning.ParseGeminiModelSuffix` before conversion. Pass `ThinkingAdapterEnabled` as `allowSuffixAlias`, convert the returned `Intent` with `reasoning.StateFromIntent`, store it in `Values.ReasoningConversion`, and put the stripped model name in the request. If suffix handling is disabled, both parsers return the name unchanged and the request fields supply the reasoning settings.

## Diagnostics and loss policy

Each result includes `Diagnostics`. Each diagnostic has a code, field path, description, severity, and source and target formats. A `warning` indicates a difference in presentation; an `error` indicates a change to tool behavior or content. Common codes include `hosted_web_search_omitted`, `trailing_assistant_omitted`, and `unsupported_media_type`.

`Options.ToolLossPolicy` controls how request conversion handles diagnostics:

- `allow` (default): complete the conversion and report all losses in diagnostics.
- `safe`: return a `*types.ConversionLossError` if any request diagnostic has severity `error`.
- `strict`: return that error for any request diagnostic.

Response and streaming conversions complete and return diagnostics under all three policies. For a stream, `state.Diagnostics()` returns all diagnostics collected so far, including those from chunks that produced no downstream event.

## Media resolution

Converting images between protocols may require fetching a URL or decoding a data URL. Register the host's resolver functions at startup:

```go
relayconvert.SetMediaResolver(relayconvert.MediaResolver{
	GetBase64Data:        getBase64Data,
	DecodeBase64FileData: decodeBase64FileData,
})
```

See `relayconvert.MediaResolver` for the function signatures. These functions perform any network requests. If conversion needs a resolver and none is registered, it returns an error.

## Conversion results

Request conversion returns a `relayconvert.RequestResult`; response conversion returns a `relayconvert.ResponseResult`. Their fields are:

- `Value`: converted DTO
- `From`, `To`: source and target formats
- `Converter`: converter ID
- `Quality`: quality rating
- `Steps`: steps taken during conversion
- `Diagnostics`: list of diagnostics
- `Usage`, `Stream` (response results only): normalized usage and whether the result came from a streaming conversion

## Development

Run the following in `relaykit/`:

```bash
GOWORK=off go build ./...
GOWORK=off go test ./...
```

`GOWORK=off` builds the module independently of the repository workspace, a required check for RelayKit changes in supermind. Golden tests cover the conversion matrix. If protocol output changes, confirm that the change is intended before updating the snapshots:

```bash
GOWORK=off go test ./relayconvert -run TestGolden -update
```

## Versioning

RelayKit is at `v0.x`. Public APIs and DTOs may change in minor releases; check release notes and serialized output before upgrading. Each protocol has fields that other protocols cannot represent. Add end-to-end tests for the tool calls, multimodal content, reasoning settings, and streaming scenarios your application uses.

## License

RelayKit is part of supermind and is licensed under the [GNU Affero General Public License v3.0](../LICENSE).

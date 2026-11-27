# TokenKit

TokenKit is a standalone Go module from [supermind](https://github.com/SuperMind/supermind). It counts or estimates tokens in language model requests without calling an upstream API.

Pass in text, or an image's dimensions and detail setting, to get a token count. The caller handles request parsing, image downloads, and billing. You can embed TokenKit in a Go gateway, proxy, or client without the main supermind module.

## Features

- Counts text tokens for GPT and o-series models with tiktoken: `cl100k_base` for GPT-4 and GPT-3.5, `o200k_base` for the rest.
- Estimates text tokens for Claude, Gemini, and other models using weights by character category. Separate weights account for the tokenizer change in Claude Opus 4.7.
- Calculates image tokens using provider sizing rules, including OpenAI detail levels and Gemini 3 media resolution.
- Requires no supermind host module, Gin, database, or global settings.

## Accuracy

The text weights were calibrated on 54 samples from Claude Code and Codex sessions, including tool definitions, calls, and outputs. Each sample was compared with the usage reported by the upstream provider.

| Model family | Model tested | Prompt bias / mean error | Output text bias / mean error |
|---|---|---|---|
| Claude (before 4.7) | claude-haiku-4-5 | +0.5% / 3.3% | −0.6% / 3.8% |
| Claude (4.7 and later) | claude-sonnet-5 | +0.3% / 3.5% | −1.1% / 4.3% |
| GPT (estimated) | gpt-5.6-luna | +0.9% / 2.9% | −1.8% / 5.3% |
| Gemini | gemini-3.7-flash | +0.7% / 4.2% | −1.3% / 4.7% |

For GPT, `Count` matches tiktoken with two known differences:
- A blank line containing only indentation spaces can count as one extra token because of the tokenization regex in tiktoken-go v0.8.1. This added three tokens across 1.2 MB of agent text.
- Unbroken runs longer than 1,024 bytes, such as Chinese text without punctuation or a long run of spaces, are counted in chunks. The measured error was below 0.5%. Without chunking, BPE time grows quadratically with run length: 100,000 consecutive Chinese characters took about 20 seconds, versus 0.1 seconds with chunking.

Estimates work best for agent traffic: code, JSON, command output, and mixed Chinese and English text. Short samples of a few hundred tokens can have larger relative errors.

The image rules match upstream measurements for OpenAI patches and tiles, both Claude resolution tiers, and Gemini 2.x tiles, with the exceptions noted under [Images](#images).

## Installation

TokenKit requires Go 1.26 or later.

```bash
go get github.com/SuperMind/supermind/tokenkit@latest
```

## Quick start

```go
package main

import (
	"fmt"

	"github.com/SuperMind/supermind/tokenkit"
)

func main() {
	prompt := "Read main.go and explain the init function."

	// Count with tiktoken for GPT; estimate for other models.
	fmt.Println(tokenkit.Count("gpt-5.6-sol", prompt))
	fmt.Println(tokenkit.Count("claude-opus-5-5", prompt))

	// Skip tokenization, for example to estimate completion tokens after a stream disconnects.
	fmt.Println(tokenkit.Estimate("gpt-5.6-sol", prompt))

	// A 1920×1080 screenshot.
	shot := tokenkit.Image{Width: 1920, Height: 1080}
	fmt.Println(tokenkit.ImageTokens("claude-opus-5-5", shot))  // 2694
	fmt.Println(tokenkit.ImageTokens("claude-haiku-4-5", shot)) // 1564
	shot.Detail = "low"
	fmt.Println(tokenkit.ImageTokens("gpt-5.6-sol", shot)) // 173
}
```

## Model families

`ModelFamily` matches names case-insensitively and accepts provider prefixes and date suffixes, such as `us.anthropic.claude-opus-4-7-v1:0` and `claude-sonnet-4-5-20250929`.

| Family | Matches | Text counting |
|---|---|---|
| `FamilyOpenAI` | Names containing `gpt-`, `o1`, `o3`, `o4`, or `chatgpt` | `Count` uses tiktoken; `Estimate` uses weights |
| `FamilyClaude` | Claude before 4.7, such as Haiku 4.5 and Sonnet 4.6 | Estimated |
| `FamilyClaude47` | Claude 4.7 and later, and names without a recognizable version; examples include Opus 4.7, Sonnet 5, Fable, and Mythos | Estimated |
| `FamilyGemini` | Names containing `gemini` | Estimated |
| `FamilyUnknown` | All other models | Estimated with uncalibrated weights |

The tokenizer used by Claude 4.7 and later produces about 30% more tokens for the same text, so the two Claude families use different weights.

## Images

`ImageTokens(model, Image)` returns the prompt token count for one image. `Image.Width` and `Image.Height` are in pixels; the fallback size is 1024×1024 when the dimensions are zero. `ImageNeedsSize` reports whether the model and detail setting require dimensions. If it returns false, the caller can skip reading the image.

| Model | Calculation |
|---|---|
| gpt-5.2 and later, gpt-6 | 32 px patches × 1.2, with scaling by model and detail; when detail is omitted, gpt-5.5 and later use `original` |
| gpt-5, gpt-5.1, gpt-4o, gpt-4.1, o1, o3 | 512 px tiles plus base tokens |
| Claude before 4.7 | ⌈width/28⌉ × ⌈height/28⌉ patches, with a 1,568 px longest side and at most 1,568 patches; add 4 tokens |
| Claude 4.7 and later | Same formula, with a 2,576 px longest side and at most 4,784 patches; add 3 tokens |
| Gemini 3 | Independent of dimensions: 280 / 560 / 1120 / 2240 tokens by media resolution; default 1120 |
| Gemini 2.x | 258 tokens if both sides are at most 384 px. Larger images use up to 12 square tiles plus one thumbnail, at 258 tokens each |
| Other models | 520 tokens per image |

Set `Image.Detail` to an OpenAI detail level (`low`, `high`, `auto`, `original`) or a Gemini media resolution (such as `MEDIA_RESOLUTION_LOW`). Each model family recognizes only its own values; for example, Gemini ignores `low`.

Caveats:

- Two rules follow observed billing rather than the published documentation. At `high` detail, gpt-5.5 and gpt-5.6 fit the image within 2048×2048, then scale the short side to 768 px; the documentation specifies a 2,500-patch budget instead. At `high` detail, gpt-6 fits the image within 2048×2048 before applying its 2,500-patch budget. The documentation omits that first step.
- Gemini 3 uses the documented values. Measured usage was 2% to 9% lower, depending on aspect ratio.
- TokenKit overcounts 4K images on Gemini 2.x: it returns 3,354 tokens for 3840×2160, versus 2,322 measured.
- Callers supply the dimensions, so they may be inaccurate or fabricated. Sides longer than 65,535 px are scaled down first, and the count is capped at 30,000 patches per image.

## Development

TokenKit must build independently of both the main supermind module and RelayKit. After making changes, run these commands in `tokenkit/`:

```bash
GOWORK=off go test ./...
GOWORK=off go build ./...
```

The expected counts in `image_test.go` come from upstream measurements. To remeasure after changing an image rule, send the same request once with the image and once without it. The difference in input tokens is the image's token count.

## Versioning and compatibility

TokenKit is at `v0.x`; its public API may change in minor releases. Text weights and image rules are recalibrated as upstream models change, so results for the same input may vary between versions.

## License

TokenKit is part of supermind and is licensed under the [GNU Affero General Public License v3.0](../LICENSE).

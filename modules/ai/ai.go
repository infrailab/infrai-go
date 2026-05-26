// Package ai exposes the ai.* capabilities: chat, embed, image, tts, asr, vision.
package ai

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/infrailab/infrai-go/streaming"
	"github.com/infrailab/infrai-go/transport"
)

// Module is the ai capability surface.
type Module struct {
	rt *transport.Transport
}

// New constructs a Module bound to rt.
func New(rt *transport.Transport) *Module { return &Module{rt: rt} }

// ChatMessage is one OpenAI-style chat message.
type ChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
	Name    string `json:"name,omitempty"`
}

// ChatRequest is the input to AI.Chat (and AI.ChatStream).
type ChatRequest struct {
	Messages          any           `json:"messages"` // string | []ChatMessage
	Quality           string        `json:"quality,omitempty"`
	Model             string        `json:"model,omitempty"`
	Vendor            string        `json:"vendor,omitempty"`
	Stream            bool          `json:"stream,omitempty"`
	Tools             []ToolDef     `json:"tools,omitempty"`
	CacheStrategy    string        `json:"cache_strategy,omitempty"`
	BatchMode         bool          `json:"batch_mode,omitempty"`
	MaxCostMultiplier float64       `json:"max_cost_multiplier,omitempty"`
	TimeoutSeconds    int           `json:"timeout_seconds,omitempty"`
	IdempotencyKey    string        `json:"idempotency_key,omitempty"`
	Strict            bool          `json:"strict,omitempty"`
}

// ToolDef describes one tool the model may call.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

// ChatData is the success payload of ai.chat.
type ChatData struct {
	Content      string   `json:"content"`
	FinishReason string   `json:"finish_reason"`
	Model        string   `json:"model"`
	Vendor       string   `json:"vendor"`
	ToolCalls    []any    `json:"tool_calls,omitempty"`
}

// ChatResponse wraps ChatData with the standard metadata envelope.
type ChatResponse struct {
	Ok       bool             `json:"ok"`
	Data     *ChatData        `json:"data,omitempty"`
	Metadata *ResultMetadata  `json:"metadata,omitempty"`
}

// ResultMetadata mirrors kernel/ResultMetadata.json.
type ResultMetadata struct {
	RequestID     string         `json:"request_id"`
	EntryForm     string         `json:"entry_form"`
	ClientLang    string         `json:"client_lang,omitempty"`
	ClientVersion string         `json:"client_version,omitempty"`
	CostUSD       float64        `json:"cost_usd"`
	CostBreakdown map[string]any `json:"cost_breakdown,omitempty"`
	CacheLayer    string         `json:"cache_layer,omitempty"`
}

// Chunk is one SSE chat-stream chunk.
type Chunk struct {
	Delta        string  `json:"delta,omitempty"`
	FinishReason string  `json:"finish_reason,omitempty"`
	Model        string  `json:"model,omitempty"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
}

// Chat performs a synchronous chat completion.
func (m *Module) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	var out ChatResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method:     http.MethodPost,
		Path:       "/v1/ai/chat",
		Body:       req,
		Capability: "ai.chat",
	}, &out)
	return &out, err
}

// ChatStream opens an SSE chat stream and returns two channels:
//   - chunks: closed when the stream ends naturally
//   - errs: receives a non-nil error on transport/SSE failures (single-shot)
func (m *Module) ChatStream(ctx context.Context, req *ChatRequest) (<-chan Chunk, <-chan error) {
	out := make(chan Chunk, 16)
	errs := make(chan error, 1)
	// shallow copy with stream=true so callers don't have to remember
	rcopy := *req
	rcopy.Stream = true
	go func() {
		defer close(out)
		defer close(errs)
		_, err := m.rt.Do(ctx, &transport.Request{
			Method:     http.MethodPost,
			Path:       "/v1/ai/chat",
			Body:       &rcopy,
			Capability: "ai.chat",
			Stream:     true,
			NoRetry:    true,
			OnResponse: func(r *http.Response) error {
				events, evErrs := streaming.Decode(ctx, r.Body)
				for ev := range events {
					if ev.Data == "[DONE]" {
						return nil
					}
					var c Chunk
					if err := json.Unmarshal([]byte(ev.Data), &c); err != nil {
						continue
					}
					select {
					case out <- c:
					case <-ctx.Done():
						return ctx.Err()
					}
				}
				return <-evErrs
			},
		}, nil)
		if err != nil {
			errs <- err
		}
	}()
	return out, errs
}

// EmbedRequest -> ai.embed.
type EmbedRequest struct {
	Input []string `json:"input"`
	Model string   `json:"model,omitempty"`
}

// EmbedResponse is the embed payload.
type EmbedResponse struct {
	Ok       bool            `json:"ok"`
	Data     *EmbedData      `json:"data,omitempty"`
	Metadata *ResultMetadata `json:"metadata,omitempty"`
}

// EmbedData carries the embedding vectors.
type EmbedData struct {
	Vectors [][]float32 `json:"vectors"`
	Model   string      `json:"model"`
	Dim     int         `json:"dim"`
}

// Embed computes vector embeddings for one or more inputs.
func (m *Module) Embed(ctx context.Context, req *EmbedRequest) (*EmbedResponse, error) {
	var out EmbedResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method:     http.MethodPost,
		Path:       "/v1/ai/embed",
		Body:       req,
		Capability: "ai.embed",
	}, &out)
	return &out, err
}

// ImageRequest -> ai.image (generate).
type ImageRequest struct {
	Prompt  string `json:"prompt"`
	Size    string `json:"size,omitempty"`
	Quality string `json:"quality,omitempty"`
	Model   string `json:"model,omitempty"`
	N       int    `json:"n,omitempty"`
}

// ImageResponse carries one or more generated images (as URLs).
type ImageResponse struct {
	Ok       bool            `json:"ok"`
	Data     *ImageData      `json:"data,omitempty"`
	Metadata *ResultMetadata `json:"metadata,omitempty"`
}

// ImageData holds the URLs of every generated image.
type ImageData struct {
	URLs  []string `json:"urls"`
	Model string   `json:"model"`
}

// Image generates one or more images from a prompt.
func (m *Module) Image(ctx context.Context, req *ImageRequest) (*ImageResponse, error) {
	var out ImageResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method:     http.MethodPost,
		Path:       "/v1/ai/image",
		Body:       req,
		Capability: "ai.image",
	}, &out)
	return &out, err
}

// TTSRequest -> ai.tts.
type TTSRequest struct {
	Text   string `json:"text"`
	Voice  string `json:"voice,omitempty"`
	Format string `json:"format,omitempty"`
}

// TTSResponse carries the generated audio URL.
type TTSResponse struct {
	Ok       bool            `json:"ok"`
	Data     *TTSData        `json:"data,omitempty"`
	Metadata *ResultMetadata `json:"metadata,omitempty"`
}

// TTSData wraps the audio URL.
type TTSData struct {
	AudioURL string `json:"audio_url"`
	Format   string `json:"format"`
}

// TTS synthesises speech.
func (m *Module) TTS(ctx context.Context, req *TTSRequest) (*TTSResponse, error) {
	var out TTSResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method:     http.MethodPost,
		Path:       "/v1/ai/tts",
		Body:       req,
		Capability: "ai.tts",
	}, &out)
	return &out, err
}

// ASRRequest -> ai.asr.
type ASRRequest struct {
	AudioURL string `json:"audio_url"`
	Language string `json:"language,omitempty"`
}

// ASRResponse carries the transcript text.
type ASRResponse struct {
	Ok       bool            `json:"ok"`
	Data     *ASRData        `json:"data,omitempty"`
	Metadata *ResultMetadata `json:"metadata,omitempty"`
}

// ASRData is the transcription result.
type ASRData struct {
	Text     string  `json:"text"`
	Language string  `json:"language,omitempty"`
	Duration float64 `json:"duration,omitempty"`
}

// ASR transcribes an audio URL.
func (m *Module) ASR(ctx context.Context, req *ASRRequest) (*ASRResponse, error) {
	var out ASRResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method:     http.MethodPost,
		Path:       "/v1/ai/asr",
		Body:       req,
		Capability: "ai.asr",
	}, &out)
	return &out, err
}

// VisionRequest -> ai.vision.
type VisionRequest struct {
	ImageURL string `json:"image_url"`
	Prompt   string `json:"prompt,omitempty"`
}

// VisionResponse wraps the vision data.
type VisionResponse struct {
	Ok       bool            `json:"ok"`
	Data     *ChatData       `json:"data,omitempty"`
	Metadata *ResultMetadata `json:"metadata,omitempty"`
}

// Vision performs a single-image multimodal completion.
func (m *Module) Vision(ctx context.Context, req *VisionRequest) (*VisionResponse, error) {
	var out VisionResponse
	_, err := m.rt.Do(ctx, &transport.Request{
		Method:     http.MethodPost,
		Path:       "/v1/ai/vision",
		Body:       req,
		Capability: "ai.vision",
	}, &out)
	return &out, err
}

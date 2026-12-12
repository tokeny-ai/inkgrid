package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"

	"github.com/tokeny-ai/inkgrid/internal/reactagent"
)

// Model provider glue: an OpenAI-compatible streamer (managed Tokeny gateway or BYOK) with retries
// for transient failures and the gateway's 402 mapped to INSUFFICIENT_CREDITS.

const (
	ErrCodeInsufficientCredits = "INSUFFICIENT_CREDITS"
	ErrCodeModelNotConfigured  = "inkgrid.ai.model_not_configured"
	ErrCodeInvalidRequest      = "inkgrid.ai.invalid_request"
	ErrCodeModelNoVision       = "inkgrid.ai.model_no_vision"

	defaultBaseURL = "https://api.deepseek.com/v1"
	defaultModel   = "deepseek-chat"
)

// ProviderConfig is the OpenAI-compatible model endpoint of a request (BYOK), or the managed
// gateway credentials the server substituted.
type ProviderConfig struct {
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
}

// RequestError is a request the agent refuses before calling a model (HTTP 400).
type RequestError struct {
	Code    string
	Message string
}

func (e *RequestError) Error() string { return e.Message }

// ErrModelNotConfigured is returned when neither a managed model nor a BYOK endpoint is configured.
var ErrModelNotConfigured = &RequestError{
	Code:    ErrCodeModelNotConfigured,
	Message: "尚未配置 AI 模型：请在 AI 设置中填写 OpenAI 兼容的模型服务地址与 API Key（DeepSeek / 通义千问 / OpenAI / Ollama 等），或登录 Tokeny 账号使用托管模型。",
}

// resolved fills defaults; a provider without endpoint and key is not configured.
func (p ProviderConfig) resolved() (ProviderConfig, error) {
	out := ProviderConfig{
		BaseURL: strings.TrimRight(strings.TrimSpace(p.BaseURL), "/"),
		APIKey:  strings.TrimSpace(p.APIKey),
		Model:   strings.TrimSpace(p.Model),
	}
	if out.BaseURL == "" && out.APIKey == "" {
		return out, ErrModelNotConfigured
	}
	if out.BaseURL == "" {
		out.BaseURL = defaultBaseURL
	}
	if out.Model == "" {
		out.Model = defaultModel
	}
	return out, nil
}

// Configured reports ErrModelNotConfigured when the provider cannot be used.
func (p ProviderConfig) Configured() error {
	_, err := p.resolved()
	return err
}

type InsufficientCreditsError struct {
	Detail string
}

func (e *InsufficientCreditsError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s: Tokeny 积分不足，请前往充值或领取每日免费积分（%s）", ErrCodeInsufficientCredits, e.Detail)
	}
	return fmt.Sprintf("%s: Tokeny 积分不足，请前往充值或领取每日免费积分", ErrCodeInsufficientCredits)
}

func IsInsufficientCreditsError(err error) bool {
	var target *InsufficientCreditsError
	return errors.As(err, &target)
}

// UpstreamError is a non-2xx answer of the model endpoint.
type UpstreamError struct {
	Status  int
	Message string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("模型服务返回 HTTP %d：%s", e.Status, e.Message)
}

// parseUpstreamHTTPError maps an upstream error response; balance errors become InsufficientCreditsError.
func parseUpstreamHTTPError(statusCode int, raw []byte) error {
	bodyStr := strings.TrimSpace(string(raw))
	var envelope struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &envelope)
	errCode := strings.ToUpper(strings.TrimSpace(envelope.Error.Code))
	if errCode == "" {
		errCode = strings.ToUpper(strings.TrimSpace(envelope.Code))
	}
	errMsg := strings.TrimSpace(envelope.Error.Message)
	if errMsg == "" {
		errMsg = strings.TrimSpace(envelope.Message)
	}
	upperBody := strings.ToUpper(bodyStr)
	if statusCode == http.StatusPaymentRequired ||
		errCode == "INSUFFICIENT_BALANCE" || errCode == "INSUFFICIENT_CREDITS" || errCode == "INSUFFICIENT_QUOTA" ||
		strings.Contains(upperBody, "INSUFFICIENT_BALANCE") || strings.Contains(upperBody, "INSUFFICIENT_CREDITS") ||
		strings.Contains(bodyStr, "余额不足") || strings.Contains(bodyStr, "积分不足") {
		return &InsufficientCreditsError{Detail: errMsg}
	}
	if errMsg == "" {
		errMsg = truncateRunes(bodyStr, 300)
	}
	return &UpstreamError{Status: statusCode, Message: errMsg}
}

// isRetryableUpstreamErr reports transient provider failures worth another attempt. Credit, auth
// and request errors are deterministic and never retried.
func isRetryableUpstreamErr(err error) bool {
	if err == nil || IsInsufficientCreditsError(err) || errors.Is(err, context.Canceled) {
		return false
	}
	var ue *UpstreamError
	if errors.As(err, &ue) {
		return ue.Status == http.StatusTooManyRequests || ue.Status == http.StatusRequestTimeout || ue.Status >= 500
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, reactagent.ErrStreamIdle) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

const (
	// streamRetries repeats a model call that failed before anything streamed.
	streamRetries = 2
	// modelCallMaxDuration caps one streaming call; silence is caught earlier by modelIdleTimeout.
	modelCallMaxDuration = 15 * time.Minute
	// modelIdleTimeout is how long a model may stay silent (thinking models pause before answering).
	modelIdleTimeout = 90 * time.Second
)

// streamRetryBaseDelay doubles per attempt (0.8 s, 1.6 s); a var so tests can shorten it.
var streamRetryBaseDelay = 800 * time.Millisecond

// retryingStreamer retries transient failures of a model call, but only while nothing has streamed
// yet: replaying a turn after deltas reached the client would duplicate text in the live UI
// (failures after the first byte are retried by the agent loop, which tells listeners first).
type retryingStreamer struct {
	inner reactagent.ModelStreamer
}

func newModelStreamer(p ProviderConfig, client *http.Client) reactagent.ModelStreamer {
	if client == nil {
		client = &http.Client{} // streaming calls are bounded by their context and the idle timeout
	}
	return &retryingStreamer{inner: reactagent.NewProviderStreamer(reactagent.ProviderConfig{
		Protocol:     "openai_compat",
		BaseURL:      p.BaseURL,
		APIKey:       p.APIKey,
		HTTPClient:   client,
		IdleTimeout:  modelIdleTimeout,
		MapHTTPError: parseUpstreamHTTPError,
	})}
}

func (s *retryingStreamer) StreamTurn(ctx context.Context, req reactagent.StreamRequest, onChunk func(reactagent.StreamChunk)) (*reactagent.StreamResponse, error) {
	for attempt := 0; ; attempt++ {
		streamed := false
		callCtx, cancel := context.WithTimeout(ctx, modelCallMaxDuration)
		resp, err := s.inner.StreamTurn(callCtx, req, func(ch reactagent.StreamChunk) {
			streamed = true
			if onChunk != nil {
				onChunk(ch)
			}
		})
		cancel()
		if err == nil {
			return resp, nil
		}
		if streamed || attempt >= streamRetries || ctx.Err() != nil || !isRetryableUpstreamErr(err) {
			return nil, err
		}
		timer := time.NewTimer(streamRetryBaseDelay << attempt)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

// modelContextWindow is the context window used for compaction: the client's catalog value when
// sent, otherwise a conservative estimate by model family. Too high an estimate is still safe: a
// provider rejecting the request as too long triggers compaction and a retry.
func modelContextWindow(fromClient int, model string) int {
	if fromClient >= 8_000 && fromClient <= 4_000_000 {
		return fromClient
	}
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "gemini"), strings.Contains(m, "gpt-4.1"):
		return 1_000_000
	case strings.Contains(m, "gpt-5"):
		return 400_000
	case strings.Contains(m, "claude"):
		return 200_000
	case strings.Contains(m, "gpt-4o"), strings.Contains(m, "o3"), strings.Contains(m, "o4"),
		strings.Contains(m, "deepseek"), strings.Contains(m, "qwen"), strings.Contains(m, "kimi"),
		strings.Contains(m, "moonshot"), strings.Contains(m, "glm"), strings.Contains(m, "doubao"):
		return 128_000
	}
	return 32_000
}

// ModelSupportsVision reports whether a model id is known to accept images.
func ModelSupportsVision(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return false
	}
	for _, h := range []string{
		"gpt-4o", "gpt-4.1", "gpt-4.5", "gpt-5", "o3", "o4",
		"claude-3", "claude-4", "claude-sonnet", "claude-opus", "claude-haiku-4",
		"gemini-", "qwen-vl", "qwen2-vl", "qwen2.5-vl", "qwen3-vl", "qvq",
		"glm-4v", "glm-4.5v", "doubao-vision", "doubao-1-5-vision", "doubao-seed",
		"kimi-latest", "step-1v", "internvl", "pixtral", "llava", "-vl", "vision",
	} {
		if strings.Contains(m, h) {
			return true
		}
	}
	return false
}

// modelAcceptsImages prefers the client's catalog knowledge and falls back to the model name.
func modelAcceptsImages(clientSays *bool, model string) bool {
	if clientSays != nil {
		return *clientSays
	}
	return ModelSupportsVision(model)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

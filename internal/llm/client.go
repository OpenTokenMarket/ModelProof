// Package llm calls an OpenAI-compatible or Anthropic-compatible endpoint
// and measures each call: the answer, the usage the endpoint reports, time to
// first token and output speed. Every call streams, so timing is real.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Protocols.
const (
	OpenAI    = "openai"
	Anthropic = "anthropic"
)

// Endpoint is what the user bought: an address, a key and a model ID.
type Endpoint struct {
	BaseURL  string `json:"base_url"`
	Key      string `json:"-"`
	Model    string `json:"model"`
	Protocol string `json:"protocol"`
}

// Message is one chat turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Tool is a function the model may call.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Request is one call.
type Request struct {
	System      string
	Messages    []Message
	MaxTokens   int
	Temperature *float64
	Tools       []Tool
}

// Result is what came back, with timings.
type Result struct {
	Text             string        `json:"-"`
	PromptTokens     int           `json:"prompt_tokens"`
	CompletionTokens int           `json:"completion_tokens"`
	TTFT             time.Duration `json:"ttft"`
	Total            time.Duration `json:"total"`
	// ToolCalls names the functions the model called.
	ToolCalls    []string `json:"tool_calls,omitempty"`
	FinishReason string   `json:"finish_reason,omitempty"`
	// Reasoning is how many characters of visible reasoning streamed before
	// the answer (reasoning_content, thinking blocks); not kept.
	Reasoning int `json:"reasoning,omitempty"`
	// Model is the model name the endpoint reported, if any.
	Model  string `json:"model,omitempty"`
	Status int    `json:"status"`
	// Streamed is false when the endpoint ignored stream=true and sent the
	// whole answer at once (timing then says nothing about speed).
	Streamed bool `json:"streamed"`
}

// OutputTPS is output tokens per second after the first token.
func (r Result) OutputTPS() float64 {
	gen := r.Total - r.TTFT
	if r.CompletionTokens < 2 || gen <= 0 {
		return 0
	}
	return float64(r.CompletionTokens-1) / gen.Seconds()
}

// Client calls one endpoint.
type Client struct {
	EP   Endpoint
	HTTP *http.Client
	// useMaxCompletion: the endpoint wants max_completion_tokens instead of
	// max_tokens (OpenAI reasoning models).
	useMaxCompletion atomic.Bool
	// addV1: the endpoint answered 404 without /v1 on the path.
	addV1 atomic.Bool
	// Retries overrides MaxRetries when set (>0).
	Retries int
	// Gate, when set, caps calls at once and backs off when the endpoint
	// says it is busy.
	Gate *Gate
}

// New returns a client with a generous timeout (long-context calls are slow).
// Proxies come from HTTP_PROXY / HTTPS_PROXY.
func New(ep Endpoint) *Client {
	return &Client{EP: ep, HTTP: &http.Client{Timeout: 10 * time.Minute}}
}

// APIError is an answer that is not a model reply: a non-200 status, or a
// 200 whose body is an error (gateways do that).
type APIError struct {
	Status     int
	Body       string
	RetryAfter time.Duration
}

func (e *APIError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Status, e.Body) }

// Errors that are not HTTP statuses.
var (
	ErrTruncated = errors.New("the answer stream ended before the model finished")
	ErrEmpty     = errors.New("the endpoint answered with nothing (no text, no tool call, no usage)")
)

var secretRe = regexp.MustCompile(`(?i)(sk-[A-Za-z0-9_\-]{8,}|tmk_[A-Za-z0-9_\-]{8,}|AIza[0-9A-Za-z_\-]{20,}|bearer\s+[A-Za-z0-9._\-]{12,})`)

// Redact hides keys in text that may be shown or saved (some gateways echo
// the key in their error messages).
func Redact(s string, keys ...string) string {
	for _, k := range keys {
		if len(k) >= 6 {
			s = strings.ReplaceAll(s, k, "***")
		}
	}
	return secretRe.ReplaceAllString(s, "***")
}

// SafeURL drops user:password@ and the query (which may hold a key) from an
// address before it is saved or shown.
func SafeURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return Redact(u)
	}
	p.User = nil
	p.RawQuery = ""
	p.Fragment = ""
	return p.String()
}

// Safe is the endpoint as it may be saved: no key, no secrets in the address.
func (ep Endpoint) Safe() Endpoint {
	ep.Key = ""
	ep.BaseURL = SafeURL(ep.BaseURL)
	return ep
}

type redacted struct {
	msg string
	err error
}

func (r *redacted) Error() string { return r.msg }
func (r *redacted) Unwrap() error { return r.err }

func (c *Client) redact(err error) error {
	if err == nil {
		return nil
	}
	var ae *APIError
	if errors.As(err, &ae) {
		ae.Body = Redact(ae.Body, c.EP.Key)
		return err
	}
	return &redacted{msg: Redact(err.Error(), c.EP.Key), err: err}
}

// NormalizeBase trims the address: no trailing slash, no pasted endpoint
// path (/chat/completions, /messages); for the Anthropic protocol no trailing
// /v1 (the path adds it).
func NormalizeBase(base, protocol string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	for _, suffix := range []string{"/chat/completions", "/completions", "/messages"} {
		base = strings.TrimSuffix(base, suffix)
	}
	if protocol == Anthropic {
		base = strings.TrimSuffix(base, "/v1")
	}
	return base
}

func (c *Client) url() string {
	base := NormalizeBase(c.EP.BaseURL, c.EP.Protocol)
	if c.EP.Protocol == Anthropic {
		return base + "/v1/messages"
	}
	hasV1 := strings.HasSuffix(base, "/v1") || strings.Contains(base, "/v1/")
	// Most OpenAI-compatible endpoints live under /v1: add it to a bare host,
	// or anywhere once the endpoint said 404 without it.
	if !hasV1 && (strings.Count(base, "/") <= 2 || c.addV1.Load()) {
		base += "/v1"
	}
	return base + "/chat/completions"
}

// Do runs one streamed call. Busy answers (429, 5xx, 529) and dropped or
// cut-off streams are tried again with growing pauses (honouring
// Retry-After), so a rate-limited reseller is measured, not failed. Keys
// never appear in the errors it returns.
func (c *Client) Do(ctx context.Context, req Request) (Result, error) {
	var res Result
	var err error
	adjusted := 0
	var busySince time.Time
	for attempt := 0; ; attempt++ {
		if c.Gate != nil {
			if err := c.Gate.Acquire(ctx); err != nil {
				return res, err
			}
		}
		res, err = c.do(ctx, req)
		if c.Gate != nil {
			busy := isBusy(err)
			canSlow := c.Gate.Release(busy, err == nil)
			// Too many at once: the gate slows down, so this answer does not
			// use up the call's retries. Once the gate is down to one call,
			// or after BusyBudget, busy answers count as usual.
			if busy && canSlow {
				if busySince.IsZero() {
					busySince = time.Now()
				}
				if time.Since(busySince) < BusyBudget {
					attempt--
					select {
					case <-time.After(busyPause()):
					case <-ctx.Done():
						return res, ctx.Err()
					}
					continue
				}
			}
		}
		var ae *APIError
		if errors.As(err, &ae) && adjusted < 2 {
			// Request shape the endpoint asks for: fix and retry at once.
			low := strings.ToLower(ae.Body)
			if ae.Status == 400 && strings.Contains(low, "max_completion_tokens") && !c.useMaxCompletion.Load() {
				c.useMaxCompletion.Store(true)
				adjusted++
				attempt--
				continue
			}
			if ae.Status == 404 && c.EP.Protocol != Anthropic && !c.addV1.Load() &&
				!strings.Contains(NormalizeBase(c.EP.BaseURL, OpenAI), "/v1") {
				c.addV1.Store(true)
				adjusted++
				attempt--
				continue
			}
		}
		limit := MaxRetries
		if c.Retries > 0 {
			limit = c.Retries
		}
		wait, retry := retryAfter(err, attempt)
		if attempt >= limit {
			retry = false
		}
		if !retry || ctx.Err() != nil {
			return res, c.redact(err)
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return res, ctx.Err()
		}
	}
}

// BusyBudget is how long one call keeps waiting for a slowing gate before
// busy answers use up its retries.
var BusyBudget = 3 * time.Minute

// busyPause spreads retries of refused calls over 0.5-1.5s so they do not
// come back in one wave.
func busyPause() time.Duration {
	return 500*time.Millisecond + time.Duration(rand.Int64N(int64(time.Second)))
}

// isBusy: the endpoint is at its limit (429/529), not out of money.
func isBusy(err error) bool {
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 429 && ae.Status != 529 {
		return false
	}
	low := strings.ToLower(ae.Body)
	return !strings.Contains(low, "quota") && !strings.Contains(low, "balance") && !strings.Contains(low, "insufficient")
}

// MaxRetries is how many times a busy call is tried again.
var MaxRetries = 5

func retryAfter(err error, attempt int) (time.Duration, bool) {
	if err == nil || attempt >= MaxRetries {
		return 0, false
	}
	wait := time.Duration(1<<attempt) * 1500 * time.Millisecond // 1.5s, 3s, 6s, 12s, 24s
	var ae *APIError
	if errors.As(err, &ae) {
		low := strings.ToLower(ae.Body)
		if strings.HasPrefix(ae.Body, "not a model answer") {
			return 0, false // a web page will not turn into an API
		}
		if strings.Contains(low, "quota") || strings.Contains(low, "balance") || strings.Contains(low, "insufficient") ||
			strings.Contains(low, "billing") || strings.Contains(low, "credit") {
			return 0, false // money, not load: waiting will not help
		}
		switch {
		case ae.Status == 429 || ae.Status == 529 || ae.Status >= 500 && ae.Status <= 504:
		default:
			return 0, false
		}
		if ae.RetryAfter > 0 && ae.RetryAfter <= 60*time.Second {
			wait = ae.RetryAfter
		}
		return wait, true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return 0, false
	}
	// A dropped connection, a cut-off stream or an empty answer: once more.
	return wait, attempt < 1
}

func parseRetryAfter(v string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// bodyError reads an error object out of a 200 body or SSE chunk.
func bodyError(b []byte) *APIError {
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	e, has := m["error"]
	if !has && m["type"] != "error" {
		return nil
	}
	if e == nil && m["type"] != "error" {
		return nil
	}
	text := strings.TrimSpace(string(b))
	if len(text) > 600 {
		text = text[:600]
	}
	status := 502
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "rate") || strings.Contains(low, "limit") || strings.Contains(low, "busy") ||
		strings.Contains(low, "capacity") || strings.Contains(low, "overloaded"):
		status = 429
	case strings.Contains(low, "auth") || strings.Contains(low, "api key") || strings.Contains(low, "invalid key"):
		status = 401
	case strings.Contains(low, "model") && (strings.Contains(low, "not found") || strings.Contains(low, "not exist") || strings.Contains(low, "unknown")):
		status = 404
	}
	return &APIError{Status: status, Body: text}
}

func (c *Client) do(ctx context.Context, req Request) (Result, error) {
	body, err := c.body(req)
	if err != nil {
		return Result{}, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url(), bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	if c.EP.Protocol == Anthropic {
		hr.Header.Set("x-api-key", c.EP.Key)
		hr.Header.Set("anthropic-version", "2023-06-01")
	}
	// Some Anthropic-style gateways want the Bearer form too.
	hr.Header.Set("Authorization", "Bearer "+c.EP.Key)
	start := time.Now()
	res, err := c.HTTP.Do(hr)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()
	out := Result{Status: res.StatusCode}
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return out, &APIError{Status: res.StatusCode, Body: strings.TrimSpace(string(b)), RetryAfter: parseRetryAfter(res.Header.Get("Retry-After"))}
	}
	br := bufio.NewReaderSize(res.Body, 64<<10)
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	stream := strings.Contains(ct, "event-stream")
	if !stream && !strings.Contains(ct, "json") {
		// No usable type: look at the first bytes.
		peek, _ := br.Peek(16)
		p := strings.TrimSpace(string(peek))
		switch {
		case strings.HasPrefix(p, "data:") || strings.HasPrefix(p, "event:") || strings.HasPrefix(p, ":"):
			stream = true
		case strings.HasPrefix(p, "{"):
		default:
			b, _ := io.ReadAll(io.LimitReader(br, 300))
			return out, &APIError{Status: 502, Body: "not a model answer (" + res.Header.Get("Content-Type") + "): " + strings.TrimSpace(string(b))}
		}
	}
	if !stream {
		// An endpoint that ignored stream=true.
		b, err := io.ReadAll(io.LimitReader(br, 8<<20))
		if err != nil {
			return out, err
		}
		if ae := bodyError(b); ae != nil {
			return out, ae
		}
		out.TTFT = time.Since(start)
		out.Total = out.TTFT
		if err := c.parseWhole(b, &out); err != nil {
			return out, err
		}
		return out, empty(out)
	}
	out.Streamed = true
	err = c.parseStream(br, start, &out)
	out.Total = time.Since(start)
	if out.TTFT == 0 {
		out.TTFT = out.Total
	}
	if err != nil {
		return out, err
	}
	return out, empty(out)
}

// empty says whether a reply holds nothing at all (a refusal by a filter
// is a reply).
func empty(r Result) error {
	if r.CompletionTokens == 0 && strings.TrimSpace(r.Text) == "" && len(r.ToolCalls) == 0 && r.Reasoning == 0 {
		switch strings.ToLower(r.FinishReason) {
		case "content_filter", "refusal", "safety":
			return nil
		}
		return ErrEmpty
	}
	return nil
}

func (c *Client) body(req Request) ([]byte, error) {
	max := req.MaxTokens
	if max <= 0 {
		max = 512
	}
	if c.EP.Protocol == Anthropic {
		m := map[string]any{"model": c.EP.Model, "max_tokens": max, "messages": req.Messages, "stream": true}
		if req.System != "" {
			m["system"] = req.System
		}
		if req.Temperature != nil {
			m["temperature"] = *req.Temperature
		}
		if len(req.Tools) > 0 {
			var tools []map[string]any
			for _, t := range req.Tools {
				tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "input_schema": t.Parameters})
			}
			m["tools"] = tools
		}
		return json.Marshal(m)
	}
	msgs := req.Messages
	if req.System != "" {
		msgs = append([]Message{{Role: "system", Content: req.System}}, msgs...)
	}
	m := map[string]any{"model": c.EP.Model, "messages": msgs, "stream": true,
		"stream_options": map[string]any{"include_usage": true}}
	if c.useMaxCompletion.Load() {
		m["max_completion_tokens"] = max
	} else {
		m["max_tokens"] = max
	}
	if req.Temperature != nil {
		m["temperature"] = *req.Temperature
	}
	if len(req.Tools) > 0 {
		var tools []map[string]any
		for _, t := range req.Tools {
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
				"name": t.Name, "description": t.Description, "parameters": t.Parameters}})
		}
		m["tools"] = tools
	}
	return json.Marshal(m)
}

// maxText caps how much answer text is kept.
const maxText = 1 << 20

func (c *Client) parseStream(r io.Reader, start time.Time, out *Result) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	var text, think strings.Builder
	tools := map[string]bool{}
	finished := false
	for sc.Scan() {
		line := sc.Text()
		if ev, ok := strings.CutPrefix(line, "event:"); ok && strings.TrimSpace(ev) == "error" {
			continue // the data line that follows carries it
		}
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			finished = true
			continue
		}
		if ae := bodyError([]byte(data)); ae != nil {
			return ae
		}
		var ev map[string]any
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		before := text.Len() + think.Len()
		if c.EP.Protocol == Anthropic {
			c.anthropicEvent(ev, &text, &think, tools, out)
			if t, _ := ev["type"].(string); t == "message_stop" {
				finished = true
			}
		} else {
			c.openaiChunk(ev, &text, &think, tools, out)
		}
		if out.FinishReason != "" {
			finished = true
		}
		// The first token is the first thing generated, reasoning included.
		if out.TTFT == 0 && (text.Len()+think.Len() > before || len(tools) > 0) {
			out.TTFT = time.Since(start)
		}
		if text.Len() > maxText {
			break
		}
	}
	out.Text = text.String()
	out.Reasoning = think.Len()
	for name := range tools {
		out.ToolCalls = append(out.ToolCalls, name)
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if !finished && text.Len() <= maxText {
		return ErrTruncated
	}
	return nil
}

func num(v any) int {
	f, _ := v.(float64)
	return int(f)
}

func (c *Client) openaiChunk(ev map[string]any, text, think *strings.Builder, tools map[string]bool, out *Result) {
	if m, ok := ev["model"].(string); ok && m != "" {
		out.Model = m
	}
	if u, ok := ev["usage"].(map[string]any); ok {
		if v := num(u["prompt_tokens"]); v > 0 {
			out.PromptTokens = v
		}
		if v := num(u["completion_tokens"]); v > 0 {
			out.CompletionTokens = v
		}
	}
	choices, _ := ev["choices"].([]any)
	for _, ch := range choices {
		cm, _ := ch.(map[string]any)
		if fr, ok := cm["finish_reason"].(string); ok && fr != "" {
			out.FinishReason = fr
		}
		delta, _ := cm["delta"].(map[string]any)
		if s, ok := delta["content"].(string); ok {
			text.WriteString(s)
		}
		for _, k := range []string{"reasoning_content", "reasoning"} {
			if s, ok := delta[k].(string); ok {
				think.WriteString(s)
			}
		}
		if tcs, ok := delta["tool_calls"].([]any); ok {
			for _, tc := range tcs {
				tm, _ := tc.(map[string]any)
				fn, _ := tm["function"].(map[string]any)
				if name, ok := fn["name"].(string); ok && name != "" {
					tools[name] = true
				}
			}
		}
	}
}

func (c *Client) anthropicEvent(ev map[string]any, text, think *strings.Builder, tools map[string]bool, out *Result) {
	switch ev["type"] {
	case "message_start":
		msg, _ := ev["message"].(map[string]any)
		if m, ok := msg["model"].(string); ok {
			out.Model = m
		}
		u, _ := msg["usage"].(map[string]any)
		out.PromptTokens = num(u["input_tokens"]) + num(u["cache_read_input_tokens"]) + num(u["cache_creation_input_tokens"])
	case "content_block_start":
		cb, _ := ev["content_block"].(map[string]any)
		if cb["type"] == "tool_use" {
			if name, ok := cb["name"].(string); ok {
				tools[name] = true
			}
		}
	case "content_block_delta":
		d, _ := ev["delta"].(map[string]any)
		if s, ok := d["text"].(string); ok {
			text.WriteString(s)
		}
		if s, ok := d["thinking"].(string); ok {
			think.WriteString(s)
		}
	case "message_delta":
		d, _ := ev["delta"].(map[string]any)
		if s, ok := d["stop_reason"].(string); ok {
			out.FinishReason = s
		}
		u, _ := ev["usage"].(map[string]any)
		if v := num(u["output_tokens"]); v > 0 {
			out.CompletionTokens = v
		}
		if v := num(u["input_tokens"]); v > 0 && out.PromptTokens == 0 {
			out.PromptTokens = v
		}
	}
}

func (c *Client) parseWhole(b []byte, out *Result) error {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	if c.EP.Protocol == Anthropic {
		if s, ok := m["model"].(string); ok {
			out.Model = s
		}
		content, _ := m["content"].([]any)
		var text strings.Builder
		for _, blk := range content {
			bm, _ := blk.(map[string]any)
			switch bm["type"] {
			case "text":
				s, _ := bm["text"].(string)
				text.WriteString(s)
			case "thinking":
				s, _ := bm["thinking"].(string)
				out.Reasoning += len(s)
			case "tool_use":
				if n, ok := bm["name"].(string); ok {
					out.ToolCalls = append(out.ToolCalls, n)
				}
			}
		}
		out.Text = text.String()
		u, _ := m["usage"].(map[string]any)
		out.PromptTokens = num(u["input_tokens"]) + num(u["cache_read_input_tokens"]) + num(u["cache_creation_input_tokens"])
		out.CompletionTokens = num(u["output_tokens"])
		out.FinishReason, _ = m["stop_reason"].(string)
		return nil
	}
	if s, ok := m["model"].(string); ok {
		out.Model = s
	}
	choices, _ := m["choices"].([]any)
	for _, ch := range choices {
		cm, _ := ch.(map[string]any)
		msg, _ := cm["message"].(map[string]any)
		s, _ := msg["content"].(string)
		out.Text += s
		if r, ok := msg["reasoning_content"].(string); ok {
			out.Reasoning += len(r)
		}
		out.FinishReason, _ = cm["finish_reason"].(string)
		tcs, _ := msg["tool_calls"].([]any)
		for _, tc := range tcs {
			tm, _ := tc.(map[string]any)
			fn, _ := tm["function"].(map[string]any)
			if n, ok := fn["name"].(string); ok {
				out.ToolCalls = append(out.ToolCalls, n)
			}
		}
	}
	u, _ := m["usage"].(map[string]any)
	out.PromptTokens = num(u["prompt_tokens"])
	out.CompletionTokens = num(u["completion_tokens"])
	return nil
}

// Detect tries the OpenAI protocol, then the Anthropic one, with a small
// call, and returns the protocol that answered. A key refused on one path
// may be right for the other, so both are tried before giving up.
func Detect(ctx context.Context, ep Endpoint) (string, error) {
	var first error
	for _, p := range []string{OpenAI, Anthropic} {
		ep.Protocol = p
		c := New(ep)
		c.Retries = 1 // detection should answer in seconds
		_, err := c.Do(ctx, Request{Messages: []Message{{Role: "user", Content: "Reply with OK."}}, MaxTokens: 16})
		if err == nil || errors.Is(err, ErrEmpty) {
			return p, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var ae *APIError
		if errors.As(err, &ae) && ae.Status != 404 && ae.Status != 405 && ae.Status != 401 && ae.Status != 403 {
			// The address speaks this protocol and said why it failed
			// (busy, upstream down, no balance...): that is the answer.
			return p, err
		}
		if first == nil || p == OpenAI {
			first = err
		} else if errors.As(first, &ae) && ae.Status == 404 {
			first = err // a key refusal says more than "not found"
		}
	}
	return "", first
}

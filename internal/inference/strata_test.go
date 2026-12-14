package inference

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/akynte/boundedcode/internal/config"
)

// Strata compatibility tests (Milestone 0, 2026-12-12).
//
// The recorded payloads are verbatim shapes from the live Strata 0.1.77
// server (docs/benchmarks/strata-probe-2026-12.md): a non-streaming answer
// with reasoning_content, usage details and llama.cpp-style timings
// including speculative-decoding counts; a streamed answer whose tool call
// arrives in argument fragments behind a keep-alive comment line; an answer
// whose max_tokens ran out inside the thinking; and the server's /props.
// The compat tests pin the request-shape rules: which providers keep the
// llama.cpp-only fields, and how thinking_budget_tokens travels.

// strataCompletion is a recorded non-streaming answer. The prompt carries
// 128 tokens of which 100 came from the server's prompt cache; 13 of the
// 16 completion tokens are reasoning; the MTP drafter proposed 10 tokens
// and the model kept all 10.
const strataCompletion = `{"id":"chatcmpl-probe-p2b","object":"chat.completion","created":1797071097,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"message":{"role":"assistant",` +
	`"content":"## Counting Primes Below 40","reasoning_content":"The user wants me to count the primes below 40."},` +
	`"finish_reason":"stop"}],"usage":{"prompt_tokens":128,"completion_tokens":16,"total_tokens":144,` +
	`"prompt_tokens_details":{"cached_tokens":100},"completion_tokens_details":{"reasoning_tokens":13}},` +
	`"timings":{"cache_n":100,"prompt_n":28,"prompt_ms":590.7,"prompt_per_token_ms":21.096,"prompt_per_second":47.4,` +
	`"predicted_n":16,"predicted_ms":172.1,"predicted_per_token_ms":10.756,"predicted_per_second":93.0,` +
	`"draft_n":10,"draft_n_accepted":10}}`

// strataStream is a recorded streamed answer: a keep-alive comment line,
// the role delta, reasoning deltas, then a tool call whose arguments
// arrive in fragments ("", "{", "\"a\":17,\"b\":23}"), the finish reason,
// a usage-only chunk with cached tokens, and [DONE].
const strataStream = ": keep-alive\n\n" +
	`data: {"id":"chatcmpl-probe-stream","object":"chat.completion.chunk","created":1797071107,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}` + "\n\n" +
	`data: {"id":"chatcmpl-probe-stream","object":"chat.completion.chunk","created":1797071107,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"delta":{"reasoning_content":"17 * 23"},"finish_reason":null}]}` + "\n\n" +
	`data: {"id":"chatcmpl-probe-stream","object":"chat.completion.chunk","created":1797071107,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"delta":{"reasoning_content":" is 391."},"finish_reason":null}]}` + "\n\n" +
	`data: {"id":"chatcmpl-probe-stream","object":"chat.completion.chunk","created":1797071107,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_d70ebd319cb2486e858c11f2",` +
	`"type":"function","function":{"name":"calc","arguments":""}}]},"finish_reason":null}]}` + "\n\n" +
	`data: {"id":"chatcmpl-probe-stream","object":"chat.completion.chunk","created":1797071107,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,` +
	`"function":{"arguments":"{\"a\":17,\"b\":23}"}}]},"finish_reason":null}]}` + "\n\n" +
	`data: {"id":"chatcmpl-probe-stream","object":"chat.completion.chunk","created":1797071107,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n" +
	`data: {"id":"chatcmpl-probe-stream","object":"chat.completion.chunk","created":1797071107,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[],` +
	`"usage":{"prompt_tokens":189,"completion_tokens":51,"total_tokens":240,` +
	`"prompt_tokens_details":{"cached_tokens":185},"completion_tokens_details":{"reasoning_tokens":13}},` +
	`"timings":{"cache_n":185,"prompt_n":4,"prompt_ms":27.5,"prompt_per_token_ms":6.875,"prompt_per_second":145.5,` +
	`"predicted_n":51,"predicted_ms":449.9,"predicted_per_token_ms":8.822,"predicted_per_second":113.4,` +
	`"draft_n":36,"draft_n_accepted":32}}` + "\n\n" +
	"data: [DONE]\n\n"

// strataLength is the recorded answer of a request whose max_tokens ran
// out inside the thinking: finish_reason "length", empty content, every
// completion token reasoning.
const strataLength = `{"id":"chatcmpl-probe-p8","object":"chat.completion","created":1797071621,` +
	`"model":"qwen4-35b-a3b-uncensored-q4_k_m","choices":[{"index":0,"message":{"role":"assistant",` +
	`"content":"","reasoning_content":"The user wants me to think about a paperclip. Let me think about"},"finish_reason":"length"}],` +
	`"usage":{"prompt_tokens":33,"completion_tokens":24,"total_tokens":57,"prompt_tokens_details":{"cached_tokens":0},` +
	`"completion_tokens_details":{"reasoning_tokens":24}}}`

// strataBadJSON is the recorded 400 of a malformed request body.
const strataBadJSON = `{"error":{"type":"invalid_request_error","message":"Expecting value: line 1 column 1 (char 0)"}}`

// strataProps is the recorded GET /props of Strata 0.1.77: the chat
// template (its reasoning rendering is what reasoning_history reads), the
// template capabilities, the build and the slot count.
const strataProps = `{"default_generation_settings":{"n_ctx":262144,"params":{"temperature":1.0,"top_p":0.95,"top_k":20,"n_predict":-1}},` +
	`"total_slots":1,"model_alias":"qwen4-35b-a3b-uncensored-q4_k_m",` +
	`"chat_template":"{%- macro render_reasoning(reasoning) -%}{%- if reasoning is string -%}{{ reasoning }}{%- endif -%}{%- endmacro -%}` +
	`{%- if message.reasoning_content is defined %}{%- set reasoning = message.reasoning_content -%}{%- endif -%}{{ reasoning }}</think>{{ answer }}",` +
	`"chat_template_caps":{"supports_tools":true,"supports_tool_calls":true,"supports_system_role":true,` +
	`"supports_parallel_tool_calls":true,"supports_preserve_reasoning":true},` +
	`"modalities":{"vision":true},"models_autoload":true,"is_sleeping":false,` +
	`"model_path":"/home/ali/qwen4-local/models/strata-prep/trunk40-unc-Q4_K_M.gguf","build_info":"Strata 0.1.77"}`

// TestRecordedCompletionAccounting feeds the recorded answer through the
// gateway: prompt, cached, evaluated, completion and reasoning tokens are
// counted from the shapes Strata reports, and the speculative-decoding
// counts are kept for the lab.
func TestRecordedCompletionAccounting(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, strataCompletion)
	}))
	t.Cleanup(srv.Close)
	g := &Gateway{Client: NewClient(srv.URL, 5*time.Second), Model: "qwen4-35b-a3b-uncensored-q4_k_m", KeepLog: true}
	status, _, err := g.Forward(context.Background(), "/v1/chat/completions", map[string]any{"messages": []any{}, "max_tokens": 2048})
	if err != nil || status != 200 {
		t.Fatalf("Forward: status %d err %v", status, err)
	}
	processed, generated, cached := g.Stats()
	if processed != 44 || generated != 16 || cached != 100 {
		t.Fatalf("Stats: processed %d generated %d cached %d; want 44/16/100", processed, generated, cached)
	}
	calls := g.Capabilities(context.Background())
	if calls.Source != "assumed" {
		t.Fatalf("capabilities source %q; the fake serves no /props", calls.Source)
	}
	log := g.CallLog()
	if len(log) != 1 {
		t.Fatalf("call log: %d entries", len(log))
	}
	cs := log[0]
	if cs.Prompt != 128 || cs.Cached != 100 || cs.Evaluated != 28 || cs.Completion != 16 {
		t.Fatalf("CallStat tokens: prompt %d cached %d evaluated %d completion %d", cs.Prompt, cs.Cached, cs.Evaluated, cs.Completion)
	}
	if cs.Reasoning != 13 || cs.ReasoningSource != "provider" {
		t.Fatalf("reasoning: %d from %q; want 13 from provider", cs.Reasoning, cs.ReasoningSource)
	}
	if cs.Drafted != 10 || cs.Accepted != 10 {
		t.Fatalf("speculative: drafted %d accepted %d; want 10/10", cs.Drafted, cs.Accepted)
	}
	if cs.PrefillMS != 590.7 || cs.DecodeMS != 172.1 {
		t.Fatalf("timings: prefill %v decode %v", cs.PrefillMS, cs.DecodeMS)
	}
}

// TestRecordedStreamFoldsToolCalls streams the recorded answer: the tool
// call's argument fragments are reassembled, the reasoning deltas reach
// the callback, and the usage-only chunk is metered.
func TestRecordedStreamFoldsToolCalls(t *testing.T) {
	srv := streamServer(t)
	g := &Gateway{Client: NewClient(srv.URL, 5*time.Second), Model: "m", KeepLog: true}
	var sawReasoning bool
	status, resp, err := g.Stream(context.Background(), "/v1/chat/completions", map[string]any{"messages": []any{}},
		func(d Delta) {
			if d.Reasoning != "" {
				sawReasoning = true
			}
		})
	if err != nil || status != 200 {
		t.Fatalf("Stream: status %d err %v", status, err)
	}
	if !sawReasoning {
		t.Fatal("reasoning deltas never reached the callback")
	}
	var folded struct {
		Choices []struct {
			Message struct {
				ReasoningContent string `json:"reasoning_content"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	b, _ := json.Marshal(resp)
	if err := json.Unmarshal(b, &folded); err != nil {
		t.Fatalf("folded answer: %v", err)
	}
	if len(folded.Choices) != 1 {
		t.Fatalf("folded choices: %d", len(folded.Choices))
	}
	c := folded.Choices[0]
	if c.FinishReason != "tool_calls" {
		t.Fatalf("finish reason %q", c.FinishReason)
	}
	if c.Message.ReasoningContent != "17 * 23 is 391." {
		t.Fatalf("reasoning %q", c.Message.ReasoningContent)
	}
	if len(c.Message.ToolCalls) != 1 {
		t.Fatalf("tool calls: %d", len(c.Message.ToolCalls))
	}
	tc := c.Message.ToolCalls[0]
	if tc.ID != "call_d70ebd319cb2486e858c11f2" || tc.Function.Name != "calc" || tc.Function.Arguments != `{"a":17,"b":23}` {
		t.Fatalf("tool call: %+v", tc)
	}
	if folded.Usage.PromptTokens != 189 {
		t.Fatalf("usage prompt %d", folded.Usage.PromptTokens)
	}
	_, generated, cached := g.Stats()
	if generated != 51 || cached != 185 {
		t.Fatalf("Stats: generated %d cached %d; want 51/185", generated, cached)
	}
	// The upstream below the gateway marks tool-call deltas as they are
	// reconstructed; the gateway's relay suppresses them because the
	// folded answer carries the tool calls.
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderLocal}
	var sawToolCall bool
	if _, _, err := u.Stream(context.Background(), map[string]any{"messages": []any{}},
		func(d Delta) {
			if d.ToolCall {
				sawToolCall = true
			}
		}); err != nil {
		t.Fatalf("upstream Stream: %v", err)
	}
	if !sawToolCall {
		t.Fatal("tool-call delta never reached the upstream callback")
	}
}

// streamServer answers every request with the recorded Strata stream.
func streamServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, strataStream)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestRecordedLengthFinishIsAnAnswer: max_tokens exhausted inside the
// thinking is an answer with finish_reason "length", not an error and not
// a complete answer. Callers decide what to do with it.
func TestRecordedLengthFinishIsAnAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, strataLength)
	}))
	t.Cleanup(srv.Close)
	g := &Gateway{Client: NewClient(srv.URL, 5*time.Second), Model: "m"}
	status, resp, err := g.Forward(context.Background(), "/v1/chat/completions", map[string]any{"messages": []any{}, "max_tokens": 24})
	if err != nil || status != 200 {
		t.Fatalf("Forward: status %d err %v", status, err)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	b, _ := json.Marshal(resp)
	if err := json.Unmarshal(b, &parsed); err != nil || len(parsed.Choices) != 1 {
		t.Fatalf("answer: %v", err)
	}
	if parsed.Choices[0].FinishReason != "length" || parsed.Choices[0].Message.Content != "" {
		t.Fatalf("finish %q content %q", parsed.Choices[0].FinishReason, parsed.Choices[0].Message.Content)
	}
}

// TestRecordedErrorAnswerKeepsStatus: the recorded malformed-JSON 400
// comes back as an error body with its status, not as a transport error.
func TestRecordedErrorAnswerKeepsStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(w, strataBadJSON)
	}))
	t.Cleanup(srv.Close)
	g := &Gateway{Client: NewClient(srv.URL, 5*time.Second), Model: "m"}
	status, resp, err := g.Forward(context.Background(), "/v1/chat/completions", map[string]any{"messages": []any{}})
	if err != nil {
		t.Fatalf("err %v", err)
	}
	if status != http.StatusBadRequest {
		t.Fatalf("status %d", status)
	}
	var parsed struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	b, _ := json.Marshal(resp)
	if err := json.Unmarshal(b, &parsed); err != nil || parsed.Error.Type != "invalid_request_error" {
		t.Fatalf("error body: %v %+v", err, parsed)
	}
}

// TestBadGatewayFaultIsResampled is the step-7 fault probe: a Strata
// engine restart answers 502 while it comes back. The retry policy
// resamples the request and the answer arrives once the engine is back;
// a server that never recovers surfaces the 502 after its attempts run
// out.
func TestBadGatewayFaultIsResampled(t *testing.T) {
	var posts atomic.Int32
	handle := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound) // no /props at this path
			return false
		}
		return true
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !handle(w, r) {
			return
		}
		if posts.Add(1) <= 2 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprint(w, `{"error":{"message":"engine restarting"}}`)
			return
		}
		_, _ = fmt.Fprint(w, strataCompletion)
	}))
	t.Cleanup(srv.Close)
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderOpenAICompatible,
		Path: "/chat/completions", Cloud: true, Retry: RetryPolicy{Attempts: 3, Base: time.Millisecond}}
	status, _, err := u.Complete(context.Background(), strataBody())
	if err != nil || status != http.StatusOK {
		t.Fatalf("status %d err %v; the two 502s should have been resampled", status, err)
	}
	if n := posts.Load(); n != 3 {
		t.Fatalf("chat posts = %d; want 3 (two 502s, then the answer)", n)
	}

	// A server that never recovers surfaces the 502 once attempts run out.
	posts.Store(0)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !handle(w, r) {
			return
		}
		posts.Add(1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = fmt.Fprint(w, `{"error":{"message":"engine restarting"}}`)
	}))
	t.Cleanup(srv2.Close)
	u2 := &OpenAIUpstream{Client: NewClient(srv2.URL, 5*time.Second), Name: ProviderOpenAICompatible,
		Path: "/chat/completions", Cloud: true, Retry: RetryPolicy{Attempts: 3, Base: time.Millisecond}}
	if status, _, err := u2.Complete(context.Background(), strataBody()); err != nil || status != http.StatusBadGateway {
		t.Fatalf("status %d err %v; want the 502 surfaced", status, err)
	}
	if n := posts.Load(); n != 3 {
		t.Fatalf("chat posts = %d; want 3 attempts before giving up", n)
	}
}

// strataBody is a request body carrying every field whose treatment the
// compat flags decide.
func strataBody() map[string]any {
	return map[string]any{
		"messages":               []any{map[string]any{"role": "user", "content": "hi"}},
		"max_tokens":             512,
		"top_k":                  20,
		"min_p":                  0.0,
		"repeat_penalty":         1.0,
		"chat_template_kwargs":   map[string]any{"enable_thinking": false},
		"thinking_budget_tokens": 32,
	}
}

// TestCompatOffStripsLlamaFieldsForCloud is the regression pin: a cloud
// provider with no compat flags keeps today's behaviour — the
// llama.cpp-only fields are removed.
func TestCompatOffStripsLlamaFieldsForCloud(t *testing.T) {
	rc := &recorder{answer: func(int, recorded) (int, string, http.Header) {
		return 200, strataCompletion, nil
	}}
	srv := rc.server(t)
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderOpenAICompatible, Path: "/chat/completions", Cloud: true}
	if _, _, err := u.Complete(context.Background(), strataBody()); err != nil {
		t.Fatal(err)
	}
	last := rc.last(t, "/chat/completions")
	for _, k := range []string{"top_k", "min_p", "repeat_penalty", "chat_template_kwargs", "thinking_budget_tokens"} {
		if _, ok := last.Body[k]; ok {
			t.Errorf("%s reached a cloud provider with compat off", k)
		}
	}
}

// TestCompatKeepLlamaFields: an OpenAI-compatible server that honours the
// llama.cpp-only fields (Strata does) receives them.
func TestCompatKeepLlamaFields(t *testing.T) {
	rc := &recorder{answer: func(int, recorded) (int, string, http.Header) {
		return 200, strataCompletion, nil
	}}
	srv := rc.server(t)
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderOpenAICompatible, Path: "/chat/completions", Cloud: true,
		Compat: config.Compat{KeepLlamaFields: true}}
	if _, _, err := u.Complete(context.Background(), strataBody()); err != nil {
		t.Fatal(err)
	}
	last := rc.last(t, "/chat/completions")
	for _, k := range []string{"top_k", "min_p", "repeat_penalty", "chat_template_kwargs"} {
		if _, ok := last.Body[k]; !ok {
			t.Errorf("%s missing although compat keeps llama fields", k)
		}
	}
}

// TestThinkingBudgetForwardedWhenSupported: the server-side reasoning
// budget travels when the provider honours it.
func TestThinkingBudgetForwardedWhenSupported(t *testing.T) {
	rc := &recorder{answer: func(int, recorded) (int, string, http.Header) {
		return 200, strataCompletion, nil
	}}
	srv := rc.server(t)
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderLocal, Compat: config.Compat{ThinkingBudget: true}}
	if _, _, err := u.Complete(context.Background(), strataBody()); err != nil {
		t.Fatal(err)
	}
	if v := rc.last(t, "/v1/chat/completions").Body["thinking_budget_tokens"]; v != float64(32) {
		t.Fatalf("thinking_budget_tokens %v; want 32", v)
	}
}

// TestThinkingBudgetStrippedWhenUnsupported: a provider that does not
// know the field never receives it.
func TestThinkingBudgetStrippedWhenUnsupported(t *testing.T) {
	rc := &recorder{answer: func(int, recorded) (int, string, http.Header) {
		return 200, strataCompletion, nil
	}}
	srv := rc.server(t)
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderOpenAI, Path: "/chat/completions", Cloud: true}
	if _, _, err := u.Complete(context.Background(), strataBody()); err != nil {
		t.Fatal(err)
	}
	if _, ok := rc.last(t, "/chat/completions").Body["thinking_budget_tokens"]; ok {
		t.Fatal("thinking_budget_tokens reached a provider without the compat flag")
	}
}

// TestThinkingBudgetDefaultInjected: the configured default budget is
// sent when the caller set none; a caller's own value wins over it.
func TestThinkingBudgetDefaultInjected(t *testing.T) {
	rc := &recorder{answer: func(int, recorded) (int, string, http.Header) {
		return 200, strataCompletion, nil
	}}
	srv := rc.server(t)
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderLocal, Compat: config.Compat{ThinkingBudget: true}, ThinkingBudget: 24576}
	body := strataBody()
	delete(body, "thinking_budget_tokens")
	if _, _, err := u.Complete(context.Background(), body); err != nil {
		t.Fatal(err)
	}
	if v := rc.last(t, "/v1/chat/completions").Body["thinking_budget_tokens"]; v != float64(24576) {
		t.Fatalf("thinking_budget_tokens %v; want the configured default 24576", v)
	}
	// A caller-supplied value wins over the default.
	if _, _, err := u.Complete(context.Background(), strataBody()); err != nil {
		t.Fatal(err)
	}
	if v := rc.last(t, "/v1/chat/completions").Body["thinking_budget_tokens"]; v != float64(32) {
		t.Fatalf("thinking_budget_tokens %v; want the caller's 32", v)
	}
}

// TestThinkingBudgetLocalDefault: a local or external server (llama.cpp-
// compatible; Cloud unset) receives thinking_budget_tokens by default — no
// compat flag needed. This pins the 2026-12 fix: external-mode models
// (Strata) previously thought unbudgeted because the compat flag was never
// set, so reasoning consumed the whole attempt budget.
func TestThinkingBudgetLocalDefault(t *testing.T) {
	rc := &recorder{answer: func(int, recorded) (int, string, http.Header) {
		return 200, strataCompletion, nil
	}}
	srv := rc.server(t)
	// A caller's own value travels to a local provider without a compat flag.
	u := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderLocal, ThinkingBudget: 4096}
	if _, _, err := u.Complete(context.Background(), strataBody()); err != nil {
		t.Fatal(err)
	}
	if v := rc.last(t, "/v1/chat/completions").Body["thinking_budget_tokens"]; v != float64(32) {
		t.Fatalf("thinking_budget_tokens %v; want the caller's 32", v)
	}
	// With no caller value, the configured default travels by default.
	body := strataBody()
	delete(body, "thinking_budget_tokens")
	u2 := &OpenAIUpstream{Client: NewClient(srv.URL, 5*time.Second), Name: ProviderLocal, ThinkingBudget: 4096}
	if _, _, err := u2.Complete(context.Background(), body); err != nil {
		t.Fatal(err)
	}
	if v := rc.last(t, "/v1/chat/completions").Body["thinking_budget_tokens"]; v != float64(4096) {
		t.Fatalf("thinking_budget_tokens %v; want the default 4096", v)
	}
}

// strataServer serves the recorded /props at the server root and 404s
// every other props path — Strata serves /props at the root while the
// chat API lives under /v1.
func strataServer(t *testing.T, withProps bool) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/props" && withProps:
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, strataProps)
		case r.URL.Path == "/v1/chat/completions" || r.URL.Path == "/chat/completions":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, strataCompletion)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestPropsDiscoveredAtRoot: an external server whose BaseURL ends in
// /v1 still finds its capabilities: /props lives at the root.
func TestPropsDiscoveredAtRoot(t *testing.T) {
	srv := strataServer(t, true)
	u := &OpenAIUpstream{Client: NewClient(srv.URL+"/v1", 5*time.Second), Name: ProviderLocal}
	caps := u.Capabilities(context.Background())
	if caps.Source != "server" {
		t.Fatalf("capabilities source %q; want server", caps.Source)
	}
	if caps.Server != "Strata 0.1.77" {
		t.Fatalf("server %q", caps.Server)
	}
	if !caps.ToolCalls || !caps.PreserveReasoning || !caps.PromptProgress {
		t.Fatalf("caps: tool-calls %v preserve-reasoning %v prompt-progress %v", caps.ToolCalls, caps.PreserveReasoning, caps.PromptProgress)
	}
	// The Qwen4 template renders reasoning_content from the history, so
	// reasoning_history: auto sends it back (the prompt cache stays valid).
	if !caps.ReasoningRoundTrip {
		t.Fatal("reasoning round-trip false although the template renders reasoning_content")
	}
}

// TestPropsAbsentAssumesConservative: a server without /props keeps the
// assumed capabilities: no round-trip unless reasoning_history says keep.
func TestPropsAbsentAssumesConservative(t *testing.T) {
	srv := strataServer(t, false)
	u := &OpenAIUpstream{Client: NewClient(srv.URL+"/v1", 5*time.Second), Name: ProviderLocal}
	caps := u.Capabilities(context.Background())
	if caps.Source != "assumed" {
		t.Fatalf("capabilities source %q; want assumed", caps.Source)
	}
	if caps.ReasoningRoundTrip {
		t.Fatal("round-trip true although no /props and reasoning_history is auto")
	}
	keep := &OpenAIUpstream{Client: NewClient(srv.URL+"/v1", 5*time.Second), Name: ProviderLocal, Reasoning: ReasoningKeep}
	if !keep.Capabilities(context.Background()).ReasoningRoundTrip {
		t.Fatal("reasoning_history: keep must round-trip whatever /props says")
	}
}

// TestExternalRoundTripKeepsReasoningInHistory: with the discovered
// template, an assistant message's reasoning_content survives into the
// request the server receives (OpenHands drops it for unknown models;
// the gateway restores it).
func TestExternalRoundTripKeepsReasoningInHistory(t *testing.T) {
	rc := &recorder{answer: func(_ int, r recorded) (int, string, http.Header) {
		if r.Path == "/props" {
			return 200, strataProps, nil
		}
		return 200, strataCompletion, nil
	}}
	srv := rc.server(t)
	u := &OpenAIUpstream{Client: NewClient(srv.URL+"/v1", 5*time.Second), Name: ProviderLocal}
	body := map[string]any{
		"messages": []any{
			map[string]any{"role": "user", "content": "What is 25*4?"},
			map[string]any{"role": "assistant", "content": "100", "reasoning_content": "25*4 is simple multiplication."},
		},
	}
	if _, _, err := u.Complete(context.Background(), body); err != nil {
		t.Fatal(err)
	}
	last := rc.last(t, "/chat/completions")
	msgs, _ := last.Body["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages: %v", last.Body["messages"])
	}
	assistant, _ := msgs[1].(map[string]any)
	if assistant["reasoning_content"] != "25*4 is simple multiplication." {
		t.Fatalf("reasoning_content %v; the discovered template renders it, so auto must keep it", assistant["reasoning_content"])
	}
}

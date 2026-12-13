package pi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/akynte/boundedcode/internal/inference"
)

// ProviderID is the models.json provider key the adapter writes for Pi and
// the --provider value it passes. Pi's chat-completion requests arrive at the
// gateway server below instead of at a real provider, so every model call is
// metered, budgeted and compatibility-shaped by the gateway.
const ProviderID = "bc-gateway"

// TunnelPort is the TCP port the sandbox's bridge listens on for the gateway
// inside an isolated sandbox's network namespace (the network proxy uses
// 3128). Pi is configured with this port's URL; the bridge forwards each
// connection to the gateway's Unix socket on the host.
const TunnelPort = "3129"

// gatewayServer exposes one inference gateway to a Pi subprocess as an
// OpenAI-compatible endpoint: on a free localhost port for host execution,
// or on a Unix socket that an isolated sandbox's bridge exposes on
// TunnelPort inside the sandbox's network namespace.
//
// Streaming completions are answered as SSE: every delta the gateway
// receives from the model is forwarded as a chat.completion.chunk as it
// arrives, so Pi displays text live and an abort reaches the server
// mid-generation. A final chunk carries tool_calls, finish_reason and usage.
type gatewayServer struct {
	ln         net.Listener
	gw         *inference.Gateway
	srv        *http.Server
	baseURL    string
	socketPath string // non-empty for Unix sockets: removed on Close
}

// serveGateway starts the server on 127.0.0.1:<free port> (host execution).
func serveGateway(gw *inference.Gateway) (*gatewayServer, error) {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	g := &gatewayServer{ln: ln, gw: gw, baseURL: "http://" + ln.Addr().String() + "/v1"}
	g.srv = &http.Server{Handler: g, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = g.srv.Serve(ln) }()
	return g, nil
}

// serveGatewayUnix listens on the Unix socket at path. An isolated
// sandbox's bridge exposes the socket on port inside the sandbox, and Pi is
// configured with that port's URL. The socket file is removed on Close.
func serveGatewayUnix(gw *inference.Gateway, path, port string) (*gatewayServer, error) {
	_ = os.Remove(path)
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, err
	}
	g := &gatewayServer{ln: ln, gw: gw, socketPath: path, baseURL: "http://127.0.0.1:" + port + "/v1"}
	g.srv = &http.Server{Handler: g, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = g.srv.Serve(ln) }()
	return g, nil
}

// BaseURL is the OpenAI-compatible base URL Pi is configured with.
func (g *gatewayServer) BaseURL() string { return g.baseURL }

// Close stops the server and removes a Unix socket file.
func (g *gatewayServer) Close() error {
	err := g.srv.Close()
	if g.socketPath != "" {
		_ = os.Remove(g.socketPath)
	}
	return err
}

func (g *gatewayServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/models":
		g.serveModels(w)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/chat/completions":
		g.serveCompletion(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (g *gatewayServer) serveModels(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data": []any{map[string]any{
			"id": g.gw.Model, "object": "model",
			"created": time.Now().Unix(), "owned_by": "boundedcode",
		}},
	})
}

// maxRequestBody is the bound on a chat-completion request body.
const maxRequestBody = 64 << 20

func (g *gatewayServer) serveCompletion(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBody))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(err.Error()))
		return
	}
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorBody("invalid request body: "+err.Error()))
		return
	}
	if stream, _ := req["stream"].(bool); stream {
		g.serveStream(w, r, req)
		return
	}
	g.serveFolded(w, r, req)
}

// serveFolded answers a non-streaming completion with the gateway's folded
// JSON response.
func (g *gatewayServer) serveFolded(w http.ResponseWriter, r *http.Request, req map[string]any) {
	status, resp, err := g.gw.ForwardFor(r.Context(), "", "/chat/completions", req)
	if err != nil && status == 0 {
		status = http.StatusBadGateway
	}
	respMap, _ := resp.(map[string]any)
	if status != http.StatusOK {
		if respMap == nil {
			respMap = errorBody("upstream error")
		}
		writeJSON(w, status, respMap)
		return
	}
	if respMap == nil {
		respMap = map[string]any{}
	}
	writeJSON(w, http.StatusOK, respMap)
}

// streamOutcome is what one streamed gateway call produced.
type streamOutcome struct {
	status int
	resp   map[string]any
}

// serveStream answers a streaming completion: every delta the gateway
// receives from the model is emitted as an SSE chunk as it arrives (Pi
// displays text live; an abort cancels the upstream request), followed by a
// final chunk carrying tool_calls, finish_reason and usage.
//
// The first delta commits the answer to SSE. A call that completes without
// a delta (budget exhausted, transport error, empty answer) is answered as
// plain JSON, which Pi's provider client reports by status and body.
func (g *gatewayServer) serveStream(w http.ResponseWriter, r *http.Request, req map[string]any) {
	ctx := r.Context()
	model, _ := req["model"].(string)
	deltaCh := make(chan inference.Delta, 64)
	doneCh := make(chan streamOutcome, 1)
	go func() {
		status, resp, _ := g.gw.StreamFor(ctx, "", "/chat/completions", req, func(d inference.Delta) {
			select {
			case deltaCh <- d:
			case <-ctx.Done():
			}
		})
		doneCh <- streamOutcome{status, respMapOf(resp)}
	}()
	flusher, _ := w.(http.Flusher)
	flushNow := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	var first inference.Delta
	select {
	case first = <-deltaCh:
	case res := <-doneCh:
		g.writeResult(w, res)
		return
	case <-ctx.Done():
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	writeChunk(w, chunk(model, deltaOf(first), ""))
	flushNow()
	for {
		select {
		case d := <-deltaCh:
			writeChunk(w, chunk(model, deltaOf(d), ""))
			flushNow()
		case res := <-doneCh:
			// Drain the deltas already sent before the final chunk.
			for {
				select {
				case d := <-deltaCh:
					writeChunk(w, chunk(model, deltaOf(d), ""))
				default:
					writeFinal(w, model, res)
					return
				}
			}
		case <-ctx.Done():
			return
		}
	}
}

// writeResult answers a completed call that produced no deltas with a plain
// JSON response.
func (g *gatewayServer) writeResult(w http.ResponseWriter, res streamOutcome) {
	status := res.status
	if status == 0 {
		status = http.StatusBadGateway
	}
	if status != http.StatusOK {
		respMap := res.resp
		if respMap == nil {
			respMap = errorBody("upstream error")
		}
		writeJSON(w, status, respMap)
		return
	}
	if res.resp == nil {
		res.resp = map[string]any{}
	}
	writeJSON(w, http.StatusOK, res.resp)
}

// respMapOf decodes a gateway response into a map.
func respMapOf(resp any) map[string]any {
	m, _ := resp.(map[string]any)
	return m
}

// deltaOf builds one SSE delta chunk's delta from a stream delta: the
// generated text and reasoning, each in its own OpenAI field. Tool calls are
// not streamed (Delta carries no payload); the final chunk carries them.
func deltaOf(d inference.Delta) map[string]any {
	delta := map[string]any{"role": "assistant"}
	if d.Reasoning != "" {
		delta["reasoning_content"] = d.Reasoning
	}
	if d.Text != "" {
		delta["content"] = d.Text
	}
	return delta
}

// chunk builds one chat.completion.chunk.
func chunk(model any, delta map[string]any, finish string) map[string]any {
	ch := map[string]any{
		"id":      fmt.Sprintf("chatcmpl-%d", time.Now().UnixNano()),
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
	}
	if m, ok := model.(string); ok && m != "" {
		ch["model"] = m
	}
	ch["choices"] = []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}
	return ch
}

// writeFinal emits the closing chunk — tool_calls, finish_reason and usage —
// followed by the [DONE] marker.
func writeFinal(w http.ResponseWriter, model any, res streamOutcome) {
	delta := map[string]any{}
	if msg := firstMessage(res.resp); msg != nil {
		if tc := msg["tool_calls"]; tc != nil {
			delta["tool_calls"] = tc
		}
	}
	ch := chunk(model, delta, finishReasonOf(res.resp))
	if res.resp != nil {
		if u := res.resp["usage"]; u != nil {
			ch["usage"] = u
		}
	}
	writeChunk(w, ch)
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

// writeChunk emits one SSE data line.
func writeChunk(w http.ResponseWriter, ch map[string]any) {
	b, err := json.Marshal(ch)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
}

func firstMessage(resp map[string]any) map[string]any {
	choices, _ := resp["choices"].([]any)
	if len(choices) == 0 {
		return nil
	}
	c, _ := choices[0].(map[string]any)
	if c == nil {
		return nil
	}
	msg, _ := c["message"].(map[string]any)
	return msg
}

func finishReasonOf(resp map[string]any) string {
	choices, _ := resp["choices"].([]any)
	if len(choices) == 0 {
		return "stop"
	}
	c, _ := choices[0].(map[string]any)
	if c == nil {
		return "stop"
	}
	if fr, ok := c["finish_reason"].(string); ok && fr != "" {
		return fr
	}
	return "stop"
}

func errorBody(msg string) map[string]any {
	return map[string]any{"error": map[string]any{"message": msg, "type": "api_error"}}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

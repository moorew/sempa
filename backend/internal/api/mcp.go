package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/clevercode/sempa/internal/config"
	"github.com/clevercode/sempa/internal/db"
)

// Built-in MCP (Model Context Protocol) server, so an assistant such as Claude
// can read and manage the user's Sempa data. It speaks the Streamable HTTP
// transport, statelessly: every POST to /mcp carries one JSON-RPC message (or a
// batch) and gets a plain JSON reply; there is no server-to-client stream.
//
// Three gates, all of which must pass:
//  1. an admin has turned it on (Settings → AI assistant), else 404;
//  2. the caller is on the tailnet (a 100.64/10 or fd7a:115c:a1e0::/48 address
//     as resolved by realIP, and not a Funnel request), else 403;
//  3. a per-member MCP token (Authorization: Bearer sempa_mcp_…), else 401.
//
// Tools don't touch the stores directly. Each one makes in-process requests to
// the normal REST routes (see mcpSession.call), so validation, ownership
// scoping, realtime broadcasts, recurrence and sync tombstones all behave
// exactly as they do for the app. requireAuth recognises those requests by a
// context marker (mcpCtxKey) that a network client can't set, and mcpAllowed
// limits them to the planning data: no settings, integrations, users or backups.

// mcpProtocolVersions are the MCP revisions this server can speak, newest first.
var mcpProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// tailnetNets are the address ranges Tailscale assigns to tailnet devices.
var tailnetNets = parseCIDRs([]string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"})

// mcpIdentity is the member a tool call acts as. It travels only as a context
// value on in-process requests.
type mcpIdentity struct {
	UserID string
}

type mcpServer struct {
	cfg     config.Config
	auth    *authHandler
	configs *db.IntegrationConfigStore
	tokens  *db.MCPTokenStore
	// router is the full API router, the target of tool calls. Set once
	// NewRouter has built it.
	router http.Handler
}

// onTailnet reports whether the request comes from a tailnet device. r.RemoteAddr
// has already been resolved by realIP (Tailscale Serve proxies from loopback and
// names the tailnet client in X-Forwarded-For). Funnel traffic is public, so it
// is refused even though it also arrives through Serve. Loopback is accepted only
// outside production, for local development.
func onTailnet(r *http.Request, allowLoopback bool) bool {
	if r.Header.Get("Tailscale-Funnel-Request") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return false
	}
	if ipInNets(ip, tailnetNets) {
		return true
	}
	return allowLoopback && ip.IsLoopback()
}

// mcpAllowed is the set of REST routes a tool call may reach. Everything else
// (settings, integrations, users, backups, devices, sync, AI config) is refused
// even if a tool were written to call it.
func mcpAllowed(method, path string) bool {
	p := strings.TrimPrefix(path, "/api/v1")
	if p == path {
		return false
	}
	seg := strings.Split(strings.Trim(p, "/"), "/")
	n := len(seg)
	switch seg[0] {
	case "tasks":
		switch {
		case n == 1:
			return method == "GET" || method == "POST"
		case n == 2 && seg[1] != "recurring":
			return method == "GET" || method == "PATCH" || method == "DELETE"
		}
	case "search", "tags":
		return n == 1 && method == "GET"
	case "insights":
		return n == 2 && seg[1] == "time" && method == "GET"
	case "project-statuses":
		return n == 1 && method == "GET"
	case "projects":
		switch {
		case n == 1:
			return method == "GET" || method == "POST"
		case n == 2:
			return method == "GET" || method == "PATCH"
		case n == 3:
			return method == "GET" && (seg[2] == "tasks" || seg[2] == "objectives")
		}
	case "objectives":
		switch {
		case n == 1:
			return method == "GET" || method == "POST"
		case n == 2:
			return method == "GET" || method == "PATCH" || method == "DELETE"
		}
	case "plans":
		return (n == 1 && method == "GET") || (n == 2 && (method == "GET" || method == "PUT"))
	case "weeks":
		return (n == 2 && seg[1] == "reviews" && method == "GET") ||
			(n == 3 && seg[2] == "review" && (method == "GET" || method == "PUT"))
	case "lists":
		switch {
		case n == 1:
			return method == "GET" || method == "POST"
		case n == 2:
			return method == "GET" || method == "PATCH"
		case n == 3:
			return seg[2] == "items" && (method == "GET" || method == "POST")
		}
	case "list-items":
		return n == 2 && (method == "PATCH" || method == "DELETE")
	case "ical":
		return n == 2 && seg[1] == "events" && method == "GET"
	}
	return false
}

// serveMCPIdentity is requireAuth's branch for in-process tool calls.
func (h *authHandler) serveMCPIdentity(w http.ResponseWriter, r *http.Request, mi mcpIdentity, next http.Handler) {
	if !mcpAllowed(r.Method, r.URL.Path) {
		respondError(w, http.StatusForbidden, "not available to the assistant")
		return
	}
	owner := db.SystemScope
	entry := sessionEntry{UserID: mi.UserID, Scope: "mcp"}
	if h.authEnabled() {
		u, ok := h.resolveUser(r.Context(), entry)
		if !ok {
			respondError(w, http.StatusUnauthorized, "token no longer valid")
			return
		}
		owner, entry.Email = u.ID, u.Email
	}
	ctx := context.WithValue(r.Context(), userCtxKey, entry)
	ctx = context.WithValue(ctx, ownerCtxKey, owner)
	next.ServeHTTP(w, r.WithContext(ctx))
}

// ── Transport ────────────────────────────────────────────────────────────────

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
	rpcInternalError  = -32603
)

// ServeHTTP is the /mcp endpoint.
func (m *mcpServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cfg := m.configs.GetMCP(r.Context())
	if !cfg.Enabled {
		http.NotFound(w, r)
		return
	}
	if !onTailnet(r, m.cfg.Env != "production") {
		respondError(w, http.StatusForbidden, "the Sempa MCP server is only reachable over your tailnet")
		return
	}
	// Browsers send Origin; MCP clients don't. A cross-site page must not be
	// able to drive the endpoint (DNS rebinding), token or not.
	if o := r.Header.Get("Origin"); o != "" && !sameOrigin(o, r, m.cfg.AppURL) {
		respondError(w, http.StatusForbidden, "origin not allowed")
		return
	}
	if r.Method != http.MethodPost {
		// Stateless server: no GET event stream and no session to DELETE.
		w.Header().Set("Allow", "POST")
		respondError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}

	tok, err := m.tokens.Resolve(r.Context(), bearerToken(r))
	if err != nil {
		w.Header().Set("WWW-Authenticate", `Bearer realm="sempa-mcp"`)
		respondError(w, http.StatusUnauthorized, "a valid Sempa MCP token is required")
		return
	}

	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		respond(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{rpcParseError, "could not read body"}})
		return
	}
	s := &mcpSession{m: m, id: mcpIdentity{UserID: tok.UserID}, cfg: cfg, remote: r.RemoteAddr}

	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		var batch []rpcRequest
		if err := json.Unmarshal(raw, &batch); err != nil || len(batch) == 0 {
			respond(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{rpcParseError, "invalid JSON"}})
			return
		}
		var out []rpcResponse
		for _, req := range batch {
			if resp, ok := s.handle(r.Context(), req); ok {
				out = append(out, resp)
			}
		}
		if len(out) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		respond(w, http.StatusOK, out)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		respond(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{rpcParseError, "invalid JSON"}})
		return
	}
	resp, ok := s.handle(r.Context(), req)
	if !ok {
		// A notification or a response: acknowledged, nothing to return.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	respond(w, http.StatusOK, resp)
}

// sameOrigin accepts an Origin that matches the request's own host or the
// configured app URL.
func sameOrigin(origin string, r *http.Request, appURL string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if a, err := url.Parse(appURL); err == nil && a.Host != "" && strings.EqualFold(u.Host, a.Host) {
		return true
	}
	return false
}

func bearerToken(r *http.Request) string {
	a := r.Header.Get("Authorization")
	if len(a) > 7 && strings.EqualFold(a[:7], "bearer ") {
		return strings.TrimSpace(a[7:])
	}
	return ""
}

// mcpSession is the state for one HTTP request: who is calling and what the
// instance allows.
type mcpSession struct {
	m      *mcpServer
	id     mcpIdentity
	cfg    db.MCPConfig
	remote string
}

// handle answers one JSON-RPC message. ok is false when nothing should be sent
// back (notifications, and responses to requests we never make).
func (s *mcpSession) handle(ctx context.Context, req rpcRequest) (resp rpcResponse, ok bool) {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return rpcResponse{}, false
	}
	resp = rpcResponse{JSONRPC: "2.0", ID: req.ID}
	if req.JSONRPC != "2.0" || req.Method == "" {
		resp.Error = &rpcError{rpcInvalidRequest, "invalid request"}
		return resp, true
	}
	defer func() {
		if p := recover(); p != nil {
			resp.Result = nil
			resp.Error = &rpcError{rpcInternalError, "internal error"}
		}
	}()

	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := mcpProtocolVersions[0]
		for _, v := range mcpProtocolVersions {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools":   map[string]any{"listChanged": false},
				"prompts": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "sempa",
				"title":   "Sempa",
				"version": "1",
			},
			"instructions": s.instructions(),
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": s.toolList()}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			resp.Error = &rpcError{rpcInvalidParams, "tools/call needs a name"}
			return resp, true
		}
		result, rerr := s.callTool(ctx, p.Name, p.Arguments)
		if rerr != nil {
			resp.Error = rerr
			return resp, true
		}
		resp.Result = result
	case "prompts/list":
		resp.Result = map[string]any{"prompts": promptList()}
	case "prompts/get":
		var p struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{rpcInvalidParams, "invalid params"}
			return resp, true
		}
		result, perr := getPrompt(p.Name, p.Arguments)
		if perr != nil {
			resp.Error = &rpcError{rpcInvalidParams, perr.Error()}
			return resp, true
		}
		resp.Result = result
	// Not advertised, but some clients ask anyway; an empty answer keeps their
	// logs quiet.
	case "resources/list":
		resp.Result = map[string]any{"resources": []any{}}
	case "resources/templates/list":
		resp.Result = map[string]any{"resourceTemplates": []any{}}
	default:
		resp.Error = &rpcError{rpcMethodNotFound, "method not found: " + req.Method}
	}
	return resp, true
}

// errMCPReadOnly and errMCPNoDelete explain a refused write to the assistant,
// which relays it to the user.
var (
	errMCPReadOnly = errors.New("Sempa's assistant access is read-only. Changes can be allowed in Settings → AI assistant")
	errMCPNoDelete = errors.New("deleting is turned off for the assistant. It can be allowed in Settings → AI assistant")
)

// apiError is a non-2xx reply from a REST route.
type apiError struct {
	Status int
	Msg    string
}

func (e *apiError) Error() string { return e.Msg }

func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// call makes one in-process REST request as the token's member and returns the
// response body. Writes are refused here, in one place, when the instance has
// them turned off.
func (s *mcpSession) call(ctx context.Context, method, path string, q url.Values, body any) (json.RawMessage, error) {
	if method != http.MethodGet && !s.cfg.AllowWrites {
		return nil, errMCPReadOnly
	}
	if method == http.MethodDelete && !s.cfg.AllowDeletes {
		return nil, errMCPNoDelete
	}
	target := "/api/v1" + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(context.WithValue(ctx, mcpCtxKey, s.id), method, target, rd)
	if err != nil {
		return nil, err
	}
	// A fresh chi context: the outer /mcp route's one must not leak in.
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, nil))
	req.RemoteAddr = s.remote
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.m.router.ServeHTTP(rec, req)
	out := rec.Body.Bytes()
	if rec.Code >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(out, &e)
		if e.Error == "" {
			e.Error = http.StatusText(rec.Code)
		}
		return nil, &apiError{Status: rec.Code, Msg: e.Error}
	}
	return out, nil
}

// get is call for a GET that decodes into v.
func (s *mcpSession) get(ctx context.Context, path string, q url.Values, v any) error {
	raw, err := s.call(ctx, http.MethodGet, path, q, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// send is call for a write that decodes the reply into v (when non-nil).
func (s *mcpSession) send(ctx context.Context, method, path string, body, v any) error {
	raw, err := s.call(ctx, method, path, nil, body)
	if err != nil {
		return err
	}
	if v == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}

// ── Settings routes (/api/v1/mcp) ────────────────────────────────────────────

// settings returns the instance switch plus what a member needs to connect.
func (m *mcpServer) settings(w http.ResponseWriter, r *http.Request) {
	c := m.configs.GetMCP(r.Context())
	respond(w, http.StatusOK, map[string]any{
		"enabled":       c.Enabled,
		"allow_writes":  c.AllowWrites,
		"allow_deletes": c.AllowDeletes,
		"endpoint":      strings.TrimRight(m.cfg.AppURL, "/") + "/mcp",
		"on_tailnet":    onTailnet(r, m.cfg.Env != "production"),
	})
}

// putSettings changes the instance switch (admin only, see router).
func (m *mcpServer) putSettings(w http.ResponseWriter, r *http.Request) {
	var c db.MCPConfig
	if err := decode(r, &c); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := m.configs.PutMCP(r.Context(), c); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to save")
		return
	}
	m.settings(w, r)
}

// mcpTokenOwner is the user id a member's tokens are filed under: their own,
// or "" on a single-user instance with auth off.
func mcpTokenOwner(r *http.Request) string {
	if ownerID(r) == db.SystemScope {
		return ""
	}
	return ownerID(r)
}

func (m *mcpServer) listTokens(w http.ResponseWriter, r *http.Request) {
	toks, err := m.tokens.List(r.Context(), mcpTokenOwner(r))
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to list tokens")
		return
	}
	respond(w, http.StatusOK, toks)
}

func (m *mcpServer) createToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	_ = decode(r, &body)
	if len(body.Name) > 80 {
		body.Name = body.Name[:80]
	}
	t, plain, err := m.tokens.Create(r.Context(), mcpTokenOwner(r), body.Name)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to create token")
		return
	}
	respond(w, http.StatusCreated, map[string]any{
		"id": t.ID, "name": t.Name, "prefix": t.Prefix, "created_at": t.CreatedAt,
		"last_used_at": nil, "token": plain,
	})
}

func (m *mcpServer) deleteToken(w http.ResponseWriter, r *http.Request) {
	err := m.tokens.Delete(r.Context(), chi.URLParam(r, "id"), mcpTokenOwner(r))
	if errors.Is(err, db.ErrNotFound) {
		respondError(w, http.StatusNotFound, "token not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to revoke token")
		return
	}
	respond(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// instructions is the server-level guidance sent at initialize.
func (s *mcpSession) instructions() string {
	access := "read-only: you can look but not change anything"
	switch {
	case s.cfg.AllowWrites && s.cfg.AllowDeletes:
		access = "read and write, including deleting tasks"
	case s.cfg.AllowWrites:
		access = "read and write (deleting is turned off)"
	}
	return fmt.Sprintf(`Sempa is the user's personal daily planner (Sunsama-style). Access granted: %s.

How Sempa is organised:
- Each day has a board of tasks (planned_date = YYYY-MM-DD) and a daily plan: an intention set in the morning, and a reflection + wins written at shutdown.
- Tasks without a date sit in the backlog. A task can carry a time estimate (minutes), tags, a "roughly at" time (HH:MM), sub-tasks, a project, and a weekly objective.
- Each week (keyed by its Monday) has a few weekly objectives and an end-of-week review (wins, challenges, next focus).
- Projects are long-lived containers for tasks, objectives and lists. Lists are standalone checklists.
- Dates are floating local dates with no timezone. The user's home "today" is %s; if they are clearly somewhere else, trust their date.

Working style:
- Start with get_overview for "today"-type questions and get_week for weekly planning.
- Keep days realistic: compare the summed time estimates with the hours actually free around calendar events, and use get_time_insights (the user tends to under- or over-estimate by a known factor).
- When suggesting tasks from email, calendar, documents, chats or this conversation, propose them as a short list first and create them only after the user agrees. Never create duplicates: search first.
- Use action-oriented titles, put context and links in notes, and prefer an estimate over none.
- Before changing or deleting several existing items at once, say what you're about to do.`, access, db.ServerToday())
}

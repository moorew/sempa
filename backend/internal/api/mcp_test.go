package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/clevercode/sempa/internal/blob"
	"github.com/clevercode/sempa/internal/config"
	"github.com/clevercode/sempa/internal/db"
)

func TestOnTailnet(t *testing.T) {
	req := func(addr string, funnel bool) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		r.RemoteAddr = addr
		if funnel {
			r.Header.Set("Tailscale-Funnel-Request", "?1")
		}
		return r
	}
	cases := []struct {
		addr     string
		funnel   bool
		loopback bool
		want     bool
	}{
		{"100.101.102.103:5000", false, false, true},
		{"[fd7a:115c:a1e0::1234]:5000", false, false, true},
		{"100.101.102.103:5000", true, false, false}, // Funnel = public internet
		{"192.168.1.20:5000", false, true, false},    // LAN
		{"203.0.113.9:5000", false, true, false},     // internet
		{"100.128.0.1:5000", false, false, false},    // just outside 100.64/10
		{"127.0.0.1:5000", false, false, false},      // loopback in production
		{"127.0.0.1:5000", false, true, true},        // loopback in development
	}
	for _, c := range cases {
		if got := onTailnet(req(c.addr, c.funnel), c.loopback); got != c.want {
			t.Errorf("onTailnet(%s, funnel=%v, loopback=%v) = %v, want %v", c.addr, c.funnel, c.loopback, got, c.want)
		}
	}
}

func TestMCPAllowed(t *testing.T) {
	allowed := [][2]string{
		{"GET", "/api/v1/tasks"},
		{"POST", "/api/v1/tasks"},
		{"PATCH", "/api/v1/tasks/abc"},
		{"DELETE", "/api/v1/tasks/abc"},
		{"GET", "/api/v1/search"},
		{"GET", "/api/v1/projects/p1/tasks"},
		{"PUT", "/api/v1/plans/2026-12-01"},
		{"GET", "/api/v1/weeks/reviews"},
		{"PUT", "/api/v1/weeks/2026-11-30/review"},
		{"POST", "/api/v1/lists/l1/items"},
		{"PATCH", "/api/v1/list-items/i1"},
		{"GET", "/api/v1/ical/events"},
		{"GET", "/api/v1/insights/time"},
	}
	denied := [][2]string{
		{"GET", "/api/v1/sync/changes"},
		{"GET", "/api/v1/backup/download"},
		{"GET", "/api/v1/integrations/gmail"},
		{"GET", "/api/v1/users"},
		{"GET", "/api/v1/mcp/tokens"},
		{"POST", "/api/v1/mcp/tokens"},
		{"PUT", "/api/v1/mcp/settings"},
		{"GET", "/api/v1/devices"},
		{"POST", "/api/v1/tasks/abc/attachments"},
		{"DELETE", "/api/v1/projects/p1"},
		{"POST", "/api/v1/tags"},
		{"POST", "/api/v1/ai/import"},
		{"GET", "/api/v1/attachments/a1/download"},
		{"GET", "/mcp"},
	}
	for _, c := range allowed {
		if !mcpAllowed(c[0], c[1]) {
			t.Errorf("expected ALLOWED: %s %s", c[0], c[1])
		}
	}
	for _, c := range denied {
		if mcpAllowed(c[0], c[1]) {
			t.Errorf("expected DENIED: %s %s", c[0], c[1])
		}
	}
}

// mcpRPC posts one JSON-RPC request to /mcp and decodes the reply.
func (f *secFixture) mcpRPC(token, method string, params any) (int, map[string]any) {
	f.t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+"/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

// callTool runs a tool and returns its decoded text payload and isError.
func (f *secFixture) callTool(token, name string, a map[string]any) (any, bool) {
	f.t.Helper()
	code, out := f.mcpRPC(token, "tools/call", map[string]any{"name": name, "arguments": a})
	if code != http.StatusOK || out["error"] != nil {
		f.t.Fatalf("tools/call %s: %d %v", name, code, out)
	}
	res := out["result"].(map[string]any)
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	isErr, _ := res["isError"].(bool)
	if isErr {
		return text, true
	}
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		f.t.Fatalf("tool %s returned non-JSON %q", name, text)
	}
	return v, false
}

func (f *secFixture) mintMCPToken(session string) string {
	f.t.Helper()
	code, out := f.do(session, http.MethodPost, "/api/v1/mcp/tokens", map[string]any{"name": "Claude"})
	tok, _ := out["token"].(string)
	if code != http.StatusCreated || !strings.HasPrefix(tok, "sempa_mcp_") {
		f.t.Fatalf("mint token: %d %v", code, out)
	}
	return tok
}

func TestMCPEndToEnd(t *testing.T) {
	f := newSecFixture(t)
	admin := f.login("a@example.test", "admin-pass-1")
	member := f.login("b@example.test", "member-pass-1")

	// Off by default: the endpoint doesn't exist.
	if code, _ := f.mcpRPC("", "initialize", nil); code != http.StatusNotFound {
		t.Fatalf("disabled /mcp = %d, want 404", code)
	}
	// Only an admin may switch it on.
	if code, _ := f.do(member, http.MethodPut, "/api/v1/mcp/settings", map[string]any{"enabled": true}); code != http.StatusForbidden {
		t.Fatalf("member PUT settings = %d, want 403", code)
	}
	if code, out := f.do(admin, http.MethodPut, "/api/v1/mcp/settings", map[string]any{"enabled": true}); code != http.StatusOK || out["enabled"] != true {
		t.Fatalf("admin PUT settings = %d %v", code, out)
	}

	tok := f.mintMCPToken(member)

	// No token, wrong token.
	if code, _ := f.mcpRPC("", "initialize", nil); code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", code)
	}
	if code, _ := f.mcpRPC("sempa_mcp_nope", "initialize", nil); code != http.StatusUnauthorized {
		t.Fatalf("bad token = %d, want 401", code)
	}
	// The MCP token is not a REST credential.
	if code, _ := f.do(tok, http.MethodGet, "/api/v1/tasks", nil); code != http.StatusUnauthorized {
		t.Fatalf("MCP token on REST = %d, want 401", code)
	}

	code, out := f.mcpRPC(tok, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"}})
	if code != http.StatusOK {
		t.Fatalf("initialize = %d %v", code, out)
	}
	if v := out["result"].(map[string]any)["protocolVersion"]; v != "2025-06-18" {
		t.Fatalf("negotiated version %v", v)
	}

	// Read-only by default: write tools are hidden and refused.
	_, out = f.mcpRPC(tok, "tools/list", nil)
	names := map[string]bool{}
	for _, tl := range out["result"].(map[string]any)["tools"].([]any) {
		names[tl.(map[string]any)["name"].(string)] = true
	}
	if !names["get_overview"] || names["create_task"] || names["delete_task"] {
		t.Fatalf("read-only tool list = %v", names)
	}
	if msg, isErr := f.callTool(tok, "create_task", map[string]any{"title": "x"}); !isErr || !strings.Contains(msg.(string), "read-only") {
		t.Fatalf("create_task while read-only = %v %v", msg, isErr)
	}

	// Allow writes (not deletes).
	f.do(admin, http.MethodPut, "/api/v1/mcp/settings", map[string]any{"enabled": true, "allow_writes": true})

	v, isErr := f.callTool(tok, "create_task", map[string]any{
		"title": "Draft the Q1 plan", "planned_date": "2026-12-02", "estimate_minutes": 45, "tags": []any{"planning"},
	})
	if isErr {
		t.Fatalf("create_task: %v", v)
	}
	task := v.(map[string]any)
	id := task["id"].(string)
	if task["planned_date"] != "2026-12-02" || task["status"] != "planned" || task["week_start"] != "2026-11-30" {
		t.Fatalf("created task = %v", task)
	}

	// It's the member's task: visible to them through REST, not to the admin.
	if code, _ := f.do(member, http.MethodGet, "/api/v1/tasks/"+id, nil); code != http.StatusOK {
		t.Fatalf("member GET own task = %d", code)
	}
	if code, _ := f.do(admin, http.MethodGet, "/api/v1/tasks/"+id, nil); code != http.StatusNotFound {
		t.Fatalf("admin GET member's private task = %d, want 404", code)
	}

	// Overview for that day lists it with its estimate.
	v, _ = f.callTool(tok, "get_overview", map[string]any{"date": "2026-12-02"})
	ov := v.(map[string]any)
	if len(ov["open_tasks"].([]any)) != 1 || ov["planned_open_minutes"].(float64) != 45 || ov["weekday"] != "Wednesday" {
		t.Fatalf("overview = %v", ov)
	}

	// Complete, then reopen.
	v, _ = f.callTool(tok, "complete_task", map[string]any{"id": id, "actual_minutes": 60})
	if m := v.(map[string]any); m["status"] != "done" || m["completed_at"] == nil || m["actual_minutes"].(float64) != 60 {
		t.Fatalf("complete = %v", m)
	}
	v, _ = f.callTool(tok, "complete_task", map[string]any{"id": id, "done": false})
	if m := v.(map[string]any); m["status"] != "planned" || m["completed_at"] != nil {
		t.Fatalf("reopen = %v", m)
	}

	// Move back to the backlog: planned_date "" clears the day (stored NULL,
	// so the backlog query finds it).
	v, _ = f.callTool(tok, "update_task", map[string]any{"id": id, "planned_date": ""})
	if m := v.(map[string]any); m["planned_date"] != nil || m["week_start"] != nil || m["status"] != "backlog" {
		t.Fatalf("to backlog = %v", m)
	}
	v, _ = f.callTool(tok, "list_tasks", map[string]any{})
	if len(v.([]any)) != 1 {
		t.Fatalf("backlog = %v", v)
	}

	// Daily plan merges rather than wiping other fields.
	f.callTool(tok, "set_daily_plan", map[string]any{"date": "2026-12-02", "intention": "Ship the plan"})
	v, _ = f.callTool(tok, "set_daily_plan", map[string]any{"date": "2026-12-02", "wins": "Shipped"})
	if m := v.(map[string]any); m["intention"] != "Ship the plan" || m["wins"] != "Shipped" {
		t.Fatalf("plan merge = %v", m)
	}

	// Project + objective + checklist.
	v, isErr = f.callTool(tok, "create_project", map[string]any{"title": "Website", "status": "planning"})
	if isErr {
		t.Fatalf("create_project: %v", v)
	}
	pid := v.(map[string]any)["id"].(string)
	if _, isErr := f.callTool(tok, "create_objective", map[string]any{"title": "Launch beta", "week": "2026-12-02", "project_id": pid}); isErr {
		t.Fatal("create_objective failed")
	}
	v, isErr = f.callTool(tok, "create_list", map[string]any{"name": "Launch checklist", "project_id": pid, "items": []any{"DNS", "SSL"}})
	if isErr || len(v.(map[string]any)["items"].([]any)) != 2 {
		t.Fatalf("create_list = %v", v)
	}
	v, _ = f.callTool(tok, "get_project", map[string]any{"id": pid})
	if m := v.(map[string]any); len(m["objectives"].([]any)) != 1 || len(m["lists"].([]any)) != 1 {
		t.Fatalf("get_project = %v", m)
	}

	// Every read tool answers without error.
	for name, a := range map[string]map[string]any{
		"get_week":          {"week": "2026-12-02"},
		"get_task":          {"id": id},
		"search":            {"query": "plan"},
		"get_calendar":      {"date": "2026-12-01", "days": 3},
		"list_projects":     {},
		"list_lists":        {},
		"list_tags":         {},
		"get_journal":       {"limit": 5},
		"get_time_insights": {},
		"list_tasks":        {"project_id": pid},
	} {
		if v, isErr := f.callTool(tok, name, a); isErr {
			t.Errorf("%s: %v", name, v)
		}
	}
	if v, _ := f.callTool(tok, "list_tags", nil); len(v.([]any)) != 1 {
		t.Errorf("list_tags = %v, want the auto-created tag", v)
	}

	// Deletes stay off until allowed separately.
	if msg, isErr := f.callTool(tok, "delete_task", map[string]any{"id": id}); !isErr || !strings.Contains(msg.(string), "deleting is turned off") {
		t.Fatalf("delete while off = %v", msg)
	}
	f.do(admin, http.MethodPut, "/api/v1/mcp/settings", map[string]any{"enabled": true, "allow_writes": true, "allow_deletes": true})
	if _, isErr := f.callTool(tok, "delete_task", map[string]any{"id": id}); isErr {
		t.Fatal("delete_task failed")
	}

	// Prompts.
	_, out = f.mcpRPC(tok, "prompts/get", map[string]any{"name": "weekly_planning", "arguments": map[string]any{}})
	if out["result"] == nil {
		t.Fatalf("prompts/get = %v", out)
	}

	// A foreign web page can't drive it.
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	req, _ := http.NewRequest(http.MethodPost, f.srv.URL+"/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Origin", "https://evil.example")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin = %d, want 403", resp.StatusCode)
	}

	// Members can't see or revoke each other's tokens; revoking kills access.
	_, list := f.raw(admin, http.MethodGet, "/api/v1/mcp/tokens", nil)
	if string(bytes.TrimSpace(list)) != "[]" {
		t.Fatalf("admin sees member tokens: %s", list)
	}
	var toks []map[string]any
	_, list = f.raw(member, http.MethodGet, "/api/v1/mcp/tokens", nil)
	_ = json.Unmarshal(list, &toks)
	if len(toks) != 1 || strings.Contains(string(list), tok) {
		t.Fatalf("member token list = %s", list)
	}
	if code, _ := f.do(admin, http.MethodDelete, "/api/v1/mcp/tokens/"+toks[0]["id"].(string), nil); code != http.StatusNotFound {
		t.Fatalf("admin revoke member token = %d, want 404", code)
	}
	f.do(member, http.MethodDelete, "/api/v1/mcp/tokens/"+toks[0]["id"].(string), nil)
	if code, _ := f.mcpRPC(tok, "ping", nil); code != http.StatusUnauthorized {
		t.Fatalf("revoked token = %d, want 401", code)
	}

	// Removing a member kills their tokens.
	tok2 := f.mintMCPToken(member)
	if code, _ := f.do(admin, http.MethodDelete, "/api/v1/users/"+f.memberID, nil); code != http.StatusOK {
		t.Fatalf("delete member = %d", code)
	}
	if code, _ := f.mcpRPC(tok2, "ping", nil); code != http.StatusUnauthorized {
		t.Fatalf("deleted member's token = %d, want 401", code)
	}
}

// In production only tailnet peers get through: Tailscale Serve proxies from
// loopback and names the client in X-Forwarded-For.
func TestMCPTailnetOnlyInProduction(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(conn); err != nil {
		t.Fatal(err)
	}
	blobs, _ := blob.New(t.TempDir())
	_ = db.NewIntegrationConfigStore(conn).PutMCP(t.Context(), db.MCPConfig{Enabled: true})
	_, tok, _ := db.NewMCPTokenStore(conn).Create(t.Context(), "", "t")
	srv := httptest.NewServer(NewRouter(conn, config.Config{Env: "production"}, blobs, ""))
	t.Cleanup(srv.Close)

	post := func(xff, funnel string) int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		req.Header.Set("Authorization", "Bearer "+tok)
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		if funnel != "" {
			req.Header.Set("Tailscale-Funnel-Request", funnel)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := post("100.90.1.2", ""); c != http.StatusOK {
		t.Errorf("tailnet via Serve = %d, want 200", c)
	}
	if c := post("", ""); c != http.StatusForbidden {
		t.Errorf("bare loopback = %d, want 403", c)
	}
	if c := post("192.168.1.50", ""); c != http.StatusForbidden {
		t.Errorf("LAN = %d, want 403", c)
	}
	if c := post("100.90.1.2", "?1"); c != http.StatusForbidden {
		t.Errorf("Funnel = %d, want 403", c)
	}
}

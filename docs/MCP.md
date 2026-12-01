# AI assistant (MCP server)

Sempa has a built-in [Model Context Protocol](https://modelcontextprotocol.io)
server, so Claude (or any MCP client) can plan with you inside Sempa. It can
read your day, week, projects, lists and journal, and with your permission
create and change tasks, plans, objectives, projects and lists. When the
assistant also has other connectors (email, calendar, docs, chat), it can turn
what it finds there into Sempa tasks.

## In short

- **Off until an admin turns it on.** Settings → Integrations → AI → **AI
  assistant**. Two more switches: **Allow changes** (otherwise read-only) and
  **Allow deleting tasks** (otherwise it can only cancel).
- **Tailnet only.** `POST /mcp` answers only clients with a tailnet address
  (`100.64.0.0/10` or `fd7a:115c:a1e0::/48`). Everything else gets a 403:
  LAN, the public internet, and Tailscale **Funnel** traffic too. Loopback is
  allowed only outside production, for development.
- **One token per assistant.** Each member creates their own tokens on that
  page. A token acts as that member, on their data only, and works only on
  `/mcp` (not as a REST API credential). Sempa stores a SHA-256 of it, shows
  the plaintext once, and never puts tokens in backups.

## Connecting

The server URL is your `APP_URL` plus `/mcp`, for example
`https://sempa.your-tailnet.ts.net/mcp`. Send the token as
`Authorization: Bearer sempa_mcp_…`.

**Claude Code**

```sh
claude mcp add --transport http sempa https://sempa.your-tailnet.ts.net/mcp \
  --header "Authorization: Bearer sempa_mcp_…"
```

**Claude Desktop** (`claude_desktop_config.json`, needs Node.js):

```json
{
  "mcpServers": {
    "sempa": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://sempa.your-tailnet.ts.net/mcp",
               "--header", "Authorization:${SEMPA_AUTH}"],
      "env": { "SEMPA_AUTH": "Bearer sempa_mcp_…" }
    }
  }
}
```

**Claude on the web and mobile can't use it.** Custom connectors there are
called from Anthropic's cloud, which isn't on your tailnet. That's the point
of tailnet-only. Use a client that runs on one of your tailnet devices.

## What the assistant gets

**Tools.** Reads: `get_overview` (a day: plan, calendar, tasks, objectives),
`get_week`, `list_tasks`, `get_task`, `search`, `get_calendar`,
`list_projects`, `get_project`, `list_lists`, `get_list`, `list_tags`,
`get_journal`, `get_time_insights`. Writes (with **Allow changes**):
`create_task`, `update_task`, `complete_task`, `set_daily_plan`,
`create_objective`, `update_objective`, `set_week_review`, `create_project`,
`update_project`, `create_list`, `add_list_items`, `update_list_item`.
`delete_task` needs **Allow deleting tasks**. A tool that isn't allowed is
left out of the list.

**Prompts** (slash commands in Claude): `daily_overview`, `weekly_planning`,
`project_scoping`, `suggest_tasks`, `daily_shutdown`. Each one tells the
assistant how to run that ritual with the tools above (and its other
connectors), and to propose changes before making them.

## How it works

- **Transport:** MCP Streamable HTTP, stateless. Each `POST /mcp` carries a
  JSON-RPC message (or batch) and gets a JSON reply. `GET` returns 405 (no
  server-to-client stream). A browser `Origin` that isn't Sempa's own is
  refused.
- **Client IP:** the address comes from the trusted-proxy-aware `realIP`
  middleware. Tailscale Serve proxies from loopback and puts the tailnet
  client in `X-Forwarded-For`, so that's the address that gets checked. A
  proxy on another host has to be listed in `SEMPA_TRUSTED_PROXIES`, as for
  the login throttle.
- **Tools reuse the REST API.** A tool call makes in-process requests to the
  normal `/api/v1` routes, so validation, ownership, realtime updates, sync
  tombstones and recurrence all behave as they do in the app. `requireAuth`
  recognises those requests by a context value a network client can't set,
  and `mcpAllowed` limits them to planning data: no settings, integrations,
  users, backups, devices or attachments.
- **Code:** `backend/internal/api/mcp.go` (transport, gates, settings),
  `mcp_tools.go`, `mcp_prompts.go`; tokens in `db/mcp.go` (`mcp_tokens`, a
  server-only table); UI at `frontend/src/routes/settings/assistant`.

To add a tool, write it in `mcp_tools.go` against the REST routes, and add any
new route it needs to `mcpAllowed` (and its test).

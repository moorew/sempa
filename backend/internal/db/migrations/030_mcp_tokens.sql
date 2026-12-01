-- Access tokens for the built-in MCP server (Settings → AI assistant).
--
-- Each member mints their own tokens; a token acts as that member and only on
-- the /mcp endpoint, which is itself tailnet-only and off unless an admin turns
-- it on. Only a SHA-256 of the token is stored: the plaintext is shown once at
-- creation. prefix is the first few characters, so a token can be recognised in
-- the list without storing anything that would let it be used.
--
-- Server-only table: not synced to local-first clients, never included in or
-- restored from a backup bundle.
CREATE TABLE IF NOT EXISTS mcp_tokens (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL DEFAULT '',
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    prefix       TEXT NOT NULL,
    created_at   TEXT NOT NULL DEFAULT (datetime('now')),
    last_used_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_mcp_tokens_user ON mcp_tokens(user_id);

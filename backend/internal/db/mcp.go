package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// MCPType is the integration_configs key for the MCP server settings.
const MCPType = "mcp"

// MCPConfig is the instance-wide switch for the built-in MCP server. It is off
// until an admin turns it on; writes and deletes are separate opt-ins so an
// assistant can be given read-only access.
type MCPConfig struct {
	Enabled      bool `json:"enabled"`
	AllowWrites  bool `json:"allow_writes"`
	AllowDeletes bool `json:"allow_deletes"`
}

// GetMCP returns the saved MCP settings, or the all-off default.
func (s *IntegrationConfigStore) GetMCP(ctx context.Context) MCPConfig {
	var c MCPConfig
	row, err := s.Get(ctx, MCPType)
	if err != nil {
		return c
	}
	_ = json.Unmarshal([]byte(row.Config), &c)
	return c
}

// PutMCP saves the MCP settings.
func (s *IntegrationConfigStore) PutMCP(ctx context.Context, c MCPConfig) error {
	if !c.AllowWrites {
		c.AllowDeletes = false // deleting is a kind of writing
	}
	b, _ := json.Marshal(c)
	_, err := s.Upsert(ctx, uuid.New().String(), MCPType, string(b))
	return err
}

// MCPToken is a token as listed in Settings. The secret itself is never stored.
type MCPToken struct {
	ID         string  `json:"id"`
	UserID     string  `json:"-"`
	Name       string  `json:"name"`
	Prefix     string  `json:"prefix"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

// mcpTokenPrefix marks Sempa MCP tokens so they are recognisable in a config
// file or a secret scanner.
const mcpTokenPrefix = "sempa_mcp_"

type MCPTokenStore struct{ db *sql.DB }

func NewMCPTokenStore(db *sql.DB) *MCPTokenStore { return &MCPTokenStore{db: db} }

func hashMCPToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

// Create mints a token for userID and returns the row and the plaintext, which
// is shown to the user once and never again.
func (s *MCPTokenStore) Create(ctx context.Context, userID, name string) (MCPToken, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return MCPToken{}, "", err
	}
	plain := mcpTokenPrefix + base64.RawURLEncoding.EncodeToString(buf)
	t := MCPToken{
		ID:     uuid.New().String(),
		UserID: userID,
		Name:   strings.TrimSpace(name),
		Prefix: plain[:len(mcpTokenPrefix)+4],
	}
	if t.Name == "" {
		t.Name = "Assistant"
	}
	err := s.db.QueryRowContext(ctx,
		`INSERT INTO mcp_tokens (id, user_id, name, token_hash, prefix) VALUES (?,?,?,?,?) RETURNING created_at`,
		t.ID, t.UserID, t.Name, hashMCPToken(plain), t.Prefix,
	).Scan(&t.CreatedAt)
	if err != nil {
		return MCPToken{}, "", err
	}
	return t, plain, nil
}

// List returns userID's tokens, newest first.
func (s *MCPTokenStore) List(ctx context.Context, userID string) ([]MCPToken, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, user_id, name, prefix, created_at, last_used_at FROM mcp_tokens WHERE user_id = ? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MCPToken{}
	for rows.Next() {
		var t MCPToken
		var used sql.NullString
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &t.CreatedAt, &used); err != nil {
			return nil, err
		}
		t.LastUsedAt = nullStr(used)
		out = append(out, t)
	}
	return out, rows.Err()
}

// Delete revokes one of userID's tokens.
func (s *MCPTokenStore) Delete(ctx context.Context, id, userID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM mcp_tokens WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteForUser revokes every token a user holds (account removal).
func (s *MCPTokenStore) DeleteForUser(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM mcp_tokens WHERE user_id = ?`, userID)
	return err
}

// Resolve looks a presented token up and stamps its last use. It returns
// ErrNotFound for anything that isn't a live token.
func (s *MCPTokenStore) Resolve(ctx context.Context, plain string) (MCPToken, error) {
	if !strings.HasPrefix(plain, mcpTokenPrefix) {
		return MCPToken{}, ErrNotFound
	}
	var t MCPToken
	var used sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, name, prefix, created_at, last_used_at FROM mcp_tokens WHERE token_hash = ?`,
		hashMCPToken(plain)).Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &t.CreatedAt, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return MCPToken{}, ErrNotFound
	}
	if err != nil {
		return MCPToken{}, err
	}
	t.LastUsedAt = nullStr(used)
	// Throttled to one write a minute per token: an assistant can make dozens
	// of calls in a burst.
	_, _ = s.db.ExecContext(ctx,
		`UPDATE mcp_tokens SET last_used_at = datetime('now')
		 WHERE id = ? AND (last_used_at IS NULL OR last_used_at < datetime('now', '-1 minute'))`, t.ID)
	return t, nil
}

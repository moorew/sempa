package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/clevercode/sempa/internal/db"
)

const minPasswordLen = 8

// currentUser resolves the logged-in user row from the request's session
// (by id, falling back to email for pre-migration sessions).
func (h *authHandler) currentUser(r *http.Request) (db.User, bool) {
	e, ok := currentSession(r)
	if !ok {
		return db.User{}, false
	}
	return h.resolveUser(r.Context(), e)
}

func (h *authHandler) isAdmin(r *http.Request) bool {
	u, ok := h.currentUser(r)
	return ok && u.IsAdmin
}

// requireAdmin gates a route group to admin users. It must run inside the
// requireAuth group (it relies on the session context requireAuth attaches).
// When no auth is configured the instance is single-user, so there is nothing to
// gate and the request passes through. (AURA-SEC-001)
func (h *authHandler) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.authEnabled() {
			next.ServeHTTP(w, r)
			return
		}
		if !h.isAdmin(r) {
			respondError(w, http.StatusForbidden, "admin only")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sessionUserID is the user id of the request's session, or "" when auth is
// disabled (single-user) or the session predates user ids.
func sessionUserID(r *http.Request) string {
	if e, ok := currentSession(r); ok {
		return e.UserID
	}
	return ""
}

// stillAdmin reports whether the user who started an OAuth flow may finish it.
// An empty id means the flow began with auth disabled (single-user), where
// there is no one to gate.
func stillAdmin(ctx context.Context, users *db.UserStore, userID string) bool {
	if userID == "" {
		return true
	}
	u, err := users.GetByID(ctx, userID)
	return err == nil && u.IsAdmin
}

// requireAdminExcept is requireAdmin with a small allowlist of exact
// "METHOD /path" routes that any authenticated user may still call.
func (h *authHandler) requireAdminExcept(open ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(open))
	for _, o := range open {
		allowed[o] = true
	}
	return func(next http.Handler) http.Handler {
		gated := h.requireAdmin(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allowed[r.Method+" "+strings.TrimSuffix(r.URL.Path, "/")] {
				next.ServeHTTP(w, r)
				return
			}
			gated.ServeHTTP(w, r)
		})
	}
}

// listUsers — admin only.
func (h *authHandler) listUsers(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		respondError(w, http.StatusForbidden, "admin only")
		return
	}
	users, err := h.users.List(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	respond(w, http.StatusOK, users)
}

// createUser — admin only. Creates a password account.
func (h *authHandler) createUser(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		respondError(w, http.StatusForbidden, "admin only")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		IsAdmin  bool   `json:"is_admin"`
	}
	if err := decode(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		respondError(w, http.StatusUnprocessableEntity, "email is required")
		return
	}
	// Passwordless = a Google-only invite: the account exists immediately and the
	// person signs in with Google (the invited DB row passes the auth gate). A
	// password is only required (and only stored) for credential accounts.
	var hashPtr *string
	if req.Password != "" {
		if len(req.Password) < minPasswordLen {
			respondError(w, http.StatusUnprocessableEntity, "password must be at least 8 characters")
			return
		}
		hash, err := db.HashPassword(req.Password)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}
		hashPtr = &hash
	}
	user, err := h.users.Create(r.Context(), db.CreateUserParams{
		Email: req.Email, Name: req.Name, PasswordHash: hashPtr, IsAdmin: req.IsAdmin,
	})
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			respondError(w, http.StatusConflict, "a user with that email already exists")
			return
		}
		respondError(w, http.StatusInternalServerError, "failed to create user")
		return
	}
	respond(w, http.StatusCreated, user)
}

// deleteUser — admin only; can't delete yourself.
func (h *authHandler) deleteUser(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentUser(r)
	if !ok || !me.IsAdmin {
		respondError(w, http.StatusForbidden, "admin only")
		return
	}
	id := chi.URLParam(r, "id")
	if id == me.ID {
		respondError(w, http.StatusBadRequest, "you can't delete your own account")
		return
	}
	target, err := h.users.GetByID(r.Context(), id)
	if errors.Is(err, db.ErrUserNotFound) {
		respondError(w, http.StatusNotFound, "user not found")
		return
	}
	if err := h.users.Delete(r.Context(), id); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	// A removed member's devices and assistant tokens must stop working
	// immediately.
	h.sessions.deleteForUser(target.ID, target.Email, "")
	_ = h.mcpTokens.DeleteForUser(r.Context(), target.ID)
	respond(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// adminSetPassword — admin resets another user's password.
func (h *authHandler) adminSetPassword(w http.ResponseWriter, r *http.Request) {
	if !h.isAdmin(r) {
		respondError(w, http.StatusForbidden, "admin only")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decode(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.Password) < minPasswordLen {
		respondError(w, http.StatusUnprocessableEntity, "password must be at least 8 characters")
		return
	}
	id := chi.URLParam(r, "id")
	target, err := h.users.GetByID(r.Context(), id)
	if errors.Is(err, db.ErrUserNotFound) {
		respondError(w, http.StatusNotFound, "user not found")
		return
	}
	hash, err := db.HashPassword(req.Password)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	if err := h.users.SetPassword(r.Context(), id, hash); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to set password")
		return
	}
	// An admin reset is the response to a compromised account: sign the user
	// out everywhere.
	h.sessions.deleteForUser(target.ID, target.Email, "")
	respond(w, http.StatusOK, map[string]string{"status": "ok"})
}

// changeOwnPassword — any logged-in user changes their own password.
func (h *authHandler) changeOwnPassword(w http.ResponseWriter, r *http.Request) {
	me, ok := h.currentUser(r)
	if !ok {
		respondError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decode(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(req.NewPassword) < minPasswordLen {
		respondError(w, http.StatusUnprocessableEntity, "new password must be at least 8 characters")
		return
	}
	// If they already have a password, the current one must match.
	if me.HasPassword && !db.CheckPassword(*me.PasswordHash, req.CurrentPassword) {
		respondError(w, http.StatusForbidden, "current password is incorrect")
		return
	}
	hash, err := db.HashPassword(req.NewPassword)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}
	if err := h.users.SetPassword(r.Context(), me.ID, hash); err != nil {
		respondError(w, http.StatusInternalServerError, "failed to set password")
		return
	}
	// Keep the session that made the change; revoke every other one.
	h.sessions.deleteForUser(me.ID, me.Email, presentedToken(r))
	respond(w, http.StatusOK, map[string]string{"status": "ok"})
}

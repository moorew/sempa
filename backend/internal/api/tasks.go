package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/clevercode/sempa/internal/db"
	"github.com/clevercode/sempa/internal/integrations/caldav"
	"github.com/clevercode/sempa/internal/integrations/gmail"
	"github.com/clevercode/sempa/internal/integrations/jira"
)

type taskHandler struct {
	store   *db.TaskStore
	tags    *db.TagStore
	configs *db.IntegrationConfigStore // for calendar write-back
	appURL  string                     // base URL for task links
	hub     *EventHub
	attach  *attachmentHandler // for cascading attachment cleanup on delete
	sync    *db.SyncStore      // records tombstones so deletes propagate offline
	lists   *db.ListStore      // for archive-on-complete of linked lists
}

type createTaskRequest struct {
	ID                  string   `json:"id"`
	Title               string   `json:"title"`
	Description         *string  `json:"description"`
	PlannedDate         *string  `json:"planned_date"`
	WeekStart           *string  `json:"week_start"`
	Status              string   `json:"status"`
	Position            float64  `json:"position"`
	TimeEstimateMinutes *int64   `json:"time_estimate_minutes"`
	ParentTaskID        *string  `json:"parent_task_id"`
	WeeklyObjectiveID   *string  `json:"weekly_objective_id"`
	Source              *string  `json:"source"`
	SourceID            *string  `json:"source_id"`
	SourceURL           *string  `json:"source_url"`
	SourceMetadata      *string  `json:"source_metadata"`
	Tags                []string `json:"tags"`
	RecurrenceRule      *string  `json:"recurrence_rule"`
	RoughlyAt           *string  `json:"roughly_at"`
	Shared              bool     `json:"shared"`
	ProjectID           *string  `json:"project_id"`
}

type updateTaskRequest struct {
	Title               *string  `json:"title"`
	Description         *string  `json:"description"`
	Status              *string  `json:"status"`
	Position            *float64 `json:"position"`
	PlannedDate         *string  `json:"planned_date"`
	WeekStart           *string  `json:"week_start"`
	TimeEstimateMinutes *int64   `json:"time_estimate_minutes"`
	TimeActualMinutes   *int64   `json:"time_actual_minutes"`
	WeeklyObjectiveID   *string  `json:"weekly_objective_id"`
	CompletedAt         *string  `json:"completed_at"`
	Tags                []string `json:"tags"`
	ParentTaskID        *string  `json:"parent_task_id"`
	ScheduledStart      *string  `json:"scheduled_start"`
	ScheduledEnd        *string  `json:"scheduled_end"`
	RoughlyAt           *string  `json:"roughly_at"`
	RemindAt            *string  `json:"remind_at"`
	RecurrenceRule      *string  `json:"recurrence_rule"` // editing a recurring template's schedule
	Shared              *bool    `json:"shared"`          // Private/Shared toggle
	ProjectID           *string  `json:"project_id"`      // "" unlinks; an id links; omitted = unchanged
}

// reservedTaskSources are the task sources owned by server-side importers.
var reservedTaskSources = map[string]bool{
	"jira": true, "gmail": true, "fastmail": true, "email_forward": true,
	"google_calendar": true, "calendar": true, "fastmail_inbox": true,
}

// isWebLink reports whether s is an absolute http(s) URL.
func isWebLink(s string) bool {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func webLinkOrNil(s *string) *string {
	if s == nil || *s == "" || isWebLink(*s) {
		return s
	}
	return nil
}

// sanitizeSourceMetadata drops any non-http(s) entry from the "links" array the
// task panel renders as clickable chips. Other fields pass through untouched;
// unparseable metadata is dropped.
func sanitizeSourceMetadata(s *string) *string {
	if s == nil || *s == "" {
		return s
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(*s), &m); err != nil {
		return nil
	}
	raw, ok := m["links"].([]any)
	if !ok {
		return s
	}
	links := make([]any, 0, len(raw))
	for _, l := range raw {
		if str, ok := l.(string); ok && isWebLink(str) {
			links = append(links, str)
		}
	}
	m["links"] = links
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	out := string(b)
	return &out
}

// clientToday accepts a client's device date for recurrence rollover only when
// it is a real date within two days of the server's (the most two timezones
// can differ). Anything else — far future, malformed — falls back to "" so the
// server's own date is used; a client could otherwise roll its instances over
// to year 9999.
func clientToday(s string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return ""
	}
	server, err := time.Parse("2006-01-02", db.ServerToday())
	if err != nil {
		return ""
	}
	if d := t.Sub(server); d > 48*time.Hour || d < -48*time.Hour {
		return ""
	}
	return s
}

func (h *taskHandler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	date := q.Get("date")
	weekStart := q.Get("week_start")

	// Generate recurring instances before returning results. `today` is the
	// client's local date — passing it keeps rollover correct across timezones.
	today := clientToday(q.Get("today"))
	if weekStart != "" {
		_ = h.store.GenerateForWeek(r.Context(), weekStart, today, ownerID(r))
	} else if date != "" {
		// Anchor rollover to the client's real today (q.Get("today")), not the
		// date being viewed, so paging to another day never deletes today's
		// instances and a travelling client rolls over on its own local midnight.
		_ = h.store.GenerateForDay(r.Context(), date, today, ownerID(r))
	}

	parentID := q.Get("parent_id")
	source := q.Get("source")
	recurrenceOrigin := q.Get("recurrence_origin")
	withReminders := q.Get("with_reminders")

	owner := ownerID(r)
	var (
		tasks []db.Task
		err   error
	)
	switch {
	case withReminders != "":
		tasks, err = h.store.ListWithReminders(r.Context(), owner)
	case parentID != "":
		tasks, err = h.store.ListByParent(r.Context(), parentID, owner)
	case recurrenceOrigin != "":
		tasks, err = h.store.ListByRecurrenceOrigin(r.Context(), recurrenceOrigin, owner)
	case source != "":
		tasks, err = h.store.ListBySource(r.Context(), source, owner)
	case date != "":
		tasks, err = h.store.ListByDate(r.Context(), date, owner)
	case weekStart != "":
		tasks, err = h.store.ListByWeek(r.Context(), weekStart, owner)
	default:
		tasks, err = h.store.ListBacklog(r.Context(), owner)
	}

	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to list tasks")
		return
	}
	respond(w, http.StatusOK, tasks)
}

func (h *taskHandler) get(w http.ResponseWriter, r *http.Request) {
	task, err := h.store.Get(r.Context(), chi.URLParam(r, "id"), ownerID(r))
	if errors.Is(err, db.ErrNotFound) {
		respondError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to get task")
		return
	}
	respond(w, http.StatusOK, task)
}

func (h *taskHandler) create(w http.ResponseWriter, r *http.Request) {
	var req createTaskRequest
	if err := decode(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Title == "" {
		respondError(w, http.StatusUnprocessableEntity, "title is required")
		return
	}

	status := req.Status
	if status == "" {
		if req.PlannedDate != nil {
			status = "planned"
		} else {
			status = "backlog"
		}
	}

	if req.Tags == nil {
		req.Tags = []string{}
	}

	// Auto-create tag definitions for any new tags
	if h.tags != nil && len(req.Tags) > 0 {
		_ = h.tags.BulkEnsure(r.Context(), req.Tags, defaultPalette)
	}

	owner := ownerID(r)

	// Integration sources (gmail, jira, fastmail, email, calendar) are set only by
	// the server's importers, which de-duplicate on (source, source_id). A
	// client-set key could claim an import before it ran and capture or hide
	// another user's item, so drop it. Links must be plain web links: they are
	// rendered as clickable hrefs for every member who can see the task.
	if req.Source != nil && reservedTaskSources[*req.Source] {
		req.Source, req.SourceID = nil, nil
	}
	req.SourceURL = webLinkOrNil(req.SourceURL)
	req.SourceMetadata = sanitizeSourceMetadata(req.SourceMetadata)

	// Idempotent replay: an offline client whose create already landed (or was
	// restored server-side) must not hit a PK conflict, which 500s and wedges its
	// outbox forever. Hand back the existing row so the outbox drains.
	if req.ID != "" {
		if existing, gerr := h.store.Get(r.Context(), req.ID, owner); gerr == nil {
			respond(w, http.StatusOK, existing)
			return
		}
	}

	// A sub-task is exactly as visible as its parent: inherit the parent's shared
	// state (and ignore any client-supplied value to keep them in lockstep).
	// Likewise it lives in its parent's project.
	shared := req.Shared
	projectID := emptyToNil(req.ProjectID)
	if req.ParentTaskID != nil && *req.ParentTaskID != "" {
		if parent, perr := h.store.Get(r.Context(), *req.ParentTaskID, owner); perr == nil {
			shared = parent.Shared
			projectID = parent.ProjectID
		}
	}

	task, err := h.store.Create(r.Context(), db.CreateTaskParams{
		ID:                  clientOrNewID(req.ID),
		Title:               req.Title,
		Description:         req.Description,
		PlannedDate:         req.PlannedDate,
		WeekStart:           req.WeekStart,
		Status:              status,
		Position:            req.Position,
		TimeEstimateMinutes: req.TimeEstimateMinutes,
		ParentTaskID:        req.ParentTaskID,
		WeeklyObjectiveID:   req.WeeklyObjectiveID,
		Source:              req.Source,
		SourceID:            req.SourceID,
		SourceURL:           req.SourceURL,
		SourceMetadata:      req.SourceMetadata,
		Tags:                req.Tags,
		RecurrenceRule:      req.RecurrenceRule,
		RoughlyAt:           req.RoughlyAt,
		OwnerID:             owner,
		Shared:              shared,
		ProjectID:           projectID,
	})
	if err != nil {
		slog.Error("create task failed", "id", req.ID, "err", err)
		respondError(w, http.StatusInternalServerError, "failed to create task")
		return
	}

	// Clear any stale tombstone in case this id was previously deleted, so the
	// deletion doesn't later wipe the freshly re-created row on another client.
	if h.sync != nil {
		_ = h.sync.ClearTombstone(r.Context(), "task", task.ID)
	}

	// Adding a sub-task to a recurring instance counts as a modification, so the
	// instance is no longer "pristine" and must survive rollover (carry forward).
	if req.ParentTaskID != nil && *req.ParentTaskID != "" {
		h.markRecurringInstanceModified(r.Context(), *req.ParentTaskID, owner)
	}

	// If this is a recurring template, immediately generate today's instance.
	// Prefer the client's device date (?today=) so the first instance lands on
	// the user's actual today; fall back to the server's home zone, never UTC.
	if req.RecurrenceRule != nil && *req.RecurrenceRule != "" {
		today := clientToday(r.URL.Query().Get("today"))
		if today == "" {
			today = db.ServerToday()
		}
		_ = h.store.GenerateForDate(r.Context(), today, owner)
	}

	meta := map[string]string{"entity": "task"}
	if task.PlannedDate != nil {
		meta["date"] = *task.PlannedDate
	}
	if task.WeekStart != nil {
		meta["week_start"] = *task.WeekStart
	}
	// Mirror to CalDAV if the task was created already scheduled.
	if task.ScheduledStart != nil && *task.ScheduledStart != "" && h.configs != nil {
		go h.writeCalDAVBlock(task)
	}

	h.hub.Broadcast("task:change", meta)
	respond(w, http.StatusCreated, task)
}

func (h *taskHandler) update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	owner := ownerID(r)

	task, err := h.store.Get(r.Context(), id, owner)
	if errors.Is(err, db.ErrNotFound) {
		respondError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to get task")
		return
	}
	wasShared := task.Shared

	var req updateTaskRequest
	if err := decode(r, &req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Shared != nil {
		task.Shared = *req.Shared
	}
	projectChanged := false
	if req.ProjectID != nil {
		next := emptyToNil(req.ProjectID)
		projectChanged = !sameStr(task.ProjectID, next)
		task.ProjectID = next
	}

	// Track whether meaningful content changed on a recurring instance
	contentChanged := false

	if req.Title != nil {
		if task.RecurrenceOriginID != nil && *req.Title != task.Title {
			contentChanged = true
		}
		task.Title = *req.Title
	}
	if req.Description != nil {
		if task.RecurrenceOriginID != nil {
			contentChanged = true
		}
		task.Description = req.Description
	}
	if req.Tags != nil {
		task.Tags = req.Tags
		if h.tags != nil && len(req.Tags) > 0 {
			_ = h.tags.BulkEnsure(r.Context(), req.Tags, defaultPalette)
		}
	}
	if req.Status != nil {
		task.Status = *req.Status
	}
	if req.Position != nil {
		task.Position = *req.Position
	}
	if req.PlannedDate != nil {
		task.PlannedDate = req.PlannedDate
	}
	if req.WeekStart != nil {
		task.WeekStart = req.WeekStart
	}
	if req.TimeEstimateMinutes != nil {
		task.TimeEstimateMinutes = req.TimeEstimateMinutes
	}
	if req.TimeActualMinutes != nil {
		task.TimeActualMinutes = req.TimeActualMinutes
	}
	if req.WeeklyObjectiveID != nil {
		task.WeeklyObjectiveID = req.WeeklyObjectiveID
	}
	if req.CompletedAt != nil {
		task.CompletedAt = req.CompletedAt
	}
	if req.ParentTaskID != nil {
		task.ParentTaskID = req.ParentTaskID
	}
	if req.ScheduledStart != nil {
		task.ScheduledStart = req.ScheduledStart
	}
	if req.ScheduledEnd != nil {
		task.ScheduledEnd = req.ScheduledEnd
	}
	if req.RoughlyAt != nil {
		if task.RecurrenceOriginID != nil {
			contentChanged = true
		}
		task.RoughlyAt = req.RoughlyAt
	}
	// Hard reminder timestamp. Empty string clears it. Whenever it changes we
	// re-arm the reminder so a freshly-set time fires even if a prior reminder
	// on this task had already been dispatched.
	if req.RemindAt != nil {
		if *req.RemindAt == "" {
			task.RemindAt = nil
		} else {
			task.RemindAt = req.RemindAt
		}
	}

	// An empty string clears these, as it already does for remind_at and
	// project_id: JSON null reads as "unchanged", so "" is the only way to say
	// "unset" (move to the backlog, reopen, drop a timebox). Stored as "", a
	// planned_date matched no day and wasn't the backlog either.
	for _, f := range []**string{&task.PlannedDate, &task.WeekStart, &task.CompletedAt,
		&task.ScheduledStart, &task.ScheduledEnd, &task.RoughlyAt} {
		if *f != nil && **f == "" {
			*f = nil
		}
	}

	// Auto-stamp completed_at when moving to done for the first time
	if req.Status != nil && *req.Status == "done" && task.CompletedAt == nil {
		now := time.Now().UTC().Format(time.RFC3339)
		task.CompletedAt = &now
	}

	// Mark as customised if content changed on a recurring instance
	if contentChanged {
		task.IsCustomized = true
	}

	// A recurring TEMPLATE (has a rule, is not itself an instance) may have its
	// schedule edited here; remember so we can propagate to future instances.
	isTemplate := task.RecurrenceOriginID == nil && task.RecurrenceRule != nil
	if isTemplate && req.RecurrenceRule != nil && *req.RecurrenceRule != "" {
		task.RecurrenceRule = req.RecurrenceRule
	}

	updated, err := h.store.Update(r.Context(), task)
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to update task")
		return
	}

	// Share toggle: keep sub-tasks in lockstep, and on un-share record a
	// revocation so peers drop their now-private copies (the owner keeps them).
	if req.Shared != nil && updated.Shared != wasShared {
		subIDs, _ := h.store.SetSubtasksShared(r.Context(), updated.ID, updated.Shared)
		if !updated.Shared && h.sync != nil {
			// Revocations are keyed to the row's owner (who keeps it), not the
			// member who flipped the toggle: the owner must not lose their own
			// row, and the actor must drop their now-private copy.
			_ = h.sync.RecordRevocation(r.Context(), "task", updated.ID, updated.OwnerID)
			for _, sid := range subIDs {
				_ = h.sync.RecordRevocation(r.Context(), "task", sid, updated.OwnerID)
			}
		}
	}

	// A task's sub-tasks and recurring instances follow it between projects.
	if projectChanged {
		_ = h.store.SetDescendantsProject(r.Context(), updated.ID, updated.ProjectID)
	}

	// Propagate template edits (title, tags, estimate, schedule) to future
	// untouched instances; customised/worked instances are preserved.
	if isTemplate {
		_ = h.store.SyncTemplateInstances(r.Context(), updated.ID, clientToday(r.URL.Query().Get("today")), updated.OwnerID)
	}

	// Optional cleanup: archive linked lists that opted in, on completion.
	if req.Status != nil && *req.Status == "done" && h.lists != nil {
		_, _ = h.lists.ArchiveForCompletedTask(r.Context(), updated.ID, owner)
	}

	// Re-arm the reminder loop whenever the reminder time was touched.
	if req.RemindAt != nil {
		_ = h.store.ClearReminderSent(r.Context(), updated.ID)
	}

	// Checking off / editing a sub-task of a recurring instance modifies that
	// instance, so it should carry forward rather than be replaced on rollover.
	if updated.ParentTaskID != nil && *updated.ParentTaskID != "" {
		h.markRecurringInstanceModified(r.Context(), *updated.ParentTaskID, owner)
	}

	// Write focus block to Google Calendar when a task gets a scheduled time
	if req.ScheduledStart != nil && *req.ScheduledStart != "" &&
		(task.Source == nil || *task.Source != "google_calendar") &&
		h.configs != nil {
		go h.writeFocusBlock(updated)
	}

	// Mirror the time block to CalDAV whenever scheduling changed in either
	// direction (set, edited, or cleared). PushTask PUTs or DELETEs as needed.
	if (req.ScheduledStart != nil || req.ScheduledEnd != nil) && h.configs != nil {
		go h.writeCalDAVBlock(updated)
	}

	// Jira writeback: close the linked ticket when task is marked done
	if req.Status != nil && *req.Status == "done" &&
		updated.Source != nil && *updated.Source == "jira" &&
		updated.SourceID != nil && h.configs != nil {
		go h.writeJiraTransition(updated)
	}

	meta := map[string]string{"entity": "task"}
	if updated.PlannedDate != nil {
		meta["date"] = *updated.PlannedDate
	}
	if updated.WeekStart != nil {
		meta["week_start"] = *updated.WeekStart
	}
	h.hub.Broadcast("task:change", meta)
	respond(w, http.StatusOK, updated)
}

// snooze pushes a task's reminder out by N minutes (default 60) and re-arms it.
// Called by the service worker's "Snooze" notification action with the session
// cookie. Body: optional {"minutes": 60}.
func (h *taskHandler) snooze(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Minutes int `json:"minutes"`
	}
	_ = decode(r, &req) // body is optional
	if req.Minutes <= 0 {
		req.Minutes = 60
	}

	// Scoped existence check gates the (id-only) snooze to tasks you can see.
	if _, gerr := h.store.Get(r.Context(), id, ownerID(r)); errors.Is(gerr, db.ErrNotFound) {
		respondError(w, http.StatusNotFound, "task not found")
		return
	}
	updated, err := h.store.SnoozeReminder(r.Context(), id, req.Minutes)
	if errors.Is(err, db.ErrNotFound) {
		respondError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to snooze reminder")
		return
	}

	meta := map[string]string{"entity": "task"}
	if updated.PlannedDate != nil {
		meta["date"] = *updated.PlannedDate
	}
	h.hub.Broadcast("task:change", meta)
	respond(w, http.StatusOK, updated)
}

// markRecurringInstanceModified flags a parent task as customised when it is a
// recurring instance, so the smart rollover carries it forward instead of
// deleting it. No-op for normal (non-recurring) parents.
func (h *taskHandler) markRecurringInstanceModified(ctx context.Context, parentID, owner string) {
	parent, err := h.store.Get(ctx, parentID, owner)
	if err != nil || parent.RecurrenceOriginID == nil || parent.IsCustomized {
		return
	}
	parent.IsCustomized = true
	_, _ = h.store.Update(ctx, parent)
}

func (h *taskHandler) listTemplates(w http.ResponseWriter, r *http.Request) {
	templates, err := h.store.ListRecurringTemplates(r.Context(), ownerID(r))
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respond(w, http.StatusOK, templates)
}

// recurringInstances returns the authoritative (id, origin, date) set of current
// recurring instances, so local-first clients can self-heal — drop instances the
// server no longer has (orphans stranded by pre-tombstone recurrence deletes).
func (h *taskHandler) recurringInstances(w http.ResponseWriter, r *http.Request) {
	refs, err := h.store.RecurringInstanceIndex(r.Context(), ownerID(r))
	if err != nil {
		respondError(w, http.StatusInternalServerError, err.Error())
		return
	}
	respond(w, http.StatusOK, refs)
}

func (h *taskHandler) delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	owner := ownerID(r)
	// Capture the task first so we know whether it came from Jira: deleting a
	// Jira-linked task should return it to the Jira pool (re-import), not lose it.
	// The scoped Get also gates the delete — you can't delete what you can't see.
	existing, getErr := h.store.Get(r.Context(), id, owner)
	if errors.Is(getErr, db.ErrNotFound) {
		respondError(w, http.StatusNotFound, "task not found")
		return
	}
	// Deleting a recurring TEMPLATE is a series-wide operation, not a row delete.
	// Hard-deleting the row would make the ON DELETE SET NULL foreign key silently
	// detach every instance it ever generated — killing generation, freezing any
	// duplicates in place, and leaving nothing to recover from. Retire it instead;
	// see db.RetireTemplate for the full account.
	//
	// No tombstone here on purpose: the row still exists. Clients learn it was
	// retired from the normal sync delta (status flips to 'cancelled'); a tombstone
	// would tell them to drop it locally and make the series unrecoverable again.
	if existing.RecurrenceRule != nil && *existing.RecurrenceRule != "" && existing.RecurrenceOriginID == nil {
		if err := h.store.RetireTemplate(r.Context(), id); err != nil {
			if errors.Is(err, db.ErrNotFound) {
				respondError(w, http.StatusNotFound, "task not found")
				return
			}
			respondError(w, http.StatusInternalServerError, "failed to delete recurring task")
			return
		}
		h.hub.Broadcast("task:change", map[string]string{"entity": "task"})
		respond(w, http.StatusNoContent, nil)
		return
	}

	// Cascade to sub-tasks: the parent_task_id FK is ON DELETE SET NULL, so
	// without this a deleted parent would orphan its sub-tasks into top-level
	// tasks (they'd resurface on the board). Fetch children BEFORE deleting the
	// parent (afterwards the FK would have nulled the link). One level deep — the
	// only nesting the app creates.
	if children, cerr := h.store.ListByParent(r.Context(), id, owner); cerr == nil {
		for _, c := range children {
			if delErr := h.store.Delete(r.Context(), c.ID); delErr != nil {
				continue
			}
			if h.attach != nil {
				h.attach.removeForOwner(r, "task", c.ID)
			}
			if h.sync != nil {
				_ = h.sync.RecordTombstone(r.Context(), "task", c.ID, c.OwnerID, c.Shared)
			}
			if h.configs != nil {
				go h.deleteCalDAVBlock(c.ID)
			}
		}
	}
	err := h.store.Delete(r.Context(), id)
	if errors.Is(err, db.ErrNotFound) {
		respondError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		respondError(w, http.StatusInternalServerError, "failed to delete task")
		return
	}
	// A deleted Jira ticket re-imports on the next sync; kick one now so it
	// reappears in the Jira panel promptly instead of vanishing until the poller.
	if h.configs != nil && existing.Source != nil && *existing.Source == "jira" {
		go h.resyncJira()
	}
	if h.attach != nil {
		h.attach.removeForOwner(r, "task", id)
	}
	if h.sync != nil {
		_ = h.sync.RecordTombstone(r.Context(), "task", id, existing.OwnerID, existing.Shared)
	}
	if h.configs != nil {
		go h.deleteCalDAVBlock(id)
	}
	h.hub.Broadcast("task:change", map[string]string{"entity": "task"})
	respond(w, http.StatusNoContent, nil)
}

// resyncJira re-imports Jira issues (used after deleting a Jira-linked task so
// the ticket returns to the panel). Runs in a goroutine; errors are ignored.
func (h *taskHandler) resyncJira() {
	cfg, err := h.configs.Get(context.Background(), "jira")
	if err != nil {
		return
	}
	var jiraCfg jira.Config
	if err := json.Unmarshal([]byte(cfg.Config), &jiraCfg); err != nil {
		return
	}
	if _, err := jira.Sync(context.Background(), jiraCfg, h.store); err != nil {
		return
	}
	h.hub.Broadcast("task:change", map[string]string{"entity": "task"})
}

// writeJiraTransition closes the linked Jira issue when a task is marked done.
// Runs in a goroutine; errors are silently ignored.
func (h *taskHandler) writeJiraTransition(task db.Task) {
	cfg, err := h.configs.Get(context.Background(), "jira")
	if err != nil {
		return
	}
	var jiraCfg jira.Config
	if err := json.Unmarshal([]byte(cfg.Config), &jiraCfg); err != nil {
		return
	}
	client := jira.NewClient(jiraCfg)
	_ = client.TransitionToDone(context.Background(), *task.SourceID)
}

// caldavClientForTasks builds a CalDAV client + chosen calendar from the stored
// config, or returns ok=false when CalDAV sync isn't enabled/configured.
func (h *taskHandler) caldavClientForTasks(ctx context.Context) (*caldav.Client, string, string, bool) {
	if h.configs == nil {
		return nil, "", "", false
	}
	cdRow, err := h.configs.Get(ctx, "caldav")
	if err != nil || !cdRow.Enabled {
		return nil, "", "", false
	}
	var cc caldavConfig
	if err := json.Unmarshal([]byte(cdRow.Config), &cc); err != nil || cc.CalendarHref == "" {
		return nil, "", "", false
	}
	fmRow, err := h.configs.Get(ctx, "fastmail")
	if err != nil {
		return nil, "", "", false
	}
	var fm struct {
		Email       string `json:"email"`
		AppPassword string `json:"app_password"`
	}
	if err := json.Unmarshal([]byte(fmRow.Config), &fm); err != nil {
		return nil, "", "", false
	}
	client, err := caldav.NewClient(caldav.Config{
		BaseURL:  caldav.FastmailBaseURL,
		Username: fm.Email,
		Password: fm.AppPassword,
	})
	if err != nil {
		return nil, "", "", false
	}
	return client, cc.CalendarHref, caldavOwner(ctx, h.store.DB(), cc), true
}

// writeCalDAVBlock mirrors a task's time block to the configured CalDAV
// calendar: PUTs the event when the task is schedulable, DELETEs it otherwise.
// Runs in a goroutine; errors are silently ignored (graceful degradation).
func (h *taskHandler) writeCalDAVBlock(task db.Task) {
	ctx := context.Background()
	client, calHref, owner, ok := h.caldavClientForTasks(ctx)
	if !ok {
		return
	}
	// The calendar is its connector's: mirror only tasks they can see.
	if task.OwnerID != owner && !task.Shared {
		return
	}
	_ = caldav.PushTask(ctx, client, calHref, task, h.appURL)
}

// deleteCalDAVBlock removes a deleted task's event from the CalDAV calendar.
func (h *taskHandler) deleteCalDAVBlock(taskID string) {
	ctx := context.Background()
	client, calHref, _, ok := h.caldavClientForTasks(ctx)
	if !ok {
		return
	}
	_ = caldav.DeleteTask(ctx, client, calHref, taskID)
}

// writeFocusBlock creates a Google Calendar event for a newly-scheduled task.
// Runs in a goroutine; errors are silently ignored (graceful degradation).
func (h *taskHandler) writeFocusBlock(task db.Task) {
	if task.ScheduledStart == nil || task.ScheduledEnd == nil {
		return
	}
	cfg, err := h.configs.Get(context.Background(), "gmail")
	if err != nil {
		return
	}
	var stored gmail.StoredToken
	if err := json.Unmarshal([]byte(cfg.Config), &stored); err != nil {
		return
	}
	if !stored.CalendarEnabled {
		return
	}
	if err := gmail.RefreshAccessToken(context.Background(),
		"", "", &stored); err != nil {
		return // can't refresh, skip
	}
	calID := "primary"
	taskURL := h.appURL + "/task/" + task.ID
	_, _ = gmail.WriteFocusBlock(context.Background(),
		stored.AccessToken, calID,
		task.Title, *task.ScheduledStart, *task.ScheduledEnd, taskURL)
}

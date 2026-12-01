package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/clevercode/sempa/internal/db"
)

// The MCP tool catalogue. Every tool goes through mcpSession.call, so it can do
// only what the REST API lets this member do. Results are compact JSON: the
// assistant reads them, so null fields and bookkeeping columns are left out.

type mcpTool struct {
	Name        string
	Title       string
	Description string
	Props       map[string]any // JSON Schema properties
	Required    []string
	Write       bool // changes data (hidden when the instance is read-only)
	Destructive bool // deletes data (hidden unless deletes are allowed)
	Run         func(ctx context.Context, s *mcpSession, a args) (any, error)
}

// args reads tool arguments, which arrive as decoded JSON.
type args map[string]any

func (a args) has(k string) bool { _, ok := a[k]; return ok }

func (a args) str(k string) string {
	if v, ok := a[k].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// strPtr returns nil when the key is absent, else a pointer to its value, with
// null read as "". Used for "omitted = unchanged, empty = clear" fields.
func (a args) strPtr(k string) *string {
	v, ok := a[k]
	if !ok {
		return nil
	}
	out := ""
	if str, ok := v.(string); ok {
		out = strings.TrimSpace(str)
	}
	return &out
}

func (a args) intPtr(k string) *int64 {
	switch v := a[k].(type) {
	case float64:
		n := int64(v)
		return &n
	case string:
		var n int64
		if _, err := fmt.Sscan(v, &n); err == nil {
			return &n
		}
	}
	return nil
}

func (a args) boolean(k string, def bool) bool {
	if v, ok := a[k].(bool); ok {
		return v
	}
	return def
}

func (a args) strings(k string) []string {
	raw, ok := a[k].([]any)
	if !ok {
		if s := a.str(k); s != "" {
			return []string{s}
		}
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// date validates an optional YYYY-MM-DD argument, defaulting to the home today.
func (a args) date(k string) (string, error) {
	d := a.str(k)
	if d == "" || strings.EqualFold(d, "today") {
		return db.ServerToday(), nil
	}
	if _, err := time.Parse("2006-01-02", d); err != nil {
		return "", fmt.Errorf("%s must be a date like 2026-03-14", k)
	}
	return d, nil
}

// optDate validates an optional date-valued argument that is passed through
// (nil when absent, "" to clear).
func (a args) optDate(k string) (*string, error) {
	p := a.strPtr(k)
	if p == nil || *p == "" {
		return p, nil
	}
	if _, err := time.Parse("2006-01-02", *p); err != nil {
		return nil, fmt.Errorf("%s must be a date like 2026-03-14", k)
	}
	return p, nil
}

func weekdayOf(date string) string {
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Weekday().String()
	}
	return ""
}

// ── Schema helpers ───────────────────────────────────────────────────────────

func pStr(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func pInt(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }
func pBool(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func pStrs(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}
func pEnum(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "enum": vals, "description": desc}
}

const (
	dDate     = "Date as YYYY-MM-DD. Defaults to today."
	dWeek     = "Any date in the week (YYYY-MM-DD); the week runs Monday to Sunday. Defaults to this week."
	dNotes    = "Notes / description (markdown). Put context and source links here."
	dEstimate = "Time estimate in minutes."
)

// ── Result shaping ───────────────────────────────────────────────────────────

// slimTask is the assistant-facing view of a task.
func slimTask(t db.Task) map[string]any {
	m := map[string]any{"id": t.ID, "title": t.Title, "status": t.Status}
	put := func(k string, v *string) {
		if v != nil && *v != "" {
			m[k] = *v
		}
	}
	put("notes", t.Description)
	put("planned_date", t.PlannedDate)
	put("week_start", t.WeekStart)
	put("parent_task_id", t.ParentTaskID)
	put("weekly_objective_id", t.WeeklyObjectiveID)
	put("project_id", t.ProjectID)
	put("completed_at", t.CompletedAt)
	put("scheduled_start", t.ScheduledStart)
	put("scheduled_end", t.ScheduledEnd)
	put("roughly_at", t.RoughlyAt)
	put("remind_at", t.RemindAt)
	put("source", t.Source)
	put("source_url", t.SourceURL)
	put("recurrence_rule", t.RecurrenceRule)
	if t.TimeEstimateMinutes != nil && *t.TimeEstimateMinutes > 0 {
		m["estimate_minutes"] = *t.TimeEstimateMinutes
	}
	if t.TimeActualMinutes != nil && *t.TimeActualMinutes > 0 {
		m["actual_minutes"] = *t.TimeActualMinutes
	}
	if len(t.Tags) > 0 {
		m["tags"] = t.Tags
	}
	if t.RecurrenceOriginID != nil {
		m["recurring_instance"] = true
	}
	if t.Shared {
		m["shared"] = true
	}
	return m
}

func slimTasks(ts []db.Task) []map[string]any {
	out := make([]map[string]any, 0, len(ts))
	for _, t := range ts {
		out = append(out, slimTask(t))
	}
	return out
}

func isDone(t db.Task) bool { return t.Status == "done" || t.Status == "cancelled" }

func slimObjective(o db.Objective) map[string]any {
	m := map[string]any{"id": o.ID, "title": o.Title, "status": o.Status, "week_start": o.WeekStart}
	if o.Description != nil && *o.Description != "" {
		m["description"] = *o.Description
	}
	if o.ProjectID != nil {
		m["project_id"] = *o.ProjectID
	}
	return m
}

func slimObjectives(os []db.Objective) []map[string]any {
	out := make([]map[string]any, 0, len(os))
	for _, o := range os {
		out = append(out, slimObjective(o))
	}
	return out
}

func slimEvent(e db.ICalEvent) map[string]any {
	m := map[string]any{"title": e.Summary, "start": e.StartTime, "end": e.EndTime}
	if e.AllDay {
		m["all_day"] = true
	}
	if e.Calendar != "" {
		m["calendar"] = e.Calendar
	}
	if e.Location != "" {
		m["location"] = e.Location
	}
	return m
}

func slimPlan(p db.DailyPlan) map[string]any {
	m := map[string]any{"status": p.Status}
	if p.Intention != nil && *p.Intention != "" {
		m["intention"] = *p.Intention
	}
	if p.Reflection != nil && *p.Reflection != "" {
		m["reflection"] = *p.Reflection
	}
	if p.Wins != nil && *p.Wins != "" {
		m["wins"] = *p.Wins
	}
	return m
}

// slimReview decodes the JSON-array columns of a week review.
func slimReview(r db.WeekReview) map[string]any {
	m := map[string]any{"week_start": r.WeekStart}
	arr := func(k string, v *string) {
		if v == nil || *v == "" {
			return
		}
		var xs []string
		if json.Unmarshal([]byte(*v), &xs) == nil {
			if len(xs) > 0 {
				m[k] = xs
			}
		} else {
			m[k] = *v
		}
	}
	arr("wins", r.Wins)
	arr("challenges", r.Challenges)
	if r.NextFocus != nil && *r.NextFocus != "" {
		m["next_focus"] = *r.NextFocus
	}
	return m
}

func sumEstimates(ts []db.Task) int64 {
	var n int64
	for _, t := range ts {
		if t.ParentTaskID == nil && !isDone(t) && t.TimeEstimateMinutes != nil {
			n += *t.TimeEstimateMinutes
		}
	}
	return n
}

// ── Shared reads ─────────────────────────────────────────────────────────────

func (s *mcpSession) dayTasks(ctx context.Context, date string) ([]db.Task, error) {
	var ts []db.Task
	err := s.get(ctx, "/tasks", url.Values{"date": {date}}, &ts)
	return ts, err
}

func (s *mcpSession) dayPlan(ctx context.Context, date string) (*db.DailyPlan, error) {
	var p db.DailyPlan
	if err := s.get(ctx, "/plans/"+date, nil, &p); err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

// dayEvents is best-effort: a calendar feed problem shouldn't sink a planning
// answer.
func (s *mcpSession) dayEvents(ctx context.Context, date string) []map[string]any {
	var evs []db.ICalEvent
	if err := s.get(ctx, "/ical/events", url.Values{"date": {date}}, &evs); err != nil {
		return []map[string]any{}
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].StartTime < evs[j].StartTime })
	out := make([]map[string]any, 0, len(evs))
	for _, e := range evs {
		out = append(out, slimEvent(e))
	}
	return out
}

func (s *mcpSession) weekObjectives(ctx context.Context, monday string) ([]db.Objective, error) {
	var os []db.Objective
	err := s.get(ctx, "/objectives", url.Values{"week_start": {monday}}, &os)
	return os, err
}

func (s *mcpSession) statusNames(ctx context.Context) map[string]db.ProjectStatus {
	var sts []db.ProjectStatus
	_ = s.get(ctx, "/project-statuses", nil, &sts)
	out := make(map[string]db.ProjectStatus, len(sts))
	for _, st := range sts {
		out[st.ID] = st
	}
	return out
}

// resolveStatusID accepts a project status by id, name or category.
func (s *mcpSession) resolveStatusID(ctx context.Context, v string) (string, error) {
	if v == "" {
		return "", nil
	}
	sts := s.statusNames(ctx)
	if _, ok := sts[v]; ok {
		return v, nil
	}
	for id, st := range sts {
		if strings.EqualFold(st.Name, v) {
			return id, nil
		}
	}
	for id, st := range sts {
		if strings.EqualFold(st.Category, v) {
			return id, nil
		}
	}
	names := make([]string, 0, len(sts))
	for _, st := range sts {
		names = append(names, st.Name)
	}
	sort.Strings(names)
	return "", fmt.Errorf("unknown project status %q; use one of: %s", v, strings.Join(names, ", "))
}

func slimProject(p db.Project, sts map[string]db.ProjectStatus) map[string]any {
	m := map[string]any{"id": p.ID, "title": p.Title}
	if st, ok := sts[p.StatusID]; ok {
		m["status"] = st.Name
		m["status_category"] = st.Category
	}
	if p.Description != nil && *p.Description != "" {
		m["description"] = *p.Description
	}
	if p.StartDate != nil && *p.StartDate != "" {
		m["start_date"] = *p.StartDate
	}
	if p.TargetDate != nil && *p.TargetDate != "" {
		m["target_date"] = *p.TargetDate
	}
	return m
}

// ── Catalogue ────────────────────────────────────────────────────────────────

func mcpTools() []mcpTool {
	taskFields := map[string]any{
		"title":               pStr("Short, action-oriented title."),
		"notes":               pStr(dNotes),
		"planned_date":        pStr("Day to do it (YYYY-MM-DD). Omit to put it in the backlog."),
		"estimate_minutes":    pInt(dEstimate),
		"tags":                pStrs("Tag names. New tags are created automatically; prefer the user's existing tags (list_tags)."),
		"project_id":          pStr("Project to file it under."),
		"weekly_objective_id": pStr("Weekly objective it serves."),
		"roughly_at":          pStr("Rough time of day, HH:MM (used for ordering only)."),
		"source_url":          pStr("Link to where the task came from (http/https), e.g. an email or doc."),
	}
	with := func(base map[string]any, extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}

	return []mcpTool{
		// ── Reads ────────────────────────────────────────────────────────
		{
			Name:        "get_overview",
			Title:       "Day overview",
			Description: "Everything about one day: the daily plan (intention/reflection), calendar events, the day's tasks (open and done, with planned minutes), this week's objectives and the backlog size. Start here for daily planning or a daily briefing.",
			Props:       map[string]any{"date": pStr(dDate)},
			Run:         toolOverview,
		},
		{
			Name:        "get_week",
			Title:       "Week overview",
			Description: "A whole week: objectives, tasks per day with planned minutes, tasks parked on the week without a day, and the week's review if written. Use for weekly planning and reviews.",
			Props:       map[string]any{"week": pStr(dWeek)},
			Run:         toolWeek,
		},
		{
			Name:        "list_tasks",
			Title:       "List tasks",
			Description: "List tasks in one scope: a day (date), a week (week), a project (project_id), the sub-tasks of a task (parent_id), or the backlog (default: undated, unfinished tasks).",
			Props: map[string]any{
				"date":         pStr("A day, YYYY-MM-DD."),
				"week":         pStr("Any date in a week: tasks parked on that week."),
				"project_id":   pStr("A project id."),
				"parent_id":    pStr("A task id, to list its sub-tasks."),
				"include_done": pBool("Include done/cancelled tasks (default true for day/week/project, n/a for backlog)."),
			},
			Run: toolListTasks,
		},
		{
			Name:        "get_task",
			Title:       "Get task",
			Description: "One task in full, with its sub-tasks and any checklists linked to it.",
			Props:       map[string]any{"id": pStr("Task id.")},
			Required:    []string{"id"},
			Run:         toolGetTask,
		},
		{
			Name:        "search",
			Title:       "Search Sempa",
			Description: "Full-text search across tasks, weekly objectives and journal entries (daily intentions/reflections, week reviews). Use before creating a task to avoid duplicates.",
			Props: map[string]any{
				"query": pStr("Words to search for."),
				"tags":  pStrs("Only tasks with these tags."),
			},
			Run: toolSearch,
		},
		{
			Name:        "get_calendar",
			Title:       "Calendar events",
			Description: "Calendar events (from the user's subscribed and connected calendars) for one or more consecutive days.",
			Props: map[string]any{
				"date": pStr("First day, YYYY-MM-DD. Defaults to today."),
				"days": pInt("How many days, 1-14. Default 1."),
			},
			Run: toolCalendar,
		},
		{
			Name:        "list_projects",
			Title:       "List projects",
			Description: "All projects with their status, dates and description.",
			Run:         toolListProjects,
		},
		{
			Name:        "get_project",
			Title:       "Get project",
			Description: "A project with its tasks (open and done), objectives and checklists. Use when scoping or reviewing a project.",
			Props:       map[string]any{"id": pStr("Project id.")},
			Required:    []string{"id"},
			Run:         toolGetProject,
		},
		{
			Name:        "list_lists",
			Title:       "List checklists",
			Description: "Standalone checklists (Lists), optionally only those in a project.",
			Props: map[string]any{
				"project_id":       pStr("Only lists in this project."),
				"include_archived": pBool("Include archived lists."),
			},
			Run: toolListLists,
		},
		{
			Name:        "get_list",
			Title:       "Get checklist",
			Description: "A checklist with its items.",
			Props:       map[string]any{"id": pStr("List id.")},
			Required:    []string{"id"},
			Run:         toolGetList,
		},
		{
			Name:        "list_tags",
			Title:       "List tags",
			Description: "The user's tags.",
			Run:         toolListTags,
		},
		{
			Name:        "get_journal",
			Title:       "Journal",
			Description: "Recent daily intentions/reflections and weekly reviews, newest first. Useful for spotting patterns before planning.",
			Props:       map[string]any{"limit": pInt("How many of each, 1-60. Default 14.")},
			Run:         toolJournal,
		},
		{
			Name:        "get_time_insights",
			Title:       "Time insights",
			Description: "How the user's actual time compares with their estimates, overall and per tag (a multiplier > 1 means things take longer than planned). Use to keep plans realistic.",
			Run:         toolInsights,
		},

		// ── Writes ───────────────────────────────────────────────────────
		{
			Name:        "create_task",
			Title:       "Create task",
			Description: "Create a task. With planned_date it lands on that day's board; without, in the backlog. Pass parent_task_id to add a sub-task.",
			Props: with(taskFields, map[string]any{
				"parent_task_id": pStr("Make it a sub-task of this task."),
				"week":           pStr("Park it on a week (any date in that week) without picking a day."),
			}),
			Required: []string{"title"},
			Write:    true,
			Run:      toolCreateTask,
		},
		{
			Name:        "update_task",
			Title:       "Update task",
			Description: "Change a task. Only the fields you pass change. Pass planned_date \"\" to move it back to the backlog, project_id \"\" to unlink it. To finish a task use complete_task.",
			Props: with(taskFields, map[string]any{
				"id":              pStr("Task id."),
				"status":          pEnum("Status.", "backlog", "planned", "in_progress", "done", "cancelled"),
				"week":            pStr("Park on a week (any date in it); \"\" clears."),
				"actual_minutes":  pInt("Time actually spent, in minutes."),
				"scheduled_start": pStr("Timebox start, YYYY-MM-DDTHH:MM:SS local time; \"\" clears."),
				"scheduled_end":   pStr("Timebox end, YYYY-MM-DDTHH:MM:SS local time; \"\" clears."),
				"remind_at":       pStr("Reminder time, ISO 8601; \"\" clears."),
			}),
			Required: []string{"id"},
			Write:    true,
			Run:      toolUpdateTask,
		},
		{
			Name:        "complete_task",
			Title:       "Complete task",
			Description: "Mark a task done, or reopen it with done=false.",
			Props: map[string]any{
				"id":             pStr("Task id."),
				"done":           pBool("true to complete (default), false to reopen."),
				"actual_minutes": pInt("Time actually spent, in minutes (optional)."),
			},
			Required: []string{"id"},
			Write:    true,
			Run:      toolCompleteTask,
		},
		{
			Name:        "delete_task",
			Title:       "Delete task",
			Description: "Permanently delete a task and its sub-tasks. Prefer status \"cancelled\" unless the user asked to delete.",
			Props:       map[string]any{"id": pStr("Task id.")},
			Required:    []string{"id"},
			Write:       true,
			Destructive: true,
			Run:         toolDeleteTask,
		},
		{
			Name:        "set_daily_plan",
			Title:       "Set daily plan",
			Description: "Write the day's intention (morning) or reflection and wins (shutdown). Only the fields you pass change.",
			Props: map[string]any{
				"date":       pStr(dDate),
				"intention":  pStr("The day's intention / focus, one or two sentences."),
				"reflection": pStr("End-of-day reflection."),
				"wins":       pStr("The day's wins."),
			},
			Write: true,
			Run:   toolSetPlan,
		},
		{
			Name:        "create_objective",
			Title:       "Create weekly objective",
			Description: "Add a weekly objective: an outcome for the week that tasks can link to. Aim for 1-3 per week.",
			Props: map[string]any{
				"title":       pStr("The outcome, phrased as a result."),
				"description": pStr("Why it matters / what done looks like."),
				"week":        pStr(dWeek),
				"project_id":  pStr("Project it belongs to."),
			},
			Required: []string{"title"},
			Write:    true,
			Run:      toolCreateObjective,
		},
		{
			Name:        "update_objective",
			Title:       "Update weekly objective",
			Description: "Change a weekly objective, mark it completed/cancelled, or move it to another week.",
			Props: map[string]any{
				"id":          pStr("Objective id."),
				"title":       pStr("New title."),
				"description": pStr("New description."),
				"status":      pEnum("Status.", "active", "completed", "cancelled"),
				"week":        pStr("Move to the week containing this date."),
				"project_id":  pStr("Project id; \"\" unlinks."),
			},
			Required: []string{"id"},
			Write:    true,
			Run:      toolUpdateObjective,
		},
		{
			Name:        "set_week_review",
			Title:       "Set week review",
			Description: "Write the end-of-week review. Only the fields you pass change.",
			Props: map[string]any{
				"week":       pStr(dWeek),
				"wins":       pStrs("What went well."),
				"challenges": pStrs("What got in the way."),
				"next_focus": pStr("Focus for next week."),
			},
			Write: true,
			Run:   toolSetReview,
		},
		{
			Name:        "create_project",
			Title:       "Create project",
			Description: "Create a project. Follow up with create_objective / create_task (project_id) to scope it.",
			Props: map[string]any{
				"title":       pStr("Project name."),
				"description": pStr("Goal, scope and definition of done (markdown)."),
				"status":      pStr("Status name or category (planning, active, on_hold, done, archived). Default: the first status."),
				"start_date":  pStr("YYYY-MM-DD."),
				"target_date": pStr("YYYY-MM-DD."),
			},
			Required: []string{"title"},
			Write:    true,
			Run:      toolCreateProject,
		},
		{
			Name:        "update_project",
			Title:       "Update project",
			Description: "Change a project. Only the fields you pass change; \"\" clears a date.",
			Props: map[string]any{
				"id":          pStr("Project id."),
				"title":       pStr("New name."),
				"description": pStr("New description."),
				"status":      pStr("Status name or category."),
				"start_date":  pStr("YYYY-MM-DD, \"\" clears."),
				"target_date": pStr("YYYY-MM-DD, \"\" clears."),
			},
			Required: []string{"id"},
			Write:    true,
			Run:      toolUpdateProject,
		},
		{
			Name:        "create_list",
			Title:       "Create checklist",
			Description: "Create a checklist, optionally with items, in a project or attached to a task.",
			Props: map[string]any{
				"name":       pStr("List name."),
				"items":      pStrs("Initial items, in order."),
				"project_id": pStr("Project to file it under."),
				"task_id":    pStr("Task to attach it to."),
			},
			Required: []string{"name"},
			Write:    true,
			Run:      toolCreateList,
		},
		{
			Name:        "add_list_items",
			Title:       "Add checklist items",
			Description: "Append items to a checklist.",
			Props: map[string]any{
				"list_id": pStr("List id."),
				"items":   pStrs("Items to add, in order."),
			},
			Required: []string{"list_id", "items"},
			Write:    true,
			Run:      toolAddListItems,
		},
		{
			Name:        "update_list_item",
			Title:       "Update checklist item",
			Description: "Tick off, untick or reword a checklist item.",
			Props: map[string]any{
				"id":   pStr("Item id."),
				"text": pStr("New text."),
				"done": pBool("Ticked or not."),
			},
			Required: []string{"id"},
			Write:    true,
			Run:      toolUpdateListItem,
		},
	}
}

var mcpToolIndex = func() map[string]mcpTool {
	m := map[string]mcpTool{}
	for _, t := range mcpTools() {
		m[t.Name] = t
	}
	return m
}()

// available reports whether the instance's settings expose a tool.
func (s *mcpSession) available(t mcpTool) bool {
	if t.Destructive {
		return s.cfg.AllowDeletes
	}
	if t.Write {
		return s.cfg.AllowWrites
	}
	return true
}

func (s *mcpSession) toolList() []map[string]any {
	out := []map[string]any{}
	for _, t := range mcpTools() {
		if !s.available(t) {
			continue
		}
		schema := map[string]any{"type": "object", "properties": t.Props}
		if t.Props == nil {
			schema["properties"] = map[string]any{}
		}
		if len(t.Required) > 0 {
			schema["required"] = t.Required
		}
		out = append(out, map[string]any{
			"name":        t.Name,
			"title":       t.Title,
			"description": t.Description,
			"inputSchema": schema,
			"annotations": map[string]any{
				"title":           t.Title,
				"readOnlyHint":    !t.Write,
				"destructiveHint": t.Destructive,
				"idempotentHint":  !t.Write,
				"openWorldHint":   false,
			},
		})
	}
	return out
}

// callTool runs a tool. A failure inside the tool comes back as an isError
// result (so the assistant can read it and adjust); only an unknown tool is a
// protocol error.
func (s *mcpSession) callTool(ctx context.Context, name string, a map[string]any) (any, *rpcError) {
	t, ok := mcpToolIndex[name]
	if !ok {
		return nil, &rpcError{rpcInvalidParams, "unknown tool: " + name}
	}
	if !s.available(t) {
		msg := errMCPReadOnly.Error()
		if t.Destructive && s.cfg.AllowWrites {
			msg = errMCPNoDelete.Error()
		}
		return toolResult(nil, errors.New(msg)), nil
	}
	if a == nil {
		a = map[string]any{}
	}
	for _, k := range t.Required {
		if v, ok := a[k]; !ok || v == nil || v == "" {
			return toolResult(nil, fmt.Errorf("%s is required", k)), nil
		}
	}
	return toolResult(t.Run(ctx, s, args(a))), nil
}

func toolResult(v any, err error) map[string]any {
	if err != nil {
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": err.Error()}},
			"isError": true,
		}
	}
	b, _ := json.Marshal(emptyIfNilSlice(v))
	return map[string]any{"content": []map[string]any{{"type": "text", "text": string(b)}}}
}

// ── Read tools ───────────────────────────────────────────────────────────────

func toolOverview(ctx context.Context, s *mcpSession, a args) (any, error) {
	date, err := a.date("date")
	if err != nil {
		return nil, err
	}
	tasks, err := s.dayTasks(ctx, date)
	if err != nil {
		return nil, err
	}
	var open, done []db.Task
	for _, t := range tasks {
		if isDone(t) {
			done = append(done, t)
		} else {
			open = append(open, t)
		}
	}
	plan, err := s.dayPlan(ctx, date)
	if err != nil {
		return nil, err
	}
	objs, _ := s.weekObjectives(ctx, mondayOfDate(date))
	var backlog []db.Task
	_ = s.get(ctx, "/tasks", nil, &backlog)

	out := map[string]any{
		"date":                 date,
		"weekday":              weekdayOf(date),
		"home_today":           db.ServerToday(),
		"calendar":             s.dayEvents(ctx, date),
		"open_tasks":           slimTasks(open),
		"done_tasks":           slimTasks(done),
		"planned_open_minutes": sumEstimates(open),
		"week_objectives":      slimObjectives(objs),
		"backlog_count":        len(backlog),
	}
	if plan != nil {
		out["daily_plan"] = slimPlan(*plan)
	}
	return out, nil
}

func toolWeek(ctx context.Context, s *mcpSession, a args) (any, error) {
	d, err := a.date("week")
	if err != nil {
		return nil, err
	}
	monday := mondayOfDate(d)
	start, _ := time.Parse("2006-01-02", monday)

	seen := map[string]bool{}
	days := make([]map[string]any, 0, 7)
	for i := 0; i < 7; i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		ts, err := s.dayTasks(ctx, date)
		if err != nil {
			return nil, err
		}
		var open, done []db.Task
		for _, t := range ts {
			seen[t.ID] = true
			if isDone(t) {
				done = append(done, t)
			} else {
				open = append(open, t)
			}
		}
		day := map[string]any{
			"date":                 date,
			"weekday":              weekdayOf(date),
			"open_tasks":           slimTasks(open),
			"done_count":           len(done),
			"planned_open_minutes": sumEstimates(open),
		}
		if p, _ := s.dayPlan(ctx, date); p != nil && p.Intention != nil && *p.Intention != "" {
			day["intention"] = *p.Intention
		}
		days = append(days, day)
	}
	var parked []db.Task
	if err := s.get(ctx, "/tasks", url.Values{"week_start": {monday}}, &parked); err != nil {
		return nil, err
	}
	var unscheduled []db.Task
	for _, t := range parked {
		if !seen[t.ID] && !isDone(t) {
			unscheduled = append(unscheduled, t)
		}
	}
	objs, err := s.weekObjectives(ctx, monday)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"week_start":               monday,
		"home_today":               db.ServerToday(),
		"objectives":               slimObjectives(objs),
		"days":                     days,
		"parked_on_week_unplanned": slimTasks(unscheduled),
	}
	var rev db.WeekReview
	if err := s.get(ctx, "/weeks/"+monday+"/review", nil, &rev); err == nil {
		out["review"] = slimReview(rev)
	}
	return out, nil
}

func toolListTasks(ctx context.Context, s *mcpSession, a args) (any, error) {
	q := url.Values{}
	path := "/tasks"
	switch {
	case a.str("date") != "":
		d, err := a.date("date")
		if err != nil {
			return nil, err
		}
		q.Set("date", d)
	case a.str("week") != "":
		d, err := a.date("week")
		if err != nil {
			return nil, err
		}
		q.Set("week_start", mondayOfDate(d))
	case a.str("project_id") != "":
		path = "/projects/" + url.PathEscape(a.str("project_id")) + "/tasks"
	case a.str("parent_id") != "":
		q.Set("parent_id", a.str("parent_id"))
	}
	var ts []db.Task
	if err := s.get(ctx, path, q, &ts); err != nil {
		return nil, err
	}
	if !a.boolean("include_done", true) {
		kept := ts[:0]
		for _, t := range ts {
			if !isDone(t) {
				kept = append(kept, t)
			}
		}
		ts = kept
	}
	return slimTasks(ts), nil
}

func toolGetTask(ctx context.Context, s *mcpSession, a args) (any, error) {
	id := a.str("id")
	var t db.Task
	if err := s.get(ctx, "/tasks/"+url.PathEscape(id), nil, &t); err != nil {
		return nil, err
	}
	out := slimTask(t)
	var subs []db.Task
	if err := s.get(ctx, "/tasks", url.Values{"parent_id": {id}}, &subs); err == nil && len(subs) > 0 {
		out["subtasks"] = slimTasks(subs)
	}
	var lists []db.List
	if err := s.get(ctx, "/lists", url.Values{"task_id": {id}}, &lists); err == nil && len(lists) > 0 {
		ls := make([]map[string]any, 0, len(lists))
		for _, l := range lists {
			ls = append(ls, map[string]any{"id": l.ID, "name": l.Name})
		}
		out["lists"] = ls
	}
	return out, nil
}

func toolSearch(ctx context.Context, s *mcpSession, a args) (any, error) {
	q := url.Values{}
	if v := a.str("query"); v != "" {
		q.Set("q", v)
	}
	if tags := a.strings("tags"); len(tags) > 0 {
		q.Set("tags", strings.Join(tags, ","))
	}
	if len(q) == 0 {
		return nil, errors.New("pass a query or tags")
	}
	var res struct {
		Tasks      []db.Task      `json:"tasks"`
		Objectives []db.Objective `json:"objectives"`
		Journal    []any          `json:"journal"`
	}
	if err := s.get(ctx, "/search", q, &res); err != nil {
		return nil, err
	}
	return map[string]any{
		"tasks":      slimTasks(res.Tasks),
		"objectives": slimObjectives(res.Objectives),
		"journal":    emptyIfNilSlice(res.Journal),
	}, nil
}

func toolCalendar(ctx context.Context, s *mcpSession, a args) (any, error) {
	d, err := a.date("date")
	if err != nil {
		return nil, err
	}
	n := int64(1)
	if p := a.intPtr("days"); p != nil {
		n = *p
	}
	if n < 1 {
		n = 1
	}
	if n > 14 {
		n = 14
	}
	start, _ := time.Parse("2006-01-02", d)
	out := make([]map[string]any, 0, n)
	for i := 0; i < int(n); i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		out = append(out, map[string]any{"date": date, "weekday": weekdayOf(date), "events": s.dayEvents(ctx, date)})
	}
	return out, nil
}

func toolListProjects(ctx context.Context, s *mcpSession, _ args) (any, error) {
	var ps []db.Project
	if err := s.get(ctx, "/projects", nil, &ps); err != nil {
		return nil, err
	}
	sts := s.statusNames(ctx)
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, slimProject(p, sts))
	}
	return out, nil
}

func toolGetProject(ctx context.Context, s *mcpSession, a args) (any, error) {
	id := url.PathEscape(a.str("id"))
	var p db.Project
	if err := s.get(ctx, "/projects/"+id, nil, &p); err != nil {
		return nil, err
	}
	out := slimProject(p, s.statusNames(ctx))
	var ts []db.Task
	if err := s.get(ctx, "/projects/"+id+"/tasks", nil, &ts); err == nil {
		var open, done []db.Task
		for _, t := range ts {
			if isDone(t) {
				done = append(done, t)
			} else {
				open = append(open, t)
			}
		}
		out["open_tasks"] = slimTasks(open)
		out["done_task_count"] = len(done)
		out["open_estimate_minutes"] = sumEstimates(open)
	}
	var objs []db.Objective
	if err := s.get(ctx, "/projects/"+id+"/objectives", nil, &objs); err == nil {
		out["objectives"] = slimObjectives(objs)
	}
	var lists []db.List
	if err := s.get(ctx, "/lists", url.Values{"project_id": {p.ID}}, &lists); err == nil && len(lists) > 0 {
		ls := make([]map[string]any, 0, len(lists))
		for _, l := range lists {
			ls = append(ls, map[string]any{"id": l.ID, "name": l.Name})
		}
		out["lists"] = ls
	}
	return out, nil
}

func toolListLists(ctx context.Context, s *mcpSession, a args) (any, error) {
	q := url.Values{}
	if v := a.str("project_id"); v != "" {
		q.Set("project_id", v)
	}
	if a.boolean("include_archived", false) {
		q.Set("archived", "1")
	}
	var lists []db.List
	if err := s.get(ctx, "/lists", q, &lists); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(lists))
	for _, l := range lists {
		m := map[string]any{"id": l.ID, "name": l.Name}
		if l.ProjectID != nil {
			m["project_id"] = *l.ProjectID
		}
		if l.TaskID != nil {
			m["task_id"] = *l.TaskID
		}
		if l.ArchivedAt != nil {
			m["archived"] = true
		}
		out = append(out, m)
	}
	return out, nil
}

func toolGetList(ctx context.Context, s *mcpSession, a args) (any, error) {
	id := url.PathEscape(a.str("id"))
	var l db.List
	if err := s.get(ctx, "/lists/"+id, nil, &l); err != nil {
		return nil, err
	}
	var items []db.ListItem
	if err := s.get(ctx, "/lists/"+id+"/items", nil, &items); err != nil {
		return nil, err
	}
	is := make([]map[string]any, 0, len(items))
	for _, it := range items {
		m := map[string]any{"id": it.ID, "text": it.Text, "done": it.Done}
		if it.Category != nil && *it.Category != "" {
			m["category"] = *it.Category
		}
		is = append(is, m)
	}
	return map[string]any{"id": l.ID, "name": l.Name, "items": is}, nil
}

func toolListTags(ctx context.Context, s *mcpSession, _ args) (any, error) {
	var tags []struct {
		Name string `json:"name"`
	}
	if err := s.get(ctx, "/tags", nil, &tags); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(tags))
	for _, t := range tags {
		names = append(names, t.Name)
	}
	return names, nil
}

func toolJournal(ctx context.Context, s *mcpSession, a args) (any, error) {
	n := int64(14)
	if p := a.intPtr("limit"); p != nil {
		n = *p
	}
	if n < 1 {
		n = 1
	}
	if n > 60 {
		n = 60
	}
	lim := url.Values{"limit": {fmt.Sprint(n)}}
	var plans []db.DailyPlan
	if err := s.get(ctx, "/plans", lim, &plans); err != nil {
		return nil, err
	}
	var reviews []db.WeekReview
	if err := s.get(ctx, "/weeks/reviews", lim, &reviews); err != nil {
		return nil, err
	}
	days := make([]map[string]any, 0, len(plans))
	for _, p := range plans {
		m := slimPlan(p)
		m["date"] = p.PlanDate
		days = append(days, m)
	}
	weeks := make([]map[string]any, 0, len(reviews))
	for _, r := range reviews {
		weeks = append(weeks, slimReview(r))
	}
	return map[string]any{"days": days, "weeks": weeks}, nil
}

func toolInsights(ctx context.Context, s *mcpSession, _ args) (any, error) {
	var v any
	err := s.get(ctx, "/insights/time", nil, &v)
	return v, err
}

// ── Write tools ──────────────────────────────────────────────────────────────

func toolCreateTask(ctx context.Context, s *mcpSession, a args) (any, error) {
	body := map[string]any{"title": a.str("title")}
	if v := a.str("notes"); v != "" {
		body["description"] = v
	}
	if a.str("planned_date") != "" {
		d, err := a.date("planned_date")
		if err != nil {
			return nil, err
		}
		body["planned_date"] = d
		body["week_start"] = mondayOfDate(d)
	} else if a.str("week") != "" {
		d, err := a.date("week")
		if err != nil {
			return nil, err
		}
		body["week_start"] = mondayOfDate(d)
		body["status"] = "planned"
	}
	if p := a.intPtr("estimate_minutes"); p != nil && *p > 0 {
		body["time_estimate_minutes"] = *p
	}
	if tags := a.strings("tags"); len(tags) > 0 {
		body["tags"] = tags
	}
	for _, k := range []string{"project_id", "weekly_objective_id", "roughly_at", "parent_task_id"} {
		if v := a.str(k); v != "" {
			body[k] = v
		}
	}
	if v := a.str("source_url"); v != "" {
		if !isWebLink(v) {
			return nil, errors.New("source_url must be an http(s) link")
		}
		body["source_url"] = v
	}
	var t db.Task
	if err := s.send(ctx, http.MethodPost, "/tasks", body, &t); err != nil {
		return nil, err
	}
	return slimTask(t), nil
}

func toolUpdateTask(ctx context.Context, s *mcpSession, a args) (any, error) {
	id := a.str("id")
	body := map[string]any{}
	if a.has("title") {
		if a.str("title") == "" {
			return nil, errors.New("title can't be empty")
		}
		body["title"] = a.str("title")
	}
	if p := a.strPtr("notes"); p != nil {
		body["description"] = *p
	}
	if p, err := a.optDate("planned_date"); err != nil {
		return nil, err
	} else if p != nil {
		body["planned_date"] = *p
		if *p == "" {
			body["status"] = "backlog"
			body["week_start"] = ""
		} else {
			body["week_start"] = mondayOfDate(*p)
		}
	}
	if p, err := a.optDate("week"); err != nil {
		return nil, err
	} else if p != nil {
		if *p == "" {
			body["week_start"] = ""
		} else {
			body["week_start"] = mondayOfDate(*p)
		}
	}
	if v := a.str("status"); v != "" {
		body["status"] = v
		if v != "done" {
			body["completed_at"] = ""
		}
	}
	if p := a.intPtr("estimate_minutes"); p != nil {
		body["time_estimate_minutes"] = *p
	}
	if p := a.intPtr("actual_minutes"); p != nil {
		body["time_actual_minutes"] = *p
	}
	if a.has("tags") {
		body["tags"] = emptyIfNilSlice(a.strings("tags"))
	}
	for _, k := range []string{"project_id", "weekly_objective_id", "roughly_at", "scheduled_start", "scheduled_end", "remind_at"} {
		if p := a.strPtr(k); p != nil {
			body[k] = *p
		}
	}
	if len(body) == 0 {
		return nil, errors.New("nothing to change")
	}
	var t db.Task
	if err := s.send(ctx, http.MethodPatch, "/tasks/"+url.PathEscape(id), body, &t); err != nil {
		return nil, err
	}
	return slimTask(t), nil
}

func toolCompleteTask(ctx context.Context, s *mcpSession, a args) (any, error) {
	id := url.PathEscape(a.str("id"))
	body := map[string]any{}
	if a.boolean("done", true) {
		body["status"] = "done"
	} else {
		var t db.Task
		if err := s.get(ctx, "/tasks/"+id, nil, &t); err != nil {
			return nil, err
		}
		status := "backlog"
		if t.PlannedDate != nil && *t.PlannedDate != "" || t.WeekStart != nil && *t.WeekStart != "" {
			status = "planned"
		}
		body["status"] = status
		body["completed_at"] = ""
	}
	if p := a.intPtr("actual_minutes"); p != nil {
		body["time_actual_minutes"] = *p
	}
	var t db.Task
	if err := s.send(ctx, http.MethodPatch, "/tasks/"+id, body, &t); err != nil {
		return nil, err
	}
	return slimTask(t), nil
}

func toolDeleteTask(ctx context.Context, s *mcpSession, a args) (any, error) {
	if err := s.send(ctx, http.MethodDelete, "/tasks/"+url.PathEscape(a.str("id")), nil, nil); err != nil {
		return nil, err
	}
	return map[string]any{"deleted": a.str("id")}, nil
}

// toolSetPlan merges into the existing plan: the REST upsert replaces every
// field, so unspecified ones are carried over from what's there.
func toolSetPlan(ctx context.Context, s *mcpSession, a args) (any, error) {
	date, err := a.date("date")
	if err != nil {
		return nil, err
	}
	cur, err := s.dayPlan(ctx, date)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"status": "pending"}
	if cur != nil {
		body["status"] = cur.Status
		body["intention"] = cur.Intention
		body["reflection"] = cur.Reflection
		body["wins"] = cur.Wins
		body["shutdown_at"] = cur.ShutdownAt
	}
	changed := false
	for _, k := range []string{"intention", "reflection", "wins"} {
		if p := a.strPtr(k); p != nil {
			body[k] = *p
			changed = true
		}
	}
	if !changed {
		return nil, errors.New("pass intention, reflection or wins")
	}
	var p db.DailyPlan
	if err := s.send(ctx, http.MethodPut, "/plans/"+date, body, &p); err != nil {
		return nil, err
	}
	out := slimPlan(p)
	out["date"] = date
	return out, nil
}

func toolCreateObjective(ctx context.Context, s *mcpSession, a args) (any, error) {
	d, err := a.date("week")
	if err != nil {
		return nil, err
	}
	body := map[string]any{"title": a.str("title"), "week_start": mondayOfDate(d)}
	if v := a.str("description"); v != "" {
		body["description"] = v
	}
	if v := a.str("project_id"); v != "" {
		body["project_id"] = v
	}
	var o db.Objective
	if err := s.send(ctx, http.MethodPost, "/objectives", body, &o); err != nil {
		return nil, err
	}
	return slimObjective(o), nil
}

func toolUpdateObjective(ctx context.Context, s *mcpSession, a args) (any, error) {
	body := map[string]any{}
	if v := a.str("title"); v != "" {
		body["title"] = v
	}
	if p := a.strPtr("description"); p != nil {
		body["description"] = *p
	}
	if v := a.str("status"); v != "" {
		body["status"] = v
	}
	if a.str("week") != "" {
		d, err := a.date("week")
		if err != nil {
			return nil, err
		}
		body["week_start"] = mondayOfDate(d)
	}
	if p := a.strPtr("project_id"); p != nil {
		body["project_id"] = *p
	}
	if len(body) == 0 {
		return nil, errors.New("nothing to change")
	}
	var o db.Objective
	if err := s.send(ctx, http.MethodPatch, "/objectives/"+url.PathEscape(a.str("id")), body, &o); err != nil {
		return nil, err
	}
	return slimObjective(o), nil
}

func toolSetReview(ctx context.Context, s *mcpSession, a args) (any, error) {
	d, err := a.date("week")
	if err != nil {
		return nil, err
	}
	monday := mondayOfDate(d)
	body := map[string]any{}
	var cur db.WeekReview
	if err := s.get(ctx, "/weeks/"+monday+"/review", nil, &cur); err == nil {
		body["wins"], body["challenges"], body["next_focus"] = cur.Wins, cur.Challenges, cur.NextFocus
	} else if !isNotFound(err) {
		return nil, err
	}
	changed := false
	for _, k := range []string{"wins", "challenges"} {
		if a.has(k) {
			b, _ := json.Marshal(emptyIfNilSlice(a.strings(k)))
			body[k] = string(b)
			changed = true
		}
	}
	if p := a.strPtr("next_focus"); p != nil {
		body["next_focus"] = *p
		changed = true
	}
	if !changed {
		return nil, errors.New("pass wins, challenges or next_focus")
	}
	var r db.WeekReview
	if err := s.send(ctx, http.MethodPut, "/weeks/"+monday+"/review", body, &r); err != nil {
		return nil, err
	}
	return slimReview(r), nil
}

func toolCreateProject(ctx context.Context, s *mcpSession, a args) (any, error) {
	body := map[string]any{"title": a.str("title")}
	if v := a.str("description"); v != "" {
		body["description"] = v
	}
	statusID, err := s.resolveStatusID(ctx, a.str("status"))
	if err != nil {
		return nil, err
	}
	if statusID != "" {
		body["status_id"] = statusID
	}
	for _, k := range []string{"start_date", "target_date"} {
		p, err := a.optDate(k)
		if err != nil {
			return nil, err
		}
		if p != nil && *p != "" {
			body[k] = *p
		}
	}
	var p db.Project
	if err := s.send(ctx, http.MethodPost, "/projects", body, &p); err != nil {
		return nil, err
	}
	return slimProject(p, s.statusNames(ctx)), nil
}

func toolUpdateProject(ctx context.Context, s *mcpSession, a args) (any, error) {
	body := map[string]any{}
	if v := a.str("title"); v != "" {
		body["title"] = v
	}
	if p := a.strPtr("description"); p != nil {
		body["description"] = *p
	}
	if v := a.str("status"); v != "" {
		id, err := s.resolveStatusID(ctx, v)
		if err != nil {
			return nil, err
		}
		body["status_id"] = id
	}
	for _, k := range []string{"start_date", "target_date"} {
		p, err := a.optDate(k)
		if err != nil {
			return nil, err
		}
		if p != nil {
			body[k] = *p
		}
	}
	if len(body) == 0 {
		return nil, errors.New("nothing to change")
	}
	var p db.Project
	if err := s.send(ctx, http.MethodPatch, "/projects/"+url.PathEscape(a.str("id")), body, &p); err != nil {
		return nil, err
	}
	return slimProject(p, s.statusNames(ctx)), nil
}

func toolCreateList(ctx context.Context, s *mcpSession, a args) (any, error) {
	body := map[string]any{"name": a.str("name")}
	for _, k := range []string{"project_id", "task_id"} {
		if v := a.str(k); v != "" {
			body[k] = v
		}
	}
	var l db.List
	if err := s.send(ctx, http.MethodPost, "/lists", body, &l); err != nil {
		return nil, err
	}
	for _, it := range a.strings("items") {
		if err := s.send(ctx, http.MethodPost, "/lists/"+url.PathEscape(l.ID)+"/items", map[string]any{"text": it}, nil); err != nil {
			return nil, err
		}
	}
	return toolGetList(ctx, s, args{"id": l.ID})
}

func toolAddListItems(ctx context.Context, s *mcpSession, a args) (any, error) {
	id := a.str("list_id")
	items := a.strings("items")
	if len(items) == 0 {
		return nil, errors.New("items is required")
	}
	for _, it := range items {
		if err := s.send(ctx, http.MethodPost, "/lists/"+url.PathEscape(id)+"/items", map[string]any{"text": it}, nil); err != nil {
			return nil, err
		}
	}
	return toolGetList(ctx, s, args{"id": id})
}

func toolUpdateListItem(ctx context.Context, s *mcpSession, a args) (any, error) {
	body := map[string]any{}
	if v := a.str("text"); v != "" {
		body["text"] = v
	}
	if v, ok := a["done"].(bool); ok {
		body["done"] = v
	}
	if len(body) == 0 {
		return nil, errors.New("nothing to change")
	}
	var it db.ListItem
	if err := s.send(ctx, http.MethodPatch, "/list-items/"+url.PathEscape(a.str("id")), body, &it); err != nil {
		return nil, err
	}
	return map[string]any{"id": it.ID, "list_id": it.ListID, "text": it.Text, "done": it.Done}, nil
}

package api

import (
	"fmt"
	"strings"
)

// MCP prompts: ready-made rituals the user can start from their assistant (in
// Claude they appear as slash commands / "add from Sempa"). Each one is just
// instructions; the assistant then gathers what it needs through the tools,
// including from whatever other connectors it has (email, calendar, docs, …).

type mcpPrompt struct {
	Name        string
	Title       string
	Description string
	Args        []mcpPromptArg
	Text        func(a map[string]string) string
}

type mcpPromptArg struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

func orToday(v string) string {
	if strings.TrimSpace(v) == "" {
		return "today"
	}
	return v
}

var mcpPrompts = []mcpPrompt{
	{
		Name:        "daily_overview",
		Title:       "Daily overview",
		Description: "A morning briefing: what's on today, what's realistic, and an intention for the day.",
		Args:        []mcpPromptArg{{Name: "date", Description: "Day to plan (YYYY-MM-DD). Defaults to today."}},
		Text: func(a map[string]string) string {
			return fmt.Sprintf(`Give me my daily overview from Sempa for %s.

1. Call get_overview for that day (and get_time_insights if my tasks have estimates).
2. If you have other connectors (email, calendar, chat, docs), skim them for anything that needs action today and isn't in Sempa yet.
3. Then give me a short briefing:
   - My calendar, and how much focus time is actually free around it.
   - The tasks on my board, in a sensible order, with the total planned time against the free time, adjusted by my usual estimate multiplier. If it doesn't fit, say what to move and where.
   - Anything new you found that should become a task, as a proposed list. Don't create them until I say so.
   - How today serves this week's objectives.
4. Suggest a one-sentence intention for the day. If I accept it, save it with set_daily_plan.

Keep it brief and skimmable.`, orToday(a["date"]))
		},
	},
	{
		Name:        "weekly_planning",
		Title:       "Weekly planning",
		Description: "Review last week, set this week's objectives, and spread the work across the days.",
		Args:        []mcpPromptArg{{Name: "week", Description: "Any date in the week to plan. Defaults to this week."}},
		Text: func(a map[string]string) string {
			week := "this week"
			if w := strings.TrimSpace(a["week"]); w != "" {
				week = "the week containing " + w
			}
			return fmt.Sprintf(`Help me plan %s in Sempa.

1. Look back: get_week for the previous week (done vs. not done, objectives hit or missed) and get_journal for recent reflections. Summarise in a few lines what went well and what slipped.
2. If last week has no review yet, offer to write one with set_week_review from what you found.
3. Look ahead: get_week for the week being planned, get_calendar for its 7 days, list_projects for active projects, and the backlog (list_tasks with no scope). Use my other connectors too if you have them (email threads waiting on me, upcoming deadlines, meeting prep).
4. Propose 1-3 weekly objectives, each a concrete outcome tied to a project where it fits.
5. Propose a day-by-day plan: which existing tasks go on which day, which new tasks are needed (with estimates), respecting meetings and my estimate multiplier from get_time_insights. Leave slack; don't fill every hour.
6. Show me the plan as a compact table and wait for my go-ahead. Then create the objectives, create or move the tasks (planned_date, weekly_objective_id), and confirm what changed.`, week)
		},
	},
	{
		Name:        "project_scoping",
		Title:       "Scope a project",
		Description: "Turn an idea or an existing project into a goal, milestones and first tasks.",
		Args:        []mcpPromptArg{{Name: "project", Description: "A project name or id, or a short description of a new idea.", Required: true}},
		Text: func(a map[string]string) string {
			return fmt.Sprintf(`Help me scope this project in Sempa: %s

1. Check whether it already exists (list_projects, search). If it does, read it with get_project.
2. Gather context from this conversation and any other connectors you have (docs, email threads, notes).
3. Ask me at most three questions you genuinely need answered (deadline, definition of done, constraints).
4. Then propose:
   - A one-paragraph goal and definition of done.
   - Milestones, as weekly objectives with target weeks.
   - The first 5-10 concrete next tasks with estimates, and which ones to schedule this week.
   - Risks or open questions, as a checklist.
5. After I approve, create or update the project (create_project / update_project with the scope in the description), the objectives, the tasks (with project_id) and the checklist (create_list).`, a["project"])
		},
	},
	{
		Name:        "suggest_tasks",
		Title:       "Suggest tasks",
		Description: "Find commitments and to-dos in your other tools and this conversation that aren't in Sempa yet.",
		Args:        []mcpPromptArg{{Name: "focus", Description: "Optional: where to look or what to focus on (e.g. \"email from this week\")."}},
		Text: func(a map[string]string) string {
			focus := ""
			if f := strings.TrimSpace(a["focus"]); f != "" {
				focus = "\nFocus on: " + f
			}
			return fmt.Sprintf(`Find things I've committed to or need to do that aren't in Sempa yet.%s

1. Look through this conversation and any other connectors you have (email, calendar, chats, documents, issue trackers): promises I made, requests waiting on me, deadlines, follow-ups after meetings.
2. For each candidate, search Sempa to make sure it isn't already a task.
3. Propose a numbered list: title (action-oriented), suggested day or backlog, estimate, project/tags if obvious, and the source link.
4. Create only the ones I pick (create_task, with source_url and notes giving context).`, focus)
		},
	},
	{
		Name:        "daily_shutdown",
		Title:       "Daily shutdown",
		Description: "Close the day: review what got done, move what didn't, and write a short reflection.",
		Args:        []mcpPromptArg{{Name: "date", Description: "Day to close (YYYY-MM-DD). Defaults to today."}},
		Text: func(a map[string]string) string {
			return fmt.Sprintf(`Walk me through my Sempa shutdown for %s.

1. get_overview for the day. List what got done and what's still open.
2. For each open task, suggest: tomorrow, a later day this week, back to the backlog, or cancel. Apply my choices with update_task.
3. Ask me how the day went in one question, then draft a short reflection and 1-3 wins. Save them with set_daily_plan once I'm happy.
4. Finish with a one-line preview of tomorrow (get_overview for the next day).`, orToday(a["date"]))
		},
	},
}

func promptList() []map[string]any {
	out := make([]map[string]any, 0, len(mcpPrompts))
	for _, p := range mcpPrompts {
		out = append(out, map[string]any{
			"name": p.Name, "title": p.Title, "description": p.Description, "arguments": p.Args,
		})
	}
	return out
}

func getPrompt(name string, a map[string]string) (map[string]any, error) {
	for _, p := range mcpPrompts {
		if p.Name != name {
			continue
		}
		if a == nil {
			a = map[string]string{}
		}
		for _, arg := range p.Args {
			if arg.Required && strings.TrimSpace(a[arg.Name]) == "" {
				return nil, fmt.Errorf("argument %q is required", arg.Name)
			}
		}
		return map[string]any{
			"description": p.Description,
			"messages": []map[string]any{{
				"role":    "user",
				"content": map[string]any{"type": "text", "text": p.Text(a)},
			}},
		}, nil
	}
	return nil, fmt.Errorf("unknown prompt: %s", name)
}

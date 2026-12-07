/**
 * Unfinished tasks to offer for rollover onto a day.
 *
 * Looks back ROLLOVER_DAYS, not just yesterday: on a Monday the unfinished
 * work is Friday's, and after a few days away it's spread over several days.
 * Recurring instances are left out, since the series already puts a fresh one
 * on the day.
 */

import { api } from '$lib/api';
import type { Task } from '$lib/types';
import { offsetDate, weekStart } from '$lib/utils';

export const ROLLOVER_DAYS = 7;

export async function unfinishedBefore(day: string, days = ROLLOVER_DAYS): Promise<Task[]> {
  const from = offsetDate(day, -days);
  // The window spans at most two weeks: two queries instead of one per day.
  const weeks = [...new Set([weekStart(from), weekStart(offsetDate(day, -1))])];
  const lists = await Promise.all(weeks.map((ws) => api.tasks.listByWeek(ws)));
  const byId = new Map<string, Task>();
  for (const t of lists.flat()) {
    const d = t.planned_date;
    if (!d || d < from || d >= day) continue;
    if (t.status !== 'planned' && t.status !== 'in_progress') continue;
    if (t.recurrence_origin_id) continue;
    byId.set(t.id, t);
  }
  // Oldest first, then in board order within a day.
  return [...byId.values()].sort(
    (a, b) => a.planned_date!.localeCompare(b.planned_date!) || (a.position ?? 0) - (b.position ?? 0),
  );
}

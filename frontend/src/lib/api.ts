import { isTauri } from './tauri/bridge';

import type {
  Attachment,
  CreateProjectInput,
  Project,
  ProjectCategory,
  ProjectStatus,
  UpdateProjectInput,
  BackupRun,
  BackupHealth,
  DurationSample,
  BackupSettingsResponse,
  CreateObjectiveInput,
  CreateTaskInput,
  DailyPlan,
  FastmailEmail,
  GmailIntegrationConfig,
  JiraIntegrationConfig,
  LinkUnfurl,
  NotificationSettings,
  Objective,
  SearchResults,
  WebhookConfig,
  PomodoroSession,
  TimeInsights,
  List,
  ListItem,
  AppUser,
  SyncResult,
  TagDefinition,
  Task,
  UpdateObjectiveInput,
  UpdateTaskInput,
  UpsertPlanInput,
  WeekReview,
} from './types';

/** A model available on the Ollama host, with its on-disk size in bytes. */
export interface AiModel { name: string; size: number }
/** A model a Tailscale Aperture gateway serves this server (see backend ai/gateway.go). */
export interface AiGatewayModel {
  /** What to ask for: the model id, or "provider/id" when one id is listed twice. */
  id: string;
  name: string;
  provider?: string;
  wire: 'openai_chat' | 'anthropic_messages' | '';
  context_window?: number;
  usable: boolean;
  /** Why it can't be used (e.g. passthrough needs a key Sempa doesn't hold). */
  reason?: string;
}
export type AiProvider = 'ollama' | 'aperture';
export interface McpSettings {
  enabled: boolean;
  allow_writes: boolean;
  allow_deletes: boolean;
  endpoint: string;    // the URL to give an MCP client (APP_URL + /mcp)
  on_tailnet: boolean; // whether THIS request reached the server over the tailnet
}

export interface McpToken {
  id: string;
  name: string;
  prefix: string;
  created_at: string;
  last_used_at: string | null;
}

export interface AiTitleConfig {
  enabled: boolean;
  /** Where AI requests go: the Ollama host below, or the Aperture gateway. */
  provider: AiProvider;
  base_url: string;
  model: string;
  gateway_url: string;
  gateway_model: string;
  /** The model in use (for whichever provider) answers. */
  reachable: boolean;
  /** The Ollama host answers, whichever provider is in use. */
  ollama_reachable?: boolean;
  available_models: AiModel[];
  gateway: { reachable: boolean; error?: string; models: AiGatewayModel[] };
}
/** Progress snapshot of an in-flight model download. */
export interface AiPullState {
  status: string;
  completed: number;
  total: number;
  done: boolean;
  error: string;
}

// Resolve the API base URL:
// 1. Build-time env var (dev only, via .env.development): VITE_API_URL. Never
//    set one for production builds: it overrides the server the user entered,
//    and the web image is published, so every self-hoster's browser would call
//    that host (issue #106).
// 2. Runtime user-configured server (mobile/native): stored in localStorage
// 3. Fallback: empty string → relative URLs (web served by Go)
// Client's local date as YYYY-MM-DD, sent to the server so recurring-task
// rollover uses the user's "today" rather than the server's timezone.
function localToday(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function getBaseUrl(): string {
  const envUrl = import.meta.env.VITE_API_URL as string | undefined;
  if (envUrl) return envUrl;
  if (typeof localStorage !== 'undefined') {
    const stored = localStorage.getItem('sempa_server_url');
    if (stored) return stored;
  }
  return '';
}

/** Update the stored server URL (call from login/settings). */
export function setServerUrl(url: string) {
  const trimmed = url.replace(/\/+$/, '');
  localStorage.setItem('sempa_server_url', trimmed);
}

/** Read the currently configured server URL. */
export function getServerUrl(): string {
  return typeof localStorage !== 'undefined'
    ? localStorage.getItem('sempa_server_url') ?? ''
    : '';
}

// Desktop bearer token. Stored in the OS keyring (Secret Service on Linux) via
// secret.ts; this in-memory cache is what the synchronous request hot-path reads.
// localStorage is a fallback only (keyring unavailable / pre-load window).
const TAURI_TOKEN_KEY = 'sempa_tauri_token';
let tauriTokenCache: string | null = null; // null = not yet loaded

/**
 * Load the desktop token from the keyring into the cache (migrating any legacy
 * plaintext token). Call once at startup, before the auth gate. No-op off Tauri.
 */
export async function initTauriToken(): Promise<void> {
  if (!isTauri()) return;
  try {
    const { loadKeyringToken } = await import('$lib/tauri/secret');
    tauriTokenCache = await loadKeyringToken(TAURI_TOKEN_KEY);
  } catch {
    // Keyring unreachable → use the legacy plaintext value if present.
    tauriTokenCache =
      typeof localStorage !== 'undefined' ? localStorage.getItem(TAURI_TOKEN_KEY) ?? '' : '';
  }
}

export function getTauriToken(): string {
  if (tauriTokenCache !== null) return tauriTokenCache;
  // Pre-load window / off-Tauri: read the plaintext fallback synchronously.
  return typeof localStorage !== 'undefined' ? localStorage.getItem(TAURI_TOKEN_KEY) ?? '' : '';
}
export function setTauriToken(token: string) {
  tauriTokenCache = token;
  if (isTauri()) {
    void import('$lib/tauri/secret').then((m) => m.saveKeyringToken(TAURI_TOKEN_KEY, token));
  } else if (typeof localStorage !== 'undefined') {
    localStorage.setItem(TAURI_TOKEN_KEY, token);
  }
}
export function clearTauriToken() {
  tauriTokenCache = '';
  if (isTauri()) {
    void import('$lib/tauri/secret').then((m) => m.deleteKeyringToken(TAURI_TOKEN_KEY));
  } else if (typeof localStorage !== 'undefined') {
    localStorage.removeItem(TAURI_TOKEN_KEY);
  }
}

// Native mobile token (Android Capacitor) — same Bearer auth pattern as Tauri
const NATIVE_TOKEN_KEY = 'sempa_native_token';
export function getNativeToken(): string {
  return typeof localStorage !== 'undefined' ? localStorage.getItem(NATIVE_TOKEN_KEY) ?? '' : '';
}
export function setNativeToken(token: string) {
  localStorage.setItem(NATIVE_TOKEN_KEY, token);
}
export function clearNativeToken() {
  localStorage.removeItem(NATIVE_TOKEN_KEY);
}

// Hard ceiling on any single HTTP request. Without this, a fetch to an
// unreachable/slow host (e.g. a sleeping Tailscale backend, or the wrong URL
// typed at the Connect screen) hangs at the network layer for the platform
// default — tens of seconds — with the UI stuck on "Connecting…". An
// AbortController turns that into a prompt, catchable failure on EVERY call
// path (connect probe, auth, sync), not just ones a caller remembered to wrap.
const REQUEST_TIMEOUT_MS = 15_000;

async function req<T>(path: string, init?: RequestInit, timeoutMs: number = REQUEST_TIMEOUT_MS): Promise<T> {
  const base = getBaseUrl();
  const extraHeaders: Record<string, string> = { 'Content-Type': 'application/json' };

  // Use Bearer token for Tauri desktop and Android native (avoids cross-origin cookie issues)
  const bearerToken = isTauri() ? getTauriToken() : getNativeToken();
  if (bearerToken) extraHeaders['Authorization'] = `Bearer ${bearerToken}`;

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  let res: Response;
  try {
    res = await fetch(`${base}${path}`, {
      ...init,
      headers: { ...extraHeaders, ...(init?.headers as Record<string, string> ?? {}) },
      // Omit credentials when using Bearer auth; web browser sessions still use cookies
      credentials: bearerToken ? 'omit' : 'include',
      signal: init?.signal ?? controller.signal,
    });
  } catch (e) {
    // Normalise an abort into a clear, catchable error rather than a bare
    // DOMException, so callers can show "server didn't respond".
    if (e instanceof DOMException && e.name === 'AbortError') {
      throw new Error(`Request to ${path} timed out`);
    }
    throw e;
  } finally {
    clearTimeout(timer);
  }
  if (!res.ok) {
    const body = await res.text();
    throw new Error(`${res.status} ${res.statusText}: ${body}`);
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

const body = (data: unknown) => JSON.stringify(data);

/** Current Bearer token for native/desktop, or '' on web (cookie auth). */
function currentBearer(): string {
  return isTauri() ? getTauriToken() : getNativeToken();
}

/**
 * Build a URL for direct browser consumption (<img>, <a>, downloads).
 * On native/desktop the Authorization header can't be set on these, so the
 * Bearer token is passed via ?token= (the backend accepts it for auth).
 */
export function authedFileUrl(path: string): string {
  const url = `${getBaseUrl()}${path}`;
  const token = currentBearer();
  if (!token) return url;
  return `${url}${url.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`;
}

/** Upload a single file via multipart/form-data with optional progress callback. */
function uploadFile<T>(path: string, file: File, onProgress?: (pct: number) => void): Promise<T> {
  return uploadMultipart<T>(path, file, {}, onProgress);
}

/** Upload a file plus extra form fields via multipart/form-data. */
function uploadMultipart<T>(
  path: string,
  file: File,
  fields: Record<string, string>,
  onProgress?: (pct: number) => void,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    form.append('file', file);
    for (const [k, v] of Object.entries(fields)) form.append(k, v);

    const xhr = new XMLHttpRequest();
    xhr.open('POST', `${getBaseUrl()}${path}`);

    const token = currentBearer();
    if (token) {
      xhr.setRequestHeader('Authorization', `Bearer ${token}`);
    } else {
      xhr.withCredentials = true; // send session cookie on web
    }

    if (onProgress && xhr.upload) {
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable) onProgress(Math.round((e.loaded / e.total) * 100));
      };
    }

    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve(xhr.responseText ? JSON.parse(xhr.responseText) : (undefined as T));
        } catch {
          resolve(undefined as T);
        }
      } else {
        reject(new Error(`${xhr.status}: ${xhr.responseText || xhr.statusText}`));
      }
    };
    xhr.onerror = () => reject(new Error('Upload failed'));
    xhr.send(form);
  });
}

const httpApi = {
  setup: {
    status: () => req<{ done: boolean }>('/api/v1/setup/status'),
    complete: () => req<{ done: boolean }>('/api/v1/setup/complete', { method: 'POST' }),
  },

  auth: {
    config: () => req<{ google_enabled: boolean; password_enabled: boolean }>('/api/v1/auth/config'),
    me: () => req<{ authenticated: boolean; auth_enabled: boolean; google_enabled: boolean; email?: string; username?: string; user_id?: string; name?: string; is_admin?: boolean; multi_user?: boolean }>('/api/v1/auth/me'),
    login: (username: string, password: string) =>
      req<{ status: string; token?: string }>('/api/v1/auth/login', { method: 'POST', body: body({ username, password }) }),
    logout: () => req<void>('/api/v1/auth/logout', { method: 'POST' }),
    nativeFinalize: (linkToken: string) =>
      req<{ status: string; token?: string }>('/api/v1/auth/native/finalize', { method: 'POST', body: body({ link_token: linkToken }) }),
    // User & credential management (server-only). Admin-gated server-side.
    users: {
      list: () => req<AppUser[]>('/api/v1/users'),
      // password omitted/empty = a Google-only invite (passwordless account).
      create: (input: { email: string; name: string; password?: string; is_admin: boolean }) =>
        req<AppUser>('/api/v1/users', { method: 'POST', body: body(input) }),
      delete: (id: string) => req<{ status: string }>(`/api/v1/users/${id}`, { method: 'DELETE' }),
      setPassword: (id: string, password: string) =>
        req<{ status: string }>(`/api/v1/users/${id}/password`, { method: 'POST', body: body({ password }) }),
    },
    changePassword: (current_password: string, new_password: string) =>
      req<{ status: string }>('/api/v1/users/password', { method: 'POST', body: body({ current_password, new_password }) }),
  },

  // Global search across tasks, objectives and journal. Tags filter tasks only;
  // match 'all' = AND, 'any' = OR.
  search: (q: string, tags: string[] = [], match: 'any' | 'all' = 'any') => {
    const p = new URLSearchParams();
    if (q.trim()) p.set('q', q.trim());
    if (tags.length) p.set('tags', tags.join(','));
    if (match === 'all') p.set('match', 'all');
    return req<SearchResults>(`/api/v1/search?${p.toString()}`);
  },

  // Open Graph link preview for a URL (server-fetched + cached).
  unfurl: (url: string) =>
    req<LinkUnfurl>(`/api/v1/unfurl?url=${encodeURIComponent(url)}`),
  // Same-origin proxy URL for a preview thumbnail — load this in an <img> so it
  // works regardless of mixed-content/hotlink/CORS. Carries the auth token on
  // native/desktop where <img> can't send the Authorization header.
  unfurlImageUrl: (imageUrl: string) =>
    authedFileUrl(`/api/v1/unfurl/image?url=${encodeURIComponent(imageUrl)}`),

  // AI-assist features — run on the instance's model (local Ollama or Aperture). Each returns
  // { available: false } when AI is off, so callers hide the feature. A long
  // timeout accommodates CPU inference on small models.
  ai: {
    quickAdd: (text: string, today: string, tags: string[]) =>
      req<{ available: boolean; title?: string; planned_date?: string; time_estimate_minutes?: number; reminder_at?: string; tags?: string[] }>(
        '/api/v1/ai/quick-add', { method: 'POST', body: body({ text, today, tags }) }, 90_000),
    summarize: (title: string, bodyText: string) =>
      req<{ available: boolean; summary?: string; time_estimate_minutes?: number }>(
        '/api/v1/ai/summarize', { method: 'POST', body: body({ title, body: bodyText }) }, 90_000),
    suggestTags: (title: string, notes: string, available_tags: string[]) =>
      req<{ available: boolean; tags?: string[]; new_tags?: string[] }>(
        '/api/v1/ai/suggest-tags', { method: 'POST', body: body({ title, notes, available_tags }) }, 90_000),
    breakdown: (title: string, notes: string) =>
      req<{ available: boolean; subtasks?: string[] }>(
        '/api/v1/ai/breakdown', { method: 'POST', body: body({ title, notes }) }, 90_000),
    tidyNotes: (notes: string) =>
      req<{ available: boolean; notes?: string }>(
        '/api/v1/ai/tidy-notes', { method: 'POST', body: body({ notes }) }, 90_000),
    planDay: (date: string, tasks: { id: string; title: string; minutes: number }[], events: { title: string; start: string; end: string }[]) =>
      req<{ available: boolean; order?: string[]; schedule?: { id: string; roughly_at: string; minutes: number }[]; note?: string }>(
        '/api/v1/ai/plan-day', { method: 'POST', body: body({ date, tasks, events }) }, 90_000),
    predictTime: (title: string, tags: string[]) =>
      req<{ available: boolean; personalized?: boolean; samples?: number; minutes?: number; note?: string }>(
        '/api/v1/ai/predict-time', { method: 'POST', body: body({ title, tags }) }, 90_000),
    organizeList: (items: string[]) =>
      req<{ available: boolean; groups?: { category: string; items: string[] }[] }>(
        '/api/v1/ai/organize-list', { method: 'POST', body: body({ items }) }, 90_000),
    weeklyReview: (completed: string[], objectives: { title: string; status: string }[]) =>
      req<{ available: boolean; wins?: string[]; challenges?: string[]; next_focus?: string }>(
        '/api/v1/ai/weekly-review', { method: 'POST', body: body({ completed, objectives }) }, 90_000),
    reflectionPrompts: (done: string[], undone: string[]) =>
      req<{ available: boolean; prompts?: string[] }>(
        '/api/v1/ai/reflection-prompts', { method: 'POST', body: body({ done, undone }) }, 90_000),
    // Turn a URL or pasted text into a task (+ steps as subtasks) and a companion
    // list (+ items). Longer timeout: it may fetch a page AND run inference.
    import: (input: { url?: string; text?: string }) =>
      req<{ available: boolean; type?: string; title?: string; notes?: string; steps?: { title: string; detail: string }[]; list_name?: string; items?: string[]; source_url?: string }>(
        '/api/v1/ai/import', { method: 'POST', body: body(input) }, 120_000),
  },

  tasks: {
    listByDate:   (date: string)        => req<Task[]>(`/api/v1/tasks?date=${date}&today=${localToday()}`),
    listByWeek:   (weekStart: string)   => req<Task[]>(`/api/v1/tasks?week_start=${weekStart}&today=${localToday()}`),
    listBacklog:  ()                    => req<Task[]>('/api/v1/tasks'),
    listByRecurrenceOrigin: (originId: string) => req<Task[]>(`/api/v1/tasks?recurrence_origin=${originId}`),
    listBySource: (source: string)      => req<Task[]>(`/api/v1/tasks?source=${source}`),
    listByParent: (parentId: string)    => req<Task[]>(`/api/v1/tasks?parent_id=${parentId}`),
    listWithReminders: ()               => req<Task[]>('/api/v1/tasks?with_reminders=1'),
    get:          (id: string)        => req<Task>(`/api/v1/tasks/${id}`),
    create: (input: CreateTaskInput) =>
      // ?today= so a recurring template's first instance lands on the user's
      // device date, not the server's home/UTC date.
      req<Task>(`/api/v1/tasks?today=${localToday()}`, { method: 'POST', body: body(input) }),
    update: (id: string, patch: UpdateTaskInput) =>
      req<Task>(`/api/v1/tasks/${id}`, { method: 'PATCH', body: body(patch) }),
    delete: (id: string) => req<void>(`/api/v1/tasks/${id}`, { method: 'DELETE' }),
  },

  attachments: {
    listForTask:      (taskId: string) => req<Attachment[]>(`/api/v1/tasks/${taskId}/attachments`),
    listForObjective: (objId: string)  => req<Attachment[]>(`/api/v1/objectives/${objId}/attachments`),
    uploadToTask: (taskId: string, file: File, onProgress?: (pct: number) => void) =>
      uploadFile<Attachment>(`/api/v1/tasks/${taskId}/attachments`, file, onProgress),
    uploadToObjective: (objId: string, file: File, onProgress?: (pct: number) => void) =>
      uploadFile<Attachment>(`/api/v1/objectives/${objId}/attachments`, file, onProgress),
    listForProject: (projectId: string) => req<Attachment[]>(`/api/v1/projects/${projectId}/attachments`),
    uploadToProject: (projectId: string, file: File, onProgress?: (pct: number) => void) =>
      uploadFile<Attachment>(`/api/v1/projects/${projectId}/attachments`, file, onProgress),
    delete:      (id: string) => req<void>(`/api/v1/attachments/${id}`, { method: 'DELETE' }),
    downloadUrl: (id: string) => authedFileUrl(`/api/v1/attachments/${id}/download`),
  },

  backup: {
    getSettings: () => req<BackupSettingsResponse>('/api/v1/backup/settings'),
    updateSettings: (payload: {
      enabled: boolean;
      schedule_hour: number;
      retention: number;
      security_mode: string;
      destinations: unknown;
      passphrase?: string;
    }) => req<BackupSettingsResponse>('/api/v1/backup/settings', { method: 'PUT', body: body(payload) }),
    runs: (limit = 20) => req<BackupRun[]>(`/api/v1/backup/runs?limit=${limit}`),
    // Cheap DB-only health read (no Google round-trip), safe to poll app-wide.
    health: () => req<BackupHealth>('/api/v1/backup/health'),
    run: () => req<{ run: BackupRun; error?: string }>('/api/v1/backup/run', { method: 'POST' }),
    test: (id: string) =>
      req<{ ok: boolean; existing_backups?: number; error?: string }>('/api/v1/backup/test', {
        method: 'POST', body: body({ id }),
      }),
    downloadUrl: () => authedFileUrl('/api/v1/backup/download'),
    restore: (file: File, passphrase?: string, onProgress?: (pct: number) => void) =>
      uploadMultipart<{ status: string }>('/api/v1/backup/restore', file,
        passphrase ? { passphrase } : {}, onProgress),
    driveAuthUrl: (native = false) =>
      authedFileUrl('/api/v1/backup/drive/auth' + (native ? '?native=true' : '')),
    driveStatus: () => req<{ connected: boolean; email?: string; needs_reconnect?: boolean }>('/api/v1/backup/drive'),
    driveDisconnect: () => req<void>('/api/v1/backup/drive', { method: 'DELETE' }),
  },

  devices: {
    register: (token: string, platform: string) =>
      req<any>('/api/v1/devices', { method: 'POST', body: body({ token, platform }) }),
    unregister: (token: string) =>
      req<void>('/api/v1/devices', { method: 'DELETE', body: body({ token }) }),
    // ── Dock pairing (scoped, revocable device token) ──
    // start/status are public (the unpaired device has no token); approve/list/
    // revoke are authenticated (the already-signed-in app).
    pairStart: (deviceName: string, platform = 'dock') =>
      req<{ code: string; expires_in: number }>('/api/v1/devices/pair/start', {
        method: 'POST', body: body({ device_name: deviceName, platform }),
      }),
    pairStatus: (code: string) =>
      req<{ status: string; token?: string }>(`/api/v1/devices/pair/status?code=${encodeURIComponent(code)}`),
    pairApprove: (code: string) =>
      req<{ device_name: string; platform: string }>('/api/v1/devices/pair/approve', {
        method: 'POST', body: body({ code }),
      }),
    list: () =>
      req<Array<{ id: string; device_name: string; platform: string; approved_at: string | null; created_at: string }>>('/api/v1/devices'),
    revoke: (id: string) => req<void>(`/api/v1/devices/${id}`, { method: 'DELETE' }),
  },

  // AI assistant (MCP server). Server-only (not in LOCAL_CORE): the switch is
  // instance-wide and admin-only; tokens are per member and shown once.
  mcp: {
    getSettings: () => req<McpSettings>('/api/v1/mcp/settings'),
    putSettings: (s: Pick<McpSettings, 'enabled' | 'allow_writes' | 'allow_deletes'>) =>
      req<McpSettings>('/api/v1/mcp/settings', { method: 'PUT', body: body(s) }),
    listTokens: () => req<McpToken[]>('/api/v1/mcp/tokens'),
    createToken: (name: string) =>
      req<McpToken & { token: string }>('/api/v1/mcp/tokens', { method: 'POST', body: body({ name }) }),
    revokeToken: (id: string) => req<void>(`/api/v1/mcp/tokens/${id}`, { method: 'DELETE' }),
  },

  notifications: {
    getSettings: () => req<NotificationSettings>('/api/v1/notifications/settings'),
    putSettings: (s: NotificationSettings) =>
      req<NotificationSettings>('/api/v1/notifications/settings', { method: 'PUT', body: body(s) }),
    vapidPublicKey: () => req<{ key: string }>('/api/v1/notifications/vapid-public-key'),
    subscribeWebPush: (sub: { endpoint: string; keys: { p256dh: string; auth: string }; platform: string }) =>
      req<unknown>('/api/v1/notifications/webpush/subscribe', { method: 'POST', body: body(sub) }),
    unsubscribeWebPush: (endpoint: string) =>
      req<void>('/api/v1/notifications/webpush/subscribe', { method: 'DELETE', body: body({ endpoint }) }),
    testWebhook: (cfg: WebhookConfig) =>
      req<{ ok: boolean }>('/api/v1/notifications/webhook/test', { method: 'POST', body: body(cfg) }),
  },

  objectives: {
    listByWeek: (weekStart: string) =>
      req<Objective[]>(`/api/v1/objectives?week_start=${weekStart}`),
    get: (id: string) => req<Objective>(`/api/v1/objectives/${id}`),
    create: (input: CreateObjectiveInput) =>
      req<Objective>('/api/v1/objectives', { method: 'POST', body: body(input) }),
    update: (id: string, patch: UpdateObjectiveInput) =>
      req<Objective>(`/api/v1/objectives/${id}`, { method: 'PATCH', body: body(patch) }),
    delete: (id: string) => req<void>(`/api/v1/objectives/${id}`, { method: 'DELETE' }),
  },

  plans: {
    get: (date: string) => req<DailyPlan>(`/api/v1/plans/${date}`),
    list: (limit?: number) =>
      req<DailyPlan[]>(`/api/v1/plans${limit ? `?limit=${limit}` : ''}`),
    upsert: (date: string, input: UpsertPlanInput) =>
      req<DailyPlan>(`/api/v1/plans/${date}`, { method: 'PUT', body: body(input) }),
  },

  pomodoros: {
    create: (input: {
      task_id: string;
      duration_minutes: number;
      started_at: string;
      completed_at?: string;
      was_completed: boolean;
    }) => req<PomodoroSession>('/api/v1/pomodoros', { method: 'POST', body: body(input) }),
    listByTask: (taskId: string) => req<PomodoroSession[]>(`/api/v1/pomodoros?task_id=${taskId}`),
  },

  insights: {
    // Planned-vs-actual time profile. Server-only (not in LOCAL_CORE), so callers
    // must tolerate failure on pure-offline clients with no server configured.
    time: () => req<TimeInsights>('/api/v1/insights/time'),
    // Raw logged durations (no estimate required) for the activity-bucket
    // learning profile — see stores/timeProfile.svelte.ts.
    durations: () => req<DurationSample[]>('/api/v1/insights/durations'),
  },

  // Lists — local-first (in LOCAL_CORE): reads/writes the local DB on Tauri/
  // Capacitor and syncs; this httpApi path serves server-configured web clients.
  lists: {
    list: (taskId?: string, archived = false, projectId?: string) => {
      const qs = new URLSearchParams();
      if (taskId) qs.set('task_id', taskId);
      if (archived) qs.set('archived', '1');
      if (projectId) qs.set('project_id', projectId);
      const q = qs.toString();
      return req<List[]>(`/api/v1/lists${q ? `?${q}` : ''}`);
    },
    get: (id: string) => req<List>(`/api/v1/lists/${id}`),
    create: (input: { name: string; task_id?: string | null; shared?: boolean; project_id?: string }) =>
      req<List>('/api/v1/lists', { method: 'POST', body: body(input) }),
    // project_id: '' unlinks, an id links.
    update: (id: string, patch: { name?: string; task_id?: string | null; position?: number; archived?: boolean; archive_on_complete?: boolean; shared?: boolean; project_id?: string }) =>
      req<List>(`/api/v1/lists/${id}`, { method: 'PATCH', body: body(patch) }),
    delete: (id: string) => req<{ status: string }>(`/api/v1/lists/${id}`, { method: 'DELETE' }),
    items: (id: string) => req<ListItem[]>(`/api/v1/lists/${id}/items`),
    addItem: (id: string, text: string) =>
      req<ListItem>(`/api/v1/lists/${id}/items`, { method: 'POST', body: body({ text }) }),
    reorder: (id: string, ids: string[]) =>
      req<{ status: string }>(`/api/v1/lists/${id}/items/reorder`, { method: 'POST', body: body({ ids }) }),
    updateItem: (id: string, patch: { text?: string; done?: boolean; position?: number; category?: string | null }) =>
      req<ListItem>(`/api/v1/list-items/${id}`, { method: 'PATCH', body: body(patch) }),
    deleteItem: (id: string) => req<{ status: string }>(`/api/v1/list-items/${id}`, { method: 'DELETE' }),
  },

  // Projects — local-first (in LOCAL_CORE), like lists.
  projects: {
    list: () => req<Project[]>('/api/v1/projects'),
    get: (id: string) => req<Project>(`/api/v1/projects/${id}`),
    create: (input: CreateProjectInput) =>
      req<Project>('/api/v1/projects', { method: 'POST', body: body(input) }),
    update: (id: string, patch: UpdateProjectInput) =>
      req<Project>(`/api/v1/projects/${id}`, { method: 'PATCH', body: body(patch) }),
    delete: (id: string) => req<{ status: string }>(`/api/v1/projects/${id}`, { method: 'DELETE' }),
    // Top-level tasks only (no sub-tasks / recurring instances), all statuses but cancelled.
    tasks: (id: string) => req<Task[]>(`/api/v1/projects/${id}/tasks`),
    objectives: (id: string) => req<Objective[]>(`/api/v1/projects/${id}/objectives`),
  },

  // User-customisable project statuses (Settings → Projects). Global, like tags.
  projectStatuses: {
    list: () => req<ProjectStatus[]>('/api/v1/project-statuses'),
    create: (input: { name: string; color?: string; category: ProjectCategory }) =>
      req<ProjectStatus>('/api/v1/project-statuses', { method: 'POST', body: body(input) }),
    update: (id: string, patch: { name?: string; color?: string; category?: ProjectCategory; position?: number }) =>
      req<ProjectStatus>(`/api/v1/project-statuses/${id}`, { method: 'PATCH', body: body(patch) }),
    delete: (id: string) => req<{ status: string; replacement: string }>(`/api/v1/project-statuses/${id}`, { method: 'DELETE' }),
    reorder: (ids: string[]) =>
      req<{ status: string }>('/api/v1/project-statuses/reorder', { method: 'POST', body: body({ ids }) }),
  },

  tags: {
    list: () => req<TagDefinition[]>('/api/v1/tags'),
    create: (name: string, color?: string) =>
      req<TagDefinition>('/api/v1/tags', { method: 'POST', body: body({ name, color }) }),
    update: (id: string, color: string) =>
      req<TagDefinition>(`/api/v1/tags/${id}`, { method: 'PATCH', body: body({ color }) }),
    delete: (id: string) => req<void>(`/api/v1/tags/${id}`, { method: 'DELETE' }),
  },

  recurring: {
    list: () => req<Task[]>('/api/v1/tasks/recurring'),
    delete: (id: string) => req<void>(`/api/v1/tasks/${id}`, { method: 'DELETE' }),
  },

  weeks: {
    getReview:    (weekStart: string) => req<WeekReview>(`/api/v1/weeks/${weekStart}/review`),
    listReviews:  (limit?: number) =>
      req<WeekReview[]>(`/api/v1/weeks/reviews${limit ? `?limit=${limit}` : ''}`),
    upsertReview: (weekStart: string, data: { wins: string | null; challenges: string | null; next_focus: string | null }) =>
      req<WeekReview>(`/api/v1/weeks/${weekStart}/review`, { method: 'PUT', body: body(data) }),
  },

  ical: {
    listSubscriptions: () => req<import('./types').ICalSubscription[]>('/api/v1/ical/subscriptions'),
    createSubscription: (data: { name: string; url: string; color?: string }) =>
      req<import('./types').ICalSubscription>('/api/v1/ical/subscriptions', { method: 'POST', body: body(data) }),
    deleteSubscription: (id: string) =>
      req<void>(`/api/v1/ical/subscriptions/${id}`, { method: 'DELETE' }),
    syncSubscription: (id: string) =>
      req<{ status: string }>(`/api/v1/ical/subscriptions/${id}/sync`, { method: 'POST' }),
    listEvents: (date: string) =>
      req<import('./types').ICalEvent[]>(`/api/v1/ical/events?date=${date}`),
  },

  integrations: {
    jira: {
      get: () => req<JiraIntegrationConfig>('/api/v1/integrations/jira'),
      save: (cfg: { host: string; email: string; api_token: string; jql?: string }) =>
        req<JiraIntegrationConfig>('/api/v1/integrations/jira', { method: 'PUT', body: body(cfg) }),
      test: () => req<{ status: string }>('/api/v1/integrations/jira/test', { method: 'POST' }),
      sync: () => req<SyncResult>('/api/v1/integrations/jira/sync', { method: 'POST' }),
      delete: () => req<void>('/api/v1/integrations/jira', { method: 'DELETE' }),
      getStatuses: () =>
        req<{ id: string; name: string; statusCategory: { key: string } }[]>(
          '/api/v1/integrations/jira/statuses'),
      getIssue: (key: string) =>
        req<any>(`/api/v1/integrations/jira/issues/${key}`),
      getTransitions: (key: string) =>
        req<{ id: string; name: string; to: { statusCategory: { key: string } } }[]>(
          `/api/v1/integrations/jira/issues/${key}/transitions`),
      transition: (key: string, transitionId: string) =>
        req<void>(`/api/v1/integrations/jira/issues/${key}/transition`,
          { method: 'POST', body: body({ transition_id: transitionId }) }),
    },
    gmail: {
      get: () => req<GmailIntegrationConfig>('/api/v1/integrations/gmail'),
      authUrl: (withCalendar = false) =>
        `${getBaseUrl()}/api/v1/integrations/gmail/auth${withCalendar ? '?calendar=1' : ''}`,
      updateLabels: (labels: string[]) =>
        req<unknown>('/api/v1/integrations/gmail/labels', { method: 'PATCH', body: body({ labels }) }),
      sync: () => req<SyncResult>('/api/v1/integrations/gmail/sync', { method: 'POST' }),
      delete: () => req<void>('/api/v1/integrations/gmail', { method: 'DELETE' }),
    },

    // The model behind every AI feature: a local Ollama host (nothing leaves the
    // server) or a Tailscale Aperture gateway (any model it serves).
    aiTitle: {
      get: () =>
        req<AiTitleConfig>('/api/v1/integrations/ai-title'),
      save: (cfg: {
        enabled: boolean; base_url: string; model: string;
        provider: AiProvider; gateway_url: string; gateway_model: string;
      }) =>
        req<AiTitleConfig>('/api/v1/integrations/ai-title', { method: 'PUT', body: body(cfg) }),
      test: (base_url: string) =>
        req<{ reachable: boolean; models: AiModel[]; error?: string }>(
          '/api/v1/integrations/ai-title/test', { method: 'POST', body: body({ base_url }) }),
      // Send one tiny prompt to the saved model, end to end, to prove it's usable.
      // (An Aperture gateway is connected by saving its URL; the reply lists
      // its models fresh.)
      try: () =>
        req<{ ok: boolean; reply?: string; ms?: number; error?: string }>(
          '/api/v1/integrations/ai-title/try', { method: 'POST' }),
      // Start (or no-op if already running) a background model download.
      pull: (model: string, base_url: string) =>
        req<AiPullState>('/api/v1/integrations/ai-title/pull', { method: 'POST', body: body({ model, base_url }) }),
      // Poll the progress of a model download.
      pullStatus: (model: string) =>
        req<AiPullState>(`/api/v1/integrations/ai-title/pull?model=${encodeURIComponent(model)}`),
      // Delete a downloaded model from the Ollama host.
      remove: (model: string, base_url: string) =>
        req<AiTitleConfig>('/api/v1/integrations/ai-title/remove', { method: 'POST', body: body({ model, base_url }) }),
    },

    calendar: {
      get: () => req<{ connected: boolean; email?: string; calendar_ids?: string[]; last_synced_at?: string }>('/api/v1/integrations/calendar'),
      toggle: (enabled: boolean, calendarIds?: string[]) =>
        req<{ enabled: boolean }>('/api/v1/integrations/calendar', {
          method: 'PATCH', body: body({ enabled, calendar_ids: calendarIds }),
        }),
      sync: (date?: string) =>
        req<SyncResult>(`/api/v1/integrations/calendar/sync${date ? `?date=${date}` : ''}`, { method: 'POST' }),
    },

    fastmail: {
      get: () => req<{ connected: boolean; email?: string; last_synced_at?: string }>('/api/v1/integrations/fastmail'),
      save: (email: string, app_password: string) =>
        req<unknown>('/api/v1/integrations/fastmail', { method: 'PUT', body: body({ email, app_password }) }),
      sync: () => req<SyncResult>('/api/v1/integrations/fastmail/sync', { method: 'POST' }),
      delete: () => req<void>('/api/v1/integrations/fastmail', { method: 'DELETE' }),
      emails: () => req<FastmailEmail[]>('/api/v1/integrations/fastmail/emails'),
      archivedEmails: () => req<FastmailEmail[]>('/api/v1/integrations/fastmail/emails/archived'),
      toTask: (id: string, subject: string, plannedDate?: string) =>
        req<Task>(`/api/v1/integrations/fastmail/emails/${id}/to-task`, { method: 'POST', body: body({ subject, planned_date: plannedDate }) }),
      archive: (id: string) =>
        req<void>(`/api/v1/integrations/fastmail/emails/${id}/archive`, { method: 'POST' }),
      unarchive: (id: string) =>
        req<void>(`/api/v1/integrations/fastmail/emails/${id}/unarchive`, { method: 'POST' }),
      calendar: {
        get: () => req<{ connected: boolean; enabled: boolean; last_synced_at?: string | null }>('/api/v1/integrations/fastmail/calendar'),
        toggle: (enabled: boolean) =>
          req<{ enabled: boolean }>('/api/v1/integrations/fastmail/calendar', { method: 'PATCH', body: body({ enabled }) }),
        sync: () => req<{ synced: number; from: string; to: string }>('/api/v1/integrations/fastmail/calendar/sync', { method: 'POST' }),
        list: () => req<{ name: string; color?: string }[]>('/api/v1/integrations/fastmail/calendar/list'),
      },
    },

    caldav: {
      get: () => req<{
        connected: boolean; enabled?: boolean;
        calendar_href?: string; calendar_name?: string; last_synced_at?: string | null;
      }>('/api/v1/integrations/caldav'),
      calendars: () =>
        req<{ href: string; name: string; color?: string }[]>('/api/v1/integrations/caldav/calendars'),
      select: (calendar_href: string, calendar_name: string) =>
        req<{ enabled: boolean; calendar_href: string; calendar_name: string }>(
          '/api/v1/integrations/caldav', { method: 'PUT', body: body({ calendar_href, calendar_name }) }),
      toggle: (enabled: boolean) =>
        req<{ enabled: boolean }>('/api/v1/integrations/caldav', { method: 'PATCH', body: body({ enabled }) }),
      sync: () => req<{ synced: number }>('/api/v1/integrations/caldav/sync', { method: 'POST' }),
    },

    taskInbox: {
      get: () => req<{
        connected: boolean; email?: string; inbox_address?: string;
        allowed_senders?: string[]; last_synced_at?: string;
      }>('/api/v1/integrations/task-inbox'),
      save: (email: string, app_password: string, inbox_address: string) =>
        req<{ connected: boolean; email: string; inbox_address: string; allowed_senders: string[] }>(
          '/api/v1/integrations/task-inbox', { method: 'PUT', body: body({ email, app_password, inbox_address }) }),
      setSenders: (allowed_senders: string[]) =>
        req<{ allowed_senders: string[] }>('/api/v1/integrations/task-inbox/senders', {
          method: 'PATCH', body: body({ allowed_senders }) }),
      sync: () => req<SyncResult>('/api/v1/integrations/task-inbox/sync', { method: 'POST' }),
      delete: () => req<void>('/api/v1/integrations/task-inbox', { method: 'DELETE' }),
    },

    emailForward: {
      get: () => req<{
        smtp_enabled: boolean; smtp_address: string; smtp_port: string;
        webhook_enabled: boolean; webhook_url: string;
      }>('/api/v1/integrations/email-forward'),
    },
  },
};

// Offline-first resolver.
//
// On any platform with a local SQLite DB (Tauri desktop OR Capacitor Android)
// the *syncable core* — tasks, objectives, plans, tags, week reviews, recurring,
// pomodoros, setup — always reads/writes the local DB, so the app works fully
// offline and on a foreign tailnet. Mutations queue in sync_log and are replayed
// by the sync engine ($lib/sync.svelte) when the server is reachable again.
//
// Server-only features (auth session, attachments, backups, devices, iCal,
// third-party integrations) are NOT offline-capable, so they pass through to the
// HTTP API when a server URL is configured. They simply error while offline,
// which the UI already tolerates.
import { localApi } from './tauri/local-api';
import { hasLocalDb } from './tauri/bridge';

// Namespaces served from the local DB when one exists.
const LOCAL_CORE = ['setup', 'tasks', 'objectives', 'plans', 'pomodoros', 'tags', 'recurring', 'weeks', 'lists', 'projects', 'projectStatuses'] as const;

let _api: typeof httpApi | null = null;
export function resetApiResolver() {
  _api = null;
}
function resolveApi(): typeof httpApi {
  if (_api) return _api;

  let base: typeof httpApi;
  if (hasLocalDb()) {
    // Hybrid: local core overlaid on the HTTP API (which still serves
    // server-only namespaces when a server URL is set).
    const composite = { ...httpApi } as Record<string, unknown>;
    const local = localApi as unknown as Record<string, unknown>;
    for (const ns of LOCAL_CORE) composite[ns] = local[ns];
    base = composite as unknown as typeof httpApi;
  } else {
    base = httpApi;
  }

  // Single choke point for completion time-capture: api.tasks.update is only
  // ever called by user actions (sync/remote changes take a different path), so
  // wrapping it here catches every "mark done" surface without touching all 20+
  // call sites. We prompt only when a task is completed WITHOUT tracked time —
  // the focus-timer flow includes time_actual_minutes, so it's never double-asked.
  const origUpdate = base.tasks.update;
  _api = {
    ...base,
    tasks: {
      ...base.tasks,
      update: async (id: string, patch: UpdateTaskInput) => {
        const res = await origUpdate(id, patch);
        const p = patch as Record<string, unknown>;
        if (p.status === 'done' && p.time_actual_minutes == null) {
          import('$lib/stores/timeCapture.svelte')
            .then((m) => m.timeCapture.maybePrompt(res))
            .catch(() => {});
        }
        return res;
      },
    },
  } as typeof httpApi;
  return _api;
}

export const api = new Proxy({} as typeof httpApi, {
  get(_target, prop) {
    return (resolveApi() as Record<string | symbol, unknown>)[prop];
  },
});

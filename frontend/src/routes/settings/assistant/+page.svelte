<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '$lib/api';
  import type { McpSettings, McpToken } from '$lib/api';

  // AI assistant: Sempa's built-in MCP server, which lets Claude (or any MCP
  // client) read and manage this account's tasks. The on/off switch and what
  // the assistant may change are instance-wide (admin only); each member mints
  // their own tokens. The endpoint only answers devices on the tailnet.

  let settings = $state<McpSettings | null>(null);
  let tokens = $state<McpToken[]>([]);
  let isAdmin = $state(false);
  let unavailable = $state(false); // no server (local-only) or an older server
  let saving = $state(false);
  let error = $state('');

  let newName = $state('');
  let creating = $state(false);
  let fresh = $state<{ name: string; token: string } | null>(null);
  let copied = $state('');

  onMount(async () => {
    try {
      const [s, me] = await Promise.all([api.mcp.getSettings(), api.auth.me().catch(() => null)]);
      settings = s;
      // Auth off = single-user instance, where everyone is effectively admin.
      isAdmin = !!me?.is_admin || me?.auth_enabled === false;
      tokens = await api.mcp.listTokens();
    } catch {
      unavailable = true;
    }
  });

  async function save(patch: Partial<Pick<McpSettings, 'enabled' | 'allow_writes' | 'allow_deletes'>>) {
    if (!settings || !isAdmin) return;
    saving = true; error = '';
    const next = {
      enabled: settings.enabled, allow_writes: settings.allow_writes, allow_deletes: settings.allow_deletes,
      ...patch,
    };
    if (!next.allow_writes) next.allow_deletes = false;
    try { settings = await api.mcp.putSettings(next); }
    catch (e) { error = e instanceof Error ? e.message : 'Couldn’t save'; }
    finally { saving = false; }
  }

  async function createToken() {
    creating = true; error = '';
    try {
      const t = await api.mcp.createToken(newName.trim() || 'Claude');
      fresh = { name: t.name, token: t.token };
      newName = '';
      tokens = await api.mcp.listTokens();
    } catch (e) { error = e instanceof Error ? e.message : 'Couldn’t create a token'; }
    finally { creating = false; }
  }

  async function revoke(t: McpToken) {
    if (!confirm(`Revoke “${t.name}”? Any assistant using it loses access straight away.`)) return;
    try {
      await api.mcp.revokeToken(t.id);
      tokens = tokens.filter((x) => x.id !== t.id);
      if (fresh && t.prefix && fresh.token.startsWith(t.prefix)) fresh = null;
    } catch (e) { error = e instanceof Error ? e.message : 'Couldn’t revoke'; }
  }

  async function copy(text: string, key: string) {
    try { await navigator.clipboard.writeText(text); copied = key; setTimeout(() => { if (copied === key) copied = ''; }, 1800); }
    catch { /* clipboard blocked: the text is selectable */ }
  }

  // The token goes into the snippets only while it's on screen; otherwise a
  // placeholder the user swaps for theirs.
  const tokenText = $derived(fresh?.token ?? '<your token>');
  const endpoint = $derived(settings?.endpoint ?? '');
  const claudeCode = $derived(
    `claude mcp add --transport http sempa ${endpoint} --header "Authorization: Bearer ${tokenText}"`,
  );
  const claudeDesktop = $derived(JSON.stringify({
    mcpServers: {
      sempa: {
        command: 'npx',
        args: ['-y', 'mcp-remote', endpoint, '--header', 'Authorization:${SEMPA_AUTH}'],
        env: { SEMPA_AUTH: `Bearer ${tokenText}` },
      },
    },
  }, null, 2));

  function when(ts: string | null): string {
    if (!ts) return 'never used';
    const d = new Date(ts.replace(' ', 'T') + (ts.endsWith('Z') ? '' : 'Z'));
    return isNaN(d.getTime()) ? ts : d.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });
  }
</script>

<svelte:head><title>AI assistant — Sempa</title></svelte:head>

<div class="mx-auto flex h-full max-w-[640px] flex-col" style="padding-top: env(safe-area-inset-top, 0px);">
  <div class="px-5 pt-6 pb-2 sm:px-8 sm:pt-8">
    <a href="/settings/accounts?section=integrations" class="set-back">
      <svg class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24" aria-hidden="true">
        <path stroke-linecap="round" stroke-linejoin="round" d="m15 18-6-6 6-6"/>
      </svg>
      Settings
    </a>
    <h1 class="set-title type-page">AI assistant</h1>
    <p class="set-lede">
      Let Claude, or any assistant that speaks MCP, plan with you inside Sempa: daily briefings, weekly
      planning, project scoping, and turning what’s in your email, calendar and chats into tasks.
    </p>
  </div>

  <div class="flex-1 overflow-y-auto px-5 pt-4 pb-20 sm:px-8">
    {#if unavailable}
      <div class="set-group set-group-pad">
        <p class="set-desc" style="margin-top: 0;">
          The assistant runs on your Sempa server. Connect this app to a server (and update it to the latest
          version) to set it up.
        </p>
      </div>
    {:else if settings}
      <h2 class="set-heading">Access</h2>
      <div class="set-group">
        <div class="set-row">
          <span class="set-row-main">
            <span class="set-label block">Assistant access</span>
            <span class="set-desc block">
              Turns on the MCP endpoint. It only answers devices on your tailnet, and every assistant needs its own token.
            </span>
          </span>
          <button onclick={() => save({ enabled: !settings!.enabled })} disabled={!isAdmin || saving}
                  role="switch" aria-checked={settings.enabled} aria-label="Assistant access"
                  class="set-switch" data-on={settings.enabled}></button>
        </div>
        {#if settings.enabled}
          <div class="set-row">
            <span class="set-row-main">
              <span class="set-label block">Allow changes</span>
              <span class="set-desc block">
                Create and edit tasks, plans, objectives, projects and lists. Off means the assistant can only read.
              </span>
            </span>
            <button onclick={() => save({ allow_writes: !settings!.allow_writes })} disabled={!isAdmin || saving}
                    role="switch" aria-checked={settings.allow_writes} aria-label="Allow changes"
                    class="set-switch" data-on={settings.allow_writes}></button>
          </div>
          {#if settings.allow_writes}
            <div class="set-row">
              <span class="set-row-main">
                <span class="set-label block">Allow deleting tasks</span>
                <span class="set-desc block">Otherwise the assistant can cancel a task but not delete it.</span>
              </span>
              <button onclick={() => save({ allow_deletes: !settings!.allow_deletes })} disabled={!isAdmin || saving}
                      role="switch" aria-checked={settings.allow_deletes} aria-label="Allow deleting tasks"
                      class="set-switch" data-on={settings.allow_deletes}></button>
            </div>
          {/if}
        {/if}
      </div>
      {#if !isAdmin}
        <p class="set-meta mt-2 px-1">Only an admin can change these. Your tokens below are yours to manage.</p>
      {/if}
      {#if error}<p class="set-error mt-2 px-1">{error}</p>{/if}

      {#if settings.enabled}
        {#if !settings.on_tailnet}
          <div class="set-banner-error mt-4">
            This device isn’t reaching Sempa over your tailnet right now, so an assistant running here couldn’t connect.
            Turn on Tailscale and use your <code>.ts.net</code> address.
          </div>
        {/if}

        <h2 class="set-heading">Your tokens</h2>
        <div class="set-group">
          <div class="set-block">
            <p class="set-desc" style="margin-top: 0;">
              A token lets an assistant act as you, on your tasks only. Make one per app so you can revoke them separately.
            </p>
            <div class="mt-3 flex gap-2">
              <input bind:value={newName} placeholder="Name, e.g. Claude Desktop" maxlength="80"
                     onkeydown={(e) => e.key === 'Enter' && createToken()}
                     class="set-input min-w-0 flex-1" />
              <button onclick={createToken} disabled={creating} class="btn-primary set-btn">
                {creating ? '…' : 'Create'}
              </button>
            </div>
          </div>
          {#if fresh}
            <div class="set-block" style="background: var(--sempa-fill);">
              <p class="set-label">“{fresh.name}” token</p>
              <p class="set-desc">Copy it now. Sempa only keeps a fingerprint and can’t show it again.</p>
              <div class="mt-2 flex gap-2">
                <input readonly value={fresh.token} class="set-input set-input-mono min-w-0 flex-1"
                       onfocus={(e) => (e.target as HTMLInputElement).select()} />
                <button onclick={() => copy(fresh!.token, 'token')} class="set-btn set-btn-quiet">
                  {copied === 'token' ? 'Copied' : 'Copy'}
                </button>
              </div>
            </div>
          {/if}
          {#each tokens as t (t.id)}
            <div class="set-row set-row-compact">
              <div class="set-row-main">
                <p class="set-label truncate">{t.name}</p>
                <p class="set-desc"><span class="font-mono">{t.prefix}…</span> · created {when(t.created_at)} · {t.last_used_at ? 'last used ' + when(t.last_used_at) : 'never used'}</p>
              </div>
              <button onclick={() => revoke(t)} class="set-danger set-btn-sm">Revoke</button>
            </div>
          {/each}
        </div>

        <h2 class="set-heading">Connect an assistant</h2>
        <div class="set-group">
          <div class="set-block">
            <p class="set-field-label">Server URL</p>
            <div class="flex gap-2">
              <input readonly value={endpoint} class="set-input set-input-mono min-w-0 flex-1"
                     onfocus={(e) => (e.target as HTMLInputElement).select()} />
              <button onclick={() => copy(endpoint, 'url')} class="set-btn set-btn-quiet">
                {copied === 'url' ? 'Copied' : 'Copy'}
              </button>
            </div>
            <p class="set-desc">Send the token as <span class="font-mono">Authorization: Bearer …</span></p>
          </div>

          <div class="set-block">
            <div class="flex items-center justify-between gap-2">
              <p class="set-label">Claude Code</p>
              <button onclick={() => copy(claudeCode, 'code')} class="set-btn-sm set-btn-quiet">
                {copied === 'code' ? 'Copied' : 'Copy'}
              </button>
            </div>
            <pre class="snippet">{claudeCode}</pre>
          </div>

          <div class="set-block">
            <div class="flex items-center justify-between gap-2">
              <p class="set-label">Claude Desktop</p>
              <button onclick={() => copy(claudeDesktop, 'desktop')} class="set-btn-sm set-btn-quiet">
                {copied === 'desktop' ? 'Copied' : 'Copy'}
              </button>
            </div>
            <p class="set-desc">Add to <span class="font-mono">claude_desktop_config.json</span> (Settings → Developer → Edit config), then restart Claude. Needs Node.js.</p>
            <pre class="snippet">{claudeDesktop}</pre>
          </div>

          <div class="set-block">
            <p class="set-desc" style="margin-top: 0;">
              Claude on the web and on phones connects to custom connectors from Anthropic’s cloud, which can’t reach a
              tailnet-only server. Use Claude Desktop or Claude Code on a device that’s on your tailnet.
            </p>
            <p class="set-desc">
              Once connected, try the built-in prompts: <em>daily overview</em>, <em>weekly planning</em>,
              <em>scope a project</em>, <em>suggest tasks</em> and <em>daily shutdown</em>.
            </p>
          </div>
        </div>
      {/if}
    {/if}
  </div>
</div>

<style>
  .snippet {
    margin-top: 8px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--sempa-fill);
    color: var(--sempa-text);
    font-family: 'JetBrains Mono', ui-monospace, monospace;
    font-size: 11.5px;
    line-height: 1.5;
    white-space: pre-wrap;
    word-break: break-all;
    user-select: all;
  }
</style>

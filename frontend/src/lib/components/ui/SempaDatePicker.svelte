<script lang="ts">
  /**
   * SempaDatePicker — a fully custom, Sempa-styled calendar picker.
   *
   * Native <input type="date"> renders an off-brand Android/OS picker, so we
   * replace it with this component. The trigger shows a formatted date (or a
   * placeholder); clicking it opens a calendar dropdown. No native date input
   * is rendered anywhere in the DOM.
   *
   * Value is a `YYYY-MM-DD` string (bindable). Emits `onchange(value)` too.
   */
  import { Calendar, ChevronLeft, ChevronRight, X } from 'lucide-svelte';

  let {
    value = $bindable(''),
    disabled = false,
    id,
    placeholder = 'No date',
    onchange,
  }: {
    value?: string;
    disabled?: boolean;
    id?: string;
    placeholder?: string;
    onchange?: (value: string) => void;
  } = $props();

  let open = $state(false);
  let rootEl = $state<HTMLElement | undefined>();

  // Monday-first, matching the app's weekStart() convention everywhere else.
  const DOW = ['M', 'T', 'W', 'T', 'F', 'S', 'S'];

  function pad(n: number): string {
    return n < 10 ? `0${n}` : String(n);
  }
  function toYmd(y: number, m: number, d: number): string {
    return `${y}-${pad(m + 1)}-${pad(d)}`;
  }
  function todayYmd(): string {
    const n = new Date();
    return toYmd(n.getFullYear(), n.getMonth(), n.getDate());
  }

  // Date currently shown in the picker (defaults to value, else today)
  let viewYear = $state(0);
  let viewMonth = $state(0);

  function syncView() {
    const base = value || todayYmd();
    const [y, m] = base.split('-').map(Number);
    viewYear = y;
    viewMonth = m - 1;
  }

  function formatTrigger(v: string): string {
    if (!v) return placeholder;
    const [y, m, d] = v.split('-').map(Number);
    const date = new Date(y, m - 1, d);
    return date.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' });
  }

  const hasValue = $derived(!!value);
  const today = todayYmd();

  const monthLabel = $derived(
    new Date(viewYear, viewMonth, 1).toLocaleDateString('en-US', { month: 'long', year: 'numeric' })
  );

  // Calendar grid cells: leading blanks + day numbers
  const cells = $derived.by(() => {
    // getDay() is 0=Sun…6=Sat; shift to Monday-first (Mon=0…Sun=6).
    const firstDow = (new Date(viewYear, viewMonth, 1).getDay() + 6) % 7;
    const daysInMonth = new Date(viewYear, viewMonth + 1, 0).getDate();
    const out: (number | null)[] = [];
    for (let i = 0; i < firstDow; i++) out.push(null);
    for (let d = 1; d <= daysInMonth; d++) out.push(d);
    return out;
  });

  // The menu is wider than a narrow trigger. Opening it left-aligned from a
  // picker near the right edge (the project page's Target date) ran it off the
  // screen, so open it right-aligned when there isn't room to the right.
  let alignRight = $state(false);
  const MENU_W = 272; // 17rem

  // Right edge of the visible area: the window, or a nearer ancestor that clips
  // (a scrolling page body clips sideways too, since overflow-y implies x).
  function clipRight(): number {
    let right = window.innerWidth;
    for (let el = rootEl?.parentElement; el; el = el.parentElement) {
      const cs = getComputedStyle(el);
      if (cs.overflowX !== 'visible') right = Math.min(right, el.getBoundingClientRect().right);
    }
    return right;
  }

  function toggle() {
    if (disabled) return;
    if (!open) {
      syncView();
      const r = rootEl?.getBoundingClientRect();
      alignRight = !!r && r.left + MENU_W > clipRight() - 8 && r.right - MENU_W >= 8;
    }
    open = !open;
  }

  function selectDay(d: number) {
    value = toYmd(viewYear, viewMonth, d);
    onchange?.(value);
    open = false;
  }

  function selectToday() {
    value = today;
    onchange?.(value);
    open = false;
  }

  function clear(e: MouseEvent) {
    e.stopPropagation();
    value = '';
    onchange?.('');
  }

  function prevMonth() {
    if (viewMonth === 0) { viewMonth = 11; viewYear--; }
    else viewMonth--;
  }
  function nextMonth() {
    if (viewMonth === 11) { viewMonth = 0; viewYear++; }
    else viewMonth++;
  }

  $effect(() => {
    if (!open) return;
    function onKey(e: KeyboardEvent) { if (e.key === 'Escape') open = false; }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
</script>

<div bind:this={rootEl} style="position: relative;">
  <!-- Trigger -->
  <button
    {id}
    type="button"
    {disabled}
    onclick={toggle}
    aria-haspopup="dialog"
    aria-expanded={open}
    class="flex w-full items-center justify-between gap-2 rounded-lg px-3 py-2.5 text-sm outline-none transition-colors disabled:opacity-40 disabled:cursor-not-allowed"
    style="background: var(--sempa-fill); border: 1px solid {open ? 'var(--sempa-accent)' : 'transparent'};
           color: {hasValue ? 'var(--sempa-text)' : 'var(--sempa-text-dim)'};">
    <span class="flex min-w-0 items-center gap-2 truncate">
      <span class="shrink-0" style="color: {hasValue ? 'var(--sempa-accent)' : 'var(--sempa-text-dim)'};">
        <Calendar size={15} strokeWidth={2} />
      </span>
      <span class="truncate">{formatTrigger(value)}</span>
    </span>
    {#if hasValue && !disabled}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <span class="shrink-0 rounded p-0.5" style="color: var(--sempa-text-dim);"
            role="button" tabindex="-1" aria-label="Clear date"
            onclick={clear} onkeydown={() => {}}>
        <X size={14} strokeWidth={2} />
      </span>
    {/if}
  </button>

  {#if open}
    <!-- Backdrop -->
    <!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
    <div style="position: fixed; inset: 0; z-index: 59;" onclick={() => (open = false)}></div>

    <!-- Calendar dropdown -->
    <div class="sempa-date-menu" class:align-right={alignRight} role="dialog" aria-label="Choose date">
      <!-- Month nav -->
      <div class="flex items-center justify-between px-3 py-2">
        <button type="button" onclick={prevMonth} aria-label="Previous month"
                class="rounded-lg p-1.5 transition-colors" style="color: var(--sempa-text-soft);">
          <ChevronLeft size={16} strokeWidth={2} />
        </button>
        <span class="text-sm font-semibold" style="color: var(--sempa-text);">{monthLabel}</span>
        <button type="button" onclick={nextMonth} aria-label="Next month"
                class="rounded-lg p-1.5 transition-colors" style="color: var(--sempa-text-soft);">
          <ChevronRight size={16} strokeWidth={2} />
        </button>
      </div>

      <!-- Day-of-week header -->
      <div class="grid grid-cols-7 px-2 pb-1">
        {#each DOW as d}
          <div class="text-center text-[11px] font-medium" style="color: var(--sempa-text-dim);">{d}</div>
        {/each}
      </div>

      <!-- Day grid -->
      <div class="grid grid-cols-7 gap-0.5 px-2 pb-2">
        {#each cells as cell}
          {#if cell === null}
            <div class="h-8"></div>
          {:else}
            {@const ymd = toYmd(viewYear, viewMonth, cell)}
            {@const isSel = ymd === value}
            {@const isToday = ymd === today}
            <button type="button" onclick={() => selectDay(cell)}
                    class="sempa-date-day flex h-8 items-center justify-center rounded-full text-sm transition-colors"
                    style={isSel
                      ? 'background: var(--sempa-btn-bg); box-shadow: var(--sempa-shadow-accent); color: var(--sempa-btn-fg); font-weight: 600;'
                      : isToday
                        ? 'border: 1px solid var(--sempa-accent); color: var(--sempa-accent);'
                        : 'color: var(--sempa-text);'}>
              {cell}
            </button>
          {/if}
        {/each}
      </div>

      <!-- Footer: Today shortcut -->
      <div class="px-2 py-2" style="border-top: 1px solid var(--sempa-border);">
        <button type="button" onclick={selectToday}
                class="w-full rounded-lg py-1.5 text-xs font-medium transition-colors"
                style="color: var(--sempa-accent);">
          Today
        </button>
      </div>
    </div>
  {/if}
</div>

<style>
  .sempa-date-menu {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 60;
    width: 17rem;
    max-width: calc(100vw - 2rem);
    border-radius: 20px;
    background: var(--sempa-bg-panel);
    box-shadow: var(--sempa-shadow-2);
    animation: sempa-fade-in 140ms ease both;
  }
  .sempa-date-menu.align-right { left: auto; right: 0; }
  .sempa-date-day:hover {
    background: var(--sempa-fill);
  }
  @media (prefers-reduced-motion: reduce) {
    .sempa-date-menu { animation: none; }
  }
</style>

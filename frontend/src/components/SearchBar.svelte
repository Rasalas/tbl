<script>
  import { createEventDispatcher, tick } from 'svelte';

  export let csvData = [];
  export let filteredRowIndices = [];
  export let visibleColumnIndices = [];
  export let deletedRowIds = new Set();
  export let rowIds = [];
  export let visible = false;
  export let showReplace = false;

  const dispatch = createEventDispatcher();

  let searchTerm = '';
  let replaceTerm = '';
  let matches = [];
  let currentMatchIndex = -1;
  let searchInput;

  $: if (visible) {
    tick().then(() => { if (searchInput) searchInput.focus(); });
  }

  $: {
    if (visible && searchTerm.length > 0 && csvData.length > 0) {
      const found = [];
      const lower = searchTerm.toLowerCase();
      for (const r of filteredRowIndices) {
        if (!csvData[r] || deletedRowIds.has(rowIds[r])) continue;
        for (const c of visibleColumnIndices) {
          if (String(csvData[r][c] ?? '').toLowerCase().includes(lower)) {
            found.push({ row: r, col: c });
          }
        }
      }
      matches = found;
      if (matches.length > 0) {
        currentMatchIndex = Math.min(Math.max(currentMatchIndex, 0), matches.length - 1);
      } else {
        currentMatchIndex = -1;
      }
    } else {
      matches = [];
      currentMatchIndex = -1;
    }
    dispatch('matchesChanged', { matches, currentMatchIndex });
  }

  function nextMatch() {
    if (matches.length === 0) return;
    currentMatchIndex = (currentMatchIndex + 1) % matches.length;
    dispatch('matchesChanged', { matches, currentMatchIndex });
    navigateToMatch();
  }

  function prevMatch() {
    if (matches.length === 0) return;
    currentMatchIndex = (currentMatchIndex - 1 + matches.length) % matches.length;
    dispatch('matchesChanged', { matches, currentMatchIndex });
    navigateToMatch();
  }

  function navigateToMatch() {
    if (currentMatchIndex >= 0 && currentMatchIndex < matches.length) {
      dispatch('navigate', matches[currentMatchIndex]);
    }
  }

  function replaceOne() {
    if (currentMatchIndex < 0 || currentMatchIndex >= matches.length) return;
    const m = matches[currentMatchIndex];
    dispatch('replace', { row: m.row, col: m.col, oldValue: csvData[m.row][m.col], newValue: csvData[m.row][m.col].replace(new RegExp(escapeRegex(searchTerm), 'i'), () => replaceTerm) });
  }

  function replaceAll() {
    if (matches.length === 0) return;
    const replacements = matches.map(m => ({
      row: m.row,
      col: m.col,
      oldValue: csvData[m.row][m.col],
      newValue: csvData[m.row][m.col].replace(new RegExp(escapeRegex(searchTerm), 'gi'), () => replaceTerm)
    }));
    dispatch('replaceAll', replacements);
  }

  function escapeRegex(str) {
    return str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  }

  export function close() {
    searchTerm = '';
    replaceTerm = '';
    matches = [];
    currentMatchIndex = -1;
    dispatch('matchesChanged', { matches: [], currentMatchIndex: -1 });
    dispatch('close');
  }

  function handleKeyDown(event) {
    if (event.key === 'Escape') {
      event.preventDefault();
      close();
    } else if (event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault();
      nextMatch();
    } else if (event.key === 'Enter' && event.shiftKey) {
      event.preventDefault();
      prevMatch();
    }
  }
</script>

{#if visible}
  <div class="search-bar" role="search">
    <div class="search-row">
      <button
        class="search-chevron"
        class:search-chevron-open={showReplace}
        on:click={() => (showReplace = !showReplace)}
        title={showReplace ? 'Ersetzen ausblenden' : 'Ersetzen einblenden (⌘H)'}
        aria-label="Ersetzen umschalten"
      >›</button>
      <input
        class="search-input"
        type="text"
        placeholder="Suchen …"
        bind:value={searchTerm}
        bind:this={searchInput}
        on:keydown={handleKeyDown}
      />
      <span class="search-count">
        {#if searchTerm.length > 0}
          {matches.length > 0 ? `${currentMatchIndex + 1}/${matches.length}` : '0/0'}
        {/if}
      </span>
      <button class="search-nav" on:click={prevMatch} title="Vorheriger (⇧↵)" disabled={matches.length === 0}>▲</button>
      <button class="search-nav" on:click={nextMatch} title="Nächster (↵)" disabled={matches.length === 0}>▼</button>
    </div>
    {#if showReplace}
      <div class="search-row">
        <div class="search-chevron-spacer"></div>
        <input
          class="search-input"
          type="text"
          placeholder="Ersetzen …"
          bind:value={replaceTerm}
          on:keydown={(e) => { if (e.key === 'Escape') { e.preventDefault(); close(); } }}
        />
        <button class="search-action" on:click={replaceOne} disabled={matches.length === 0}>Ersetzen</button>
        <button class="search-action" on:click={replaceAll} disabled={matches.length === 0}>Alle</button>
      </div>
    {/if}
  </div>
{/if}

<style>
  .search-bar {
    position: fixed;
    bottom: 84px;
    left: 50%;
    transform: translateX(-50%);
    z-index: 250;
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-md);
    padding: 6px 8px;
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 320px;
    animation: search-in 120ms cubic-bezier(0.4, 0, 0.2, 1);
  }

  @keyframes search-in {
    from { opacity: 0; transform: translateX(-50%) translateY(6px); }
    to   { opacity: 1; transform: translateX(-50%) translateY(0); }
  }

  .search-row {
    display: flex;
    align-items: center;
    gap: 4px;
  }

  .search-chevron {
    appearance: none;
    border: none;
    background: none;
    color: var(--text-muted);
    cursor: pointer;
    font-size: 14px;
    line-height: 1;
    width: 18px;
    height: 18px;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--radius-sm);
    flex-shrink: 0;
    transform: rotate(0deg);
    transition: transform 120ms ease, color 80ms ease;
  }

  .search-chevron:hover {
    color: var(--text-primary);
    background: var(--bg-hover);
  }

  .search-chevron-open {
    transform: rotate(90deg);
  }

  .search-chevron-spacer {
    width: 18px;
    flex-shrink: 0;
  }

  .search-input {
    flex: 1 1 auto;
    padding: 5px 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-family: var(--font-mono);
    font-size: 12px;
    outline: none;
  }

  .search-input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent-glow);
  }

  .search-count {
    font-family: var(--font-mono);
    font-size: 11px;
    color: var(--text-muted);
    min-width: 40px;
    text-align: center;
    white-space: nowrap;
  }

  .search-nav,
  .search-action {
    appearance: none;
    border: none;
    background: none;
    color: var(--text-secondary);
    cursor: pointer;
    padding: 4px 6px;
    border-radius: var(--radius-sm);
    font-family: var(--font-ui);
    font-size: 11px;
    transition: background 60ms ease;
  }

  .search-nav:hover:not(:disabled),
  .search-action:hover:not(:disabled) {
    background: var(--accent-dim);
    color: var(--text-primary);
  }

  .search-nav:disabled,
  .search-action:disabled {
    opacity: 0.3;
    cursor: not-allowed;
  }

  .search-action {
    font-weight: 500;
    padding: 4px 8px;
  }
</style>

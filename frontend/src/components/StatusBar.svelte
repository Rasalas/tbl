<script>
  import { createEventDispatcher } from 'svelte';

  const dispatch = createEventDispatcher();

  export let statusMessage = 'Bereit';
  export let statusType = 'info';
  export let selectionLabel = '-';
  export let activeSheet = '';
  export let totalRows = 0;
  export let visibleRowsCount = 0;
  export let undoCount = 0;
  export let modifiedCount = 0;
  export let newCount = 0;
  export let deletedCount = 0;
  export let hasUnsavedChanges = false;
  export let hasExternalConflict = false;
  export let isReadOnly = false;
  export let datasetPartiallyLoaded = false;
  export let progressActive = false;
  export let progressLabel = '';
  export let progressDetail = '';
  export let progressPercent = 0;
  export let canCancelProgress = false;
  export let appVersion = '';
  export let isDevBuild = false;
  export let canOpenUpdates = false;
  export let updateAvailable = false;
  export let latestVersion = '';
</script>

<div class="statusbar" data-type={statusType} class:statusbar-unsaved={hasUnsavedChanges}>
  <div class="statusbar-left">
    <span class="status-dot" class:status-dot-unsaved={hasUnsavedChanges} aria-hidden="true"></span>
    <div class="status-copy">
      <span class="status-msg">{progressActive ? progressLabel : (statusMessage || 'Bereit')}</span>
      {#if progressActive}
        <div class="status-progress">
          <div class="status-progress-bar" style={`width:${progressPercent}%`}></div>
        </div>
      {/if}
      {#if progressActive && progressDetail}
        <span class="status-subtle">{progressDetail}</span>
      {/if}
    </div>
  </div>
  <div class="statusbar-right">
    {#if totalRows > 0}
      <span class="status-meta">
        {#if visibleRowsCount !== Math.max(totalRows - 1, 0)}
          {visibleRowsCount} / {Math.max(totalRows - 1, 0)} Zeilen
        {:else}
          {Math.max(totalRows - 1, 0)} Zeilen
        {/if}
      </span>
    {/if}
    {#if activeSheet}
      <span class="status-meta">Sheet: {activeSheet}</span>
    {/if}
    {#if isReadOnly}
      <span class="status-badge badge-readonly">nur lesen</span>
    {/if}
    {#if datasetPartiallyLoaded}
      <span class="status-badge badge-partial">teilweise geladen</span>
    {/if}
    {#if hasExternalConflict}
      <span class="status-badge badge-conflict">extern geändert</span>
    {/if}
    {#if progressActive && canCancelProgress}
      <button class="status-cancel" on:click={() => dispatch('cancelprogress')}>Abbrechen</button>
    {/if}
    {#if appVersion}
      <button
        class="status-version"
        class:status-version-dev={isDevBuild}
        class:status-version-update={updateAvailable}
        disabled={!canOpenUpdates}
        on:click={() => canOpenUpdates && dispatch('openupdates')}
      >
        {#if updateAvailable && latestVersion}
          {`Update ${latestVersion}`}
        {:else if isDevBuild}
          {`Build ${appVersion}`}
        {:else}
          {`Version ${appVersion}`}
        {/if}
      </button>
    {/if}
    <span class="status-cell">{selectionLabel}</span>
    {#if undoCount > 0}
      <span class="status-badge badge-undo">{undoCount} undo</span>
    {/if}
    {#if modifiedCount > 0}
      <span class="status-badge badge-modified">{modifiedCount} geändert</span>
    {/if}
    {#if newCount > 0}
      <span class="status-badge badge-new">{newCount} neu</span>
    {/if}
    {#if deletedCount > 0}
      <span class="status-badge badge-deleted">{deletedCount} gelöscht</span>
    {/if}
  </div>
</div>

<style>
  .statusbar {
    height: 28px;
    flex-shrink: 0;
    border-top: 1px solid var(--border);
    background: var(--bg-surface);
    color: var(--text-secondary);
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 0 10px;
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 500;
    gap: 12px;
    user-select: none;
  }

  .statusbar-left {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
  }

  .status-copy {
    display: flex;
    flex-direction: column;
    min-width: 0;
    gap: 2px;
  }

  .status-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--text-muted);
    flex-shrink: 0;
    transition: background var(--ease-normal);
  }

  .statusbar[data-type="info"] .status-dot {
    background: var(--status-info);
  }

  .statusbar[data-type="success"] .status-dot {
    background: var(--status-success);
  }

  .statusbar[data-type="error"] .status-dot {
    background: var(--status-error);
    box-shadow: 0 0 6px rgba(248, 113, 113, 0.4);
  }

  .status-dot-unsaved {
    background: var(--status-warning) !important;
    animation: dot-pulse 1.5s ease-in-out infinite;
  }

  @keyframes dot-pulse {
    0%, 100% { opacity: 0.5; transform: scale(0.85); }
    50% { opacity: 1; transform: scale(1.1); }
  }

  .status-msg {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: min(52vw, 480px);
    color: var(--text-secondary);
  }

  .status-subtle {
    color: var(--text-muted);
    font-family: var(--font-ui);
    font-size: 10px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .status-progress {
    width: min(28vw, 220px);
    height: 4px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.08);
    overflow: hidden;
  }

  .status-progress-bar {
    height: 100%;
    background: linear-gradient(90deg, var(--accent), var(--accent-strong));
    transition: width 120ms ease;
  }

  .statusbar-right {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .status-cell {
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
    font-family: var(--font-mono);
    font-size: 11px;
    letter-spacing: 0.01em;
  }

  .status-meta {
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
    font-family: var(--font-mono);
    font-size: 11px;
  }

  .status-badge {
    display: inline-flex;
    align-items: center;
    padding: 1px 7px;
    border-radius: 3px;
    font-size: 10px;
    font-weight: 600;
    letter-spacing: 0.02em;
    line-height: 1.6;
  }

  .badge-modified {
    background: rgba(251, 191, 36, 0.12);
    color: var(--status-warning);
  }

  .badge-new {
    background: rgba(74, 222, 128, 0.12);
    color: var(--status-success);
  }

  .badge-deleted {
    background: rgba(248, 113, 113, 0.12);
    color: var(--status-error);
  }

  .badge-undo {
    background: rgba(139, 92, 246, 0.12);
    color: var(--accent-strong);
  }

  .badge-conflict {
    background: rgba(248, 113, 113, 0.14);
    color: var(--status-error);
  }

  .badge-partial {
    background: rgba(96, 165, 250, 0.14);
    color: var(--accent-strong);
  }

  .badge-readonly {
    background: rgba(251, 191, 36, 0.14);
    color: var(--status-warning);
  }

  .status-cancel {
    appearance: none;
    border: 1px solid var(--border);
    border-radius: 999px;
    padding: 3px 8px;
    background: var(--bg-elevated);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 10px;
    cursor: pointer;
  }

  .status-version {
    appearance: none;
    border: 1px solid rgba(96, 165, 250, 0.3);
    border-radius: 999px;
    padding: 2px 8px;
    background: rgba(96, 165, 250, 0.12);
    color: var(--accent-strong);
    font-family: var(--font-mono);
    font-size: 10px;
    cursor: pointer;
    transition: background var(--ease-fast), border-color var(--ease-fast);
  }

  .status-version:hover:enabled {
    background: rgba(96, 165, 250, 0.18);
    border-color: rgba(96, 165, 250, 0.42);
  }

  .status-version:disabled {
    cursor: default;
    opacity: 0.85;
  }

  .status-version-dev {
    border-color: rgba(251, 191, 36, 0.28);
    background: rgba(251, 191, 36, 0.12);
    color: var(--status-warning);
  }

  .status-version-update {
    border-color: rgba(74, 222, 128, 0.3);
    background: rgba(74, 222, 128, 0.14);
    color: var(--status-success);
  }

  @media (max-width: 640px) {
    .status-progress,
    .status-subtle,
    .status-cancel {
      display: none;
    }
    .status-msg {
      max-width: 36vw;
    }
    .status-badge {
      display: none;
    }
  }
</style>

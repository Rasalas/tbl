<script>
  import { FolderOpen, Save, SaveAll, RefreshCw, Plus, Minus, Search, Undo2, Redo2 } from 'lucide-svelte';
  import { createEventDispatcher } from 'svelte';

  export let busy = false;
  export let canUndo = false;
  export let canRedo = false;
  export let canRemoveRow = false;
  export let canSaveAs = false;
  export let hasUnsavedChanges = false;
  export let isReadOnly = false;
  export let searchActive = false;
  export let saveFlash = false;

  const dispatch = createEventDispatcher();
</script>

<div class="floating-pill" inert={busy}>
  <button
    class="pill-btn"
    on:click={() => dispatch('open')}
    title="Datei öffnen (⌘O)"
    aria-label="Datei öffnen"
  >
    <FolderOpen size={15} strokeWidth={1.8} />
  </button>

  <button
    class="pill-btn"
    on:click={() => dispatch('saveAs')}
    title="Speichern unter (⌘⇧S)"
    aria-label="Speichern unter"
    disabled={!canSaveAs}
  >
    <SaveAll size={15} strokeWidth={1.8} />
  </button>

  <div class="pill-sep" aria-hidden="true"></div>

  <button
    class="pill-btn"
    class:pill-btn-active={hasUnsavedChanges}
    class:pill-btn-saved={saveFlash}
    on:click={() => dispatch('save')}
    title="Speichern (⌘S)"
    aria-label="Speichern"
    disabled={!canSaveAs || isReadOnly}
  >
    <Save size={15} strokeWidth={1.8} />
  </button>

  <button
    class="pill-btn"
    on:click={() => dispatch('reload')}
    title="Neu laden (⌘R)"
    aria-label="Neu laden"
  >
    <RefreshCw size={15} strokeWidth={1.8} />
  </button>

  <button
    class="pill-btn"
    on:click={() => dispatch('addRow')}
    title="Zeile hinzufügen"
    aria-label="Zeile hinzufügen"
    disabled={!canSaveAs || isReadOnly}
  >
    <Plus size={15} strokeWidth={1.8} />
  </button>

  <button
    class="pill-btn"
    on:click={() => dispatch('removeRow')}
    title="Zeile löschen (⌘⌫)"
    aria-label="Zeile löschen"
    disabled={!canRemoveRow || isReadOnly}
  >
    <Minus size={15} strokeWidth={1.8} />
  </button>

  <div class="pill-sep" aria-hidden="true"></div>

  <button
    class="pill-btn"
    class:pill-btn-toggled={searchActive}
    on:click={() => dispatch('search')}
    title="Suchen (⌘F)"
    aria-label="Suchen"
  >
    <Search size={15} strokeWidth={1.8} />
  </button>

  <div class="pill-sep" aria-hidden="true"></div>

  <button
    class="pill-btn"
    on:click={() => dispatch('undo')}
    title="Rückgängig (⌘Z)"
    aria-label="Rückgängig"
    disabled={!canUndo}
  >
    <Undo2 size={15} strokeWidth={1.8} />
  </button>

  <button
    class="pill-btn"
    on:click={() => dispatch('redo')}
    title="Wiederherstellen (⌘⇧Z)"
    aria-label="Wiederherstellen"
    disabled={!canRedo}
  >
    <Redo2 size={15} strokeWidth={1.8} />
  </button>
</div>

<style>
  .floating-pill {
    position: fixed;
    bottom: 40px;
    left: 50%;
    transform: translateX(-50%);
    z-index: 150;
    display: flex;
    align-items: center;
    gap: 2px;
    padding: 4px 6px;
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    border-radius: 100px;
    box-shadow: var(--shadow-md), 0 0 0 1px rgba(0, 0, 0, 0.2);
    user-select: none;
    animation: pill-in 200ms cubic-bezier(0.4, 0, 0.2, 1);
  }

  @keyframes pill-in {
    from { opacity: 0; transform: translateX(-50%) translateY(8px); }
    to   { opacity: 1; transform: translateX(-50%) translateY(0); }
  }

  .pill-btn {
    appearance: none;
    background: none;
    border: none;
    color: var(--text-secondary);
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    padding: 0;
    border-radius: 50%;
    transition: background 80ms ease, color 80ms ease;
  }

  .pill-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .pill-btn:active:not(:disabled) {
    background: var(--bg-active);
  }

  .pill-btn:disabled {
    opacity: 0.25;
    cursor: not-allowed;
  }

  .pill-btn-active {
    color: var(--status-warning);
  }

  .pill-btn-active:hover:not(:disabled) {
    color: var(--status-warning);
    background: rgba(251, 191, 36, 0.1);
  }

  .pill-btn-saved {
    color: var(--status-success) !important;
    animation: save-flash 600ms ease;
  }

  @keyframes save-flash {
    0%   { background: rgba(74, 222, 128, 0.3); }
    100% { background: transparent; }
  }

  .pill-btn-toggled {
    color: var(--accent-strong);
    background: var(--accent-dim);
  }

  .pill-sep {
    width: 1px;
    height: 16px;
    background: var(--border);
    margin: 0 2px;
    flex-shrink: 0;
  }
</style>

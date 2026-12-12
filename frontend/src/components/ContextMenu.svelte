<script>
  import { onMount, onDestroy, createEventDispatcher, tick } from 'svelte';

  export let items = [];
  export let x = 0;
  export let y = 0;
  export let visible = false;

  const dispatch = createEventDispatcher();
  let menuEl;

  $: if (visible && menuEl) {
    tick().then(clampPosition);
  }

  function clampPosition() {
    if (!menuEl) return;
    const rect = menuEl.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    if (rect.right > vw) x = Math.max(4, vw - rect.width - 4);
    if (rect.bottom > vh) y = Math.max(4, vh - rect.height - 4);
  }

  function handleSelect(item) {
    if (item.disabled) return;
    dispatch('select', item);
    close();
  }

  function close() {
    dispatch('close');
  }

  function handleKeyDown(event) {
    if (!visible) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      close();
    }
  }

  function handleOutsideClick(event) {
    if (!visible) return;
    if (menuEl && !menuEl.contains(event.target)) {
      close();
    }
  }

  onMount(() => {
    window.addEventListener('keydown', handleKeyDown, true);
    window.addEventListener('mousedown', handleOutsideClick, true);
  });

  onDestroy(() => {
    window.removeEventListener('keydown', handleKeyDown, true);
    window.removeEventListener('mousedown', handleOutsideClick, true);
  });
</script>

{#if visible}
  <div
    class="ctx-menu"
    bind:this={menuEl}
    style="left:{x}px;top:{y}px"
    role="menu"
  >
    {#each items as item}
      {#if item.separator}
        <div class="ctx-sep" role="separator"></div>
      {:else}
        <button
          class="ctx-item"
          class:ctx-disabled={item.disabled}
          role="menuitem"
          on:click={() => handleSelect(item)}
          disabled={item.disabled}
        >
          <span class="ctx-label">{item.label}</span>
          {#if item.shortcut}
            <span class="ctx-shortcut">{item.shortcut}</span>
          {/if}
        </button>
      {/if}
    {/each}
  </div>
{/if}

<style>
  .ctx-menu {
    position: fixed;
    z-index: 200;
    min-width: 200px;
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-md);
    padding: 4px 0;
    user-select: none;
    animation: ctx-in 100ms cubic-bezier(0.4, 0, 0.2, 1);
  }

  @keyframes ctx-in {
    from { opacity: 0; transform: scale(0.96); }
    to   { opacity: 1; transform: scale(1); }
  }

  .ctx-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: 6px 12px;
    border: none;
    background: none;
    color: var(--text-primary);
    font-family: var(--font-ui);
    font-size: 12px;
    cursor: pointer;
    text-align: left;
    gap: 16px;
    transition: background 60ms ease;
  }

  .ctx-item:hover:not(:disabled) {
    background: var(--accent-dim);
  }

  .ctx-disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }

  .ctx-label {
    flex: 1 1 auto;
    white-space: nowrap;
  }

  .ctx-shortcut {
    flex: 0 0 auto;
    color: var(--text-muted);
    font-size: 11px;
    font-family: var(--font-ui);
  }

  .ctx-sep {
    height: 1px;
    background: var(--border);
    margin: 4px 8px;
  }
</style>

<script lang="ts">
    import { tick } from 'svelte';
    import { galleryStore, type TypeFilter } from '#lib/stores/gallery.svelte.js';
    import { favorites, tags, collections as collectionsApi } from '#lib/api/client.js';
    import { collectionEvents } from '#lib/stores/collectionEvents.js';
    import { toastStore } from '#lib/stores/toast.svelte.js';
    import { tagClipboard } from '#lib/stores/tagClipboard.svelte.js';
    import TagPanel from '#lib/components/ui/TagPanel.svelte';
    import CollectionsPanel from '#lib/components/lightbox/CollectionsPanel.svelte';
    import MergeTagsModal from '#lib/components/gallery/MergeTagsModal.svelte';
    import { hiddenStore } from '#lib/stores/hidden.svelte.js';
    import { setHidden } from '#lib/utils/setHidden.js';

    /** When set, the toolbar is showing this collection's contents and offers direct removal. */
    let { collectionId }: { collectionId?: number } = $props();

    async function removeFromCollection() {
        if (collectionId === undefined) return;
        const paths = galleryStore.getSelectedItems().map((i) => i.path);
        if (!paths.length) return;
        try {
            await collectionsApi.removeItems(collectionId, paths);
            collectionEvents.emitRemoved(collectionId, paths);
            galleryStore.clearSelection();
        } catch {
            toastStore.error('Failed to remove from collection');
        }
    }

    const typeFilters: { value: TypeFilter; label: string }[] = [
        { value: 'all', label: 'All' },
        { value: 'folder', label: 'Folders' },
        { value: 'image', label: 'Images' },
        { value: 'video', label: 'Videos' },
        { value: 'playlist', label: 'Playlists' }
    ];

    let sortOpen = $state(false);
    let tagPanelOpen = $state(false);
    let collectionsPanelOpen = $state(false);
    let mergeTagsOpen = $state(false);
    let tagEditorRef = $state<{ focus: () => void } | undefined>(undefined);

    const selectedPaths = $derived(galleryStore.getSelectedItems().map((i) => i.path));
    const nonFolderCount = $derived(
        galleryStore.getSelectedItems().filter((i) => i.type !== 'folder').length
    );
    const hideable = $derived(galleryStore.getSelectedItems().filter((i) => !i.hidden));
    const unhideable = $derived(
        galleryStore.getSelectedItems().filter((i) => i.hidden && !i.hiddenInherited)
    );

    async function bulkSetHidden(items: typeof hideable, hide: boolean) {
        if (await setHidden(items, hide)) galleryStore.clearSelection();
    }

    const selectedTagItems = $derived(
        galleryStore.getSelectedItems().map((i) => ({ path: i.path, tags: i.tags ?? [] }))
    );

    const sortOptions = [
        { field: 'name' as const, order: 'asc' as const, label: 'Name (A–Z)' },
        { field: 'name' as const, order: 'desc' as const, label: 'Name (Z–A)' },
        { field: 'date' as const, order: 'desc' as const, label: 'Newest first' },
        { field: 'date' as const, order: 'asc' as const, label: 'Oldest first' },
        { field: 'size' as const, order: 'desc' as const, label: 'Largest first' },
        { field: 'size' as const, order: 'asc' as const, label: 'Smallest first' }
    ];

    const currentSortLabel = $derived(
        sortOptions.find((o) => o.field === galleryStore.sort && o.order === galleryStore.order)
            ?.label ?? 'Sort'
    );

    async function openTagModal() {
        tagPanelOpen = true;
        await tick();
        tagEditorRef?.focus();
    }

    function handleTagsApplied(updates: Record<string, string[]>) {
        for (const [path, newTags] of Object.entries(updates)) {
            galleryStore.updateItem(path, { tags: newTags });
        }
    }

    // Capture-phase listener fires before +page.svelte's bubble-phase svelte:window handler.
    // When a panel is open, we close it and stop propagation so the page doesn't also clear
    // the gallery selection. Reads happen at event time so $effect only runs once on mount.
    $effect(() => {
        function captureKeydown(e: KeyboardEvent) {
            if (e.key !== 'Escape' || !galleryStore.selectionMode) return;
            if (tagPanelOpen) {
                tagPanelOpen = false;
                e.stopImmediatePropagation();
            } else if (collectionsPanelOpen) {
                collectionsPanelOpen = false;
                e.stopImmediatePropagation();
            } else if (mergeTagsOpen) {
                mergeTagsOpen = false;
                e.stopImmediatePropagation();
            }
        }
        window.addEventListener('keydown', captureKeydown, true);
        return () => window.removeEventListener('keydown', captureKeydown, true);
    });

    function handleKeydown(e: KeyboardEvent) {
        if (!galleryStore.selectionMode) return;
        const target = e.target as HTMLElement;
        if (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
            return;
        if (e.key === 't' || e.key === 'T') {
            e.preventDefault();
            if (tagPanelOpen) tagPanelOpen = false;
            else openTagModal();
        }
    }

    async function bulkPasteTags() {
        const items = galleryStore.getSelectedItems();
        if (!items.length || !tagClipboard.hasContent) return;
        const clipboard = [...tagClipboard.tags];
        try {
            await tags.bulkAdd({ paths: items.map((i) => i.path), tags: clipboard });
        } catch {
            toastStore.error('Failed to paste tags');
            return;
        }
        for (const item of items) {
            galleryStore.updateItem(item.path, { tags: tagClipboard.merge(item.tags ?? []) });
        }
        toastStore.success(`Pasted tags to ${items.length} item(s)`);
    }

    async function bulkFavorite() {
        const items = galleryStore.getSelectedItems();
        if (!items.length) return;
        try {
            await favorites.bulkAdd(
                items.map((i) => ({ path: i.path, name: i.name, type: i.type }))
            );
            items.forEach((i) => {
                galleryStore.updateItem(i.path, { isFavorite: true });
                galleryStore.addFavorite(i);
            });
            toastStore.success(`Added ${items.length} item(s) to favorites`);
            galleryStore.clearSelection();
        } catch {
            toastStore.error('Failed to add favorites');
        }
    }

    async function bulkUnfavorite() {
        const items = galleryStore.getSelectedItems();
        if (!items.length) return;
        try {
            await favorites.bulkRemove(items.map((i) => i.path));
            items.forEach((i) => {
                galleryStore.updateItem(i.path, { isFavorite: false });
                galleryStore.removeFavorite(i.path);
            });
            toastStore.success(`Removed ${items.length} item(s) from favorites`);
            galleryStore.clearSelection();
        } catch {
            toastStore.error('Failed to remove favorites');
        }
    }
</script>

<div class="toolbar">
    {#if galleryStore.selectionMode}
        <!-- Selection mode toolbar -->
        <div class="selection-bar">
            <span class="sel-count">{galleryStore.selectedCount} selected</span>
            <div class="sel-actions">
                <button class="tb-btn" onclick={galleryStore.selectAll}>All</button>
                {#if collectionId !== undefined}
                    <button
                        class="tb-btn"
                        onclick={removeFromCollection}
                        aria-label="Remove from collection"
                    >
                        <svg
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="2"
                            aria-hidden="true"
                        >
                            <polyline points="3 6 5 6 21 6" />
                            <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
                        </svg>
                        Remove
                    </button>
                {/if}
                <button
                    class={['tb-btn', collectionsPanelOpen && 'active']}
                    onclick={() => (collectionsPanelOpen = !collectionsPanelOpen)}
                    aria-label="Add to collection"
                    aria-pressed={collectionsPanelOpen}
                >
                    <svg
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        aria-hidden="true"
                    >
                        <rect x="3" y="3" width="7" height="7" rx="1" />
                        <rect x="14" y="3" width="7" height="7" rx="1" />
                        <rect x="3" y="14" width="7" height="7" rx="1" />
                        <rect x="14" y="14" width="7" height="7" rx="1" />
                    </svg>
                    Collections
                </button>
                <button
                    class={['tb-btn', tagPanelOpen && 'active']}
                    onclick={() => {
                        if (tagPanelOpen) tagPanelOpen = false;
                        else openTagModal();
                    }}
                    aria-label="Tag selected"
                >
                    <svg
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        aria-hidden="true"
                    >
                        <path
                            d="M20.59 13.41l-7.17 7.17a2 2 0 0 1-2.83 0L2 12V2h10l8.59 8.59a2 2 0 0 1 0 2.82z"
                        />
                        <line x1="7" y1="7" x2="7.01" y2="7" />
                    </svg>
                    Tag
                </button>
                {#if tagClipboard.hasContent}
                    <button
                        class="tb-btn paste-btn"
                        onclick={bulkPasteTags}
                        aria-label="Paste tags to selected"
                        title="Paste {tagClipboard.tags.length} tag(s) to selected items"
                    >
                        <svg
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="2"
                            aria-hidden="true"
                        >
                            <path
                                d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"
                            />
                            <rect x="8" y="2" width="8" height="4" rx="1" />
                        </svg>
                        Paste Tags
                    </button>
                {/if}
                {#if nonFolderCount >= 2}
                    <button
                        class={['tb-btn', mergeTagsOpen && 'active']}
                        onclick={() => (mergeTagsOpen = !mergeTagsOpen)}
                        aria-label="Merge tags across selected items"
                        title="Merge tags across {nonFolderCount} items"
                    >
                        <svg
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="2"
                            aria-hidden="true"
                        >
                            <path d="M8 6l4-4 4 4" />
                            <path d="M12 2v10.3" />
                            <path d="M8 18l4 4 4-4" />
                            <path d="M12 21.7V11.7" />
                            <path d="M3 12h4" />
                            <path d="M17 12h4" />
                        </svg>
                        Merge Tags
                    </button>
                {/if}
                <button class="tb-btn" onclick={bulkFavorite} aria-label="Add to favorites">
                    <svg
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        aria-hidden="true"
                    >
                        <polygon
                            points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"
                        />
                    </svg>
                </button>
                <button class="tb-btn" onclick={bulkUnfavorite} aria-label="Remove from favorites">
                    <svg
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        aria-hidden="true"
                    >
                        <line x1="18" y1="6" x2="6" y2="18" />
                        <line x1="6" y1="6" x2="18" y2="18" />
                    </svg>
                </button>
                {#if collectionId === undefined}
                    {#if hideable.length}
                        <button
                            class="tb-btn"
                            onclick={() => bulkSetHidden(hideable, true)}
                            aria-label="Hide selected"
                        >
                            Hide
                        </button>
                    {/if}
                    {#if unhideable.length}
                        <button
                            class="tb-btn"
                            onclick={() => bulkSetHidden(unhideable, false)}
                            aria-label="Unhide selected"
                        >
                            Unhide
                        </button>
                    {/if}
                {/if}
                <button class="tb-btn cancel" onclick={galleryStore.clearSelection}>Cancel</button>
            </div>
        </div>
    {:else if collectionId === undefined}
        <!-- Default toolbar (hidden on a collection page: its manual order is the order,
             and the folder-oriented filter/sort controls would reload the last folder). -->
        <div class="default-bar">
            <!-- Type filter chips -->
            <div class="type-filters" role="group" aria-label="Filter by type">
                {#each typeFilters as f}
                    <button
                        class={['filter-chip', galleryStore.typeFilter === f.value && 'active']}
                        onclick={() => galleryStore.setTypeFilter(f.value)}
                        aria-pressed={galleryStore.typeFilter === f.value}
                    >
                        {f.label}
                    </button>
                {/each}
            </div>

            <div class="tb-right">
                {#if galleryStore.hasFolderSort}
                    <button
                        class="tb-btn reset-sort-btn"
                        onclick={() => galleryStore.resetFolderSort()}
                        title="Reset to default sort"
                        aria-label="Reset folder sort to default"
                    >
                        <svg
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="2"
                            aria-hidden="true"
                        >
                            <path d="M1 4v6h6" /><path d="M3.51 15a9 9 0 1 0 .49-3.14" />
                        </svg>
                        Default
                    </button>
                {/if}
                <button
                    class={['tb-btn', hiddenStore.show && 'active']}
                    onclick={hiddenStore.toggle}
                    aria-label="Show hidden items"
                    aria-pressed={hiddenStore.show}
                    title={hiddenStore.show ? 'Stop showing hidden items' : 'Show hidden items'}
                >
                    <svg
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        aria-hidden="true"
                    >
                        <path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7S1 12 1 12z" />
                        <circle cx="12" cy="12" r="3" />
                    </svg>
                </button>
                <!-- Sort dropdown -->
                <div class="sort-wrap">
                    <button
                        class="tb-btn sort-btn"
                        onclick={() => (sortOpen = !sortOpen)}
                        aria-expanded={sortOpen}
                        aria-haspopup="listbox"
                    >
                        <svg
                            viewBox="0 0 24 24"
                            fill="none"
                            stroke="currentColor"
                            stroke-width="2"
                            aria-hidden="true"
                        >
                            <line x1="3" y1="6" x2="21" y2="6" />
                            <line x1="3" y1="12" x2="15" y2="12" />
                            <line x1="3" y1="18" x2="9" y2="18" />
                        </svg>
                        {currentSortLabel}
                    </button>

                    {#if sortOpen}
                        <!-- svelte-ignore a11y_click_events_have_key_events -->
                        <!-- svelte-ignore a11y_no_static_element_interactions -->
                        <div class="sort-backdrop" onclick={() => (sortOpen = false)}></div>
                        <ul class="sort-menu" role="listbox" aria-label="Sort options">
                            {#each sortOptions as opt}
                                <li
                                    role="option"
                                    aria-selected={opt.field === galleryStore.sort &&
                                        opt.order === galleryStore.order}
                                >
                                    <button
                                        class={[
                                            'sort-option',
                                            opt.field === galleryStore.sort &&
                                                opt.order === galleryStore.order &&
                                                'active'
                                        ]}
                                        onclick={() => {
                                            galleryStore.setSort(opt.field, opt.order);
                                            sortOpen = false;
                                        }}
                                    >
                                        {opt.label}
                                    </button>
                                </li>
                            {/each}
                        </ul>
                    {/if}
                </div>
            </div>
        </div>
    {/if}
</div>

<svelte:window onkeydown={handleKeydown} />

{#if tagPanelOpen}
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="tag-modal-backdrop" onclick={() => (tagPanelOpen = false)}></div>
    <div class="tag-modal" role="dialog" aria-modal="true" aria-label="Tag selected items">
        <div class="tag-modal-header">
            <span class="tag-modal-title">Tags — {galleryStore.selectedCount} item(s)</span>
            <button
                class="tag-modal-close"
                onclick={() => (tagPanelOpen = false)}
                aria-label="Close"
            >
                <svg
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    aria-hidden="true"
                >
                    <line x1="18" y1="6" x2="6" y2="18" />
                    <line x1="6" y1="6" x2="18" y2="18" />
                </svg>
            </button>
        </div>
        <div class="tag-modal-body">
            <TagPanel
                bind:this={tagEditorRef}
                items={selectedTagItems}
                onapply={handleTagsApplied}
                onnavigate={() => {
                    tagPanelOpen = false;
                    galleryStore.clearSelection();
                }}
            />
        </div>
    </div>
{/if}

{#if collectionsPanelOpen && selectedPaths.length > 0}
    <CollectionsPanel itemPaths={selectedPaths} onclose={() => (collectionsPanelOpen = false)} />
{/if}

{#if mergeTagsOpen}
    <MergeTagsModal onclose={() => (mergeTagsOpen = false)} />
{/if}

<style>
    .toolbar {
        position: sticky;
        top: 0;
        z-index: 50;
        background: var(--color-bg);
        border-bottom: 1px solid var(--color-border);
    }

    .default-bar,
    .selection-bar {
        display: flex;
        align-items: center;
        padding: var(--spacing-2) var(--spacing-4);
        gap: var(--spacing-3);
        min-height: 44px;
        /* Drop the controls onto their own row rather than squeezing the chip
         * strip down to its min-content width (one chip per line). */
        flex-wrap: wrap;
    }

    .type-filters {
        display: flex;
        align-items: center;
        gap: var(--spacing-1);
        /* Single scrollable row — never a vertical stack. */
        flex-wrap: nowrap;
        overflow-x: auto;
        overflow-y: hidden;
        scrollbar-width: none;
        -webkit-overflow-scrolling: touch;
        flex: 1 1 180px;
        min-width: 0;
    }

    .type-filters::-webkit-scrollbar {
        display: none;
    }

    .filter-chip {
        background: none;
        border: 1px solid var(--color-border);
        border-radius: var(--radius-full);
        color: var(--color-text-muted);
        cursor: pointer;
        font-size: var(--text-xs);
        padding: 2px var(--spacing-2);
        transition:
            color var(--transition-fast),
            background var(--transition-fast),
            border-color var(--transition-fast);
        white-space: nowrap;
    }

    .filter-chip:hover {
        color: var(--color-text);
        background: var(--color-surface-2);
    }

    .filter-chip.active {
        background: color-mix(in srgb, var(--color-primary) 15%, transparent);
        border-color: var(--color-primary);
        color: var(--color-primary);
        font-weight: 500;
    }

    .sel-count {
        color: var(--color-text);
        font-weight: 500;
    }

    .tb-right,
    .sel-actions {
        display: flex;
        align-items: center;
        gap: var(--spacing-2);
    }

    .sel-actions {
        /* Seven-plus buttons don't fit on one line on a phone — wrap rather
         * than overflow the sticky bar. */
        flex-wrap: wrap;
        justify-content: flex-end;
        margin-left: auto;
    }

    .tb-right {
        flex: 0 0 auto;
        flex-wrap: wrap;
        justify-content: flex-end;
        margin-left: auto;
    }

    /* Touch devices: chips need a real tap target (the 11px/2px default is ~19px tall). */
    @media (pointer: coarse) {
        .filter-chip {
            min-height: 32px;
            padding-inline: var(--spacing-3);
        }
    }

    .tb-btn {
        display: flex;
        align-items: center;
        gap: var(--spacing-1);
        background: var(--color-surface-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius-md);
        color: var(--color-text);
        cursor: pointer;
        font-size: var(--text-sm);
        padding: var(--spacing-1) var(--spacing-3);
        height: 32px;
        transition: background var(--transition-fast);
        white-space: nowrap;
    }

    .tb-btn:hover {
        background: var(--color-surface-3);
    }

    .tb-btn svg {
        width: 15px;
        height: 15px;
    }

    .tb-btn.cancel {
        color: var(--color-text-muted);
    }

    .paste-btn {
        color: var(--color-primary);
        border-color: var(--color-primary);
        background: color-mix(in srgb, var(--color-primary) 10%, transparent);
    }

    .paste-btn:hover {
        background: color-mix(in srgb, var(--color-primary) 20%, transparent);
    }

    .tb-btn.active {
        background: color-mix(in srgb, var(--color-primary) 15%, transparent);
        border-color: var(--color-primary);
        color: var(--color-primary);
    }

    /* Bulk tag modal */
    .tag-modal-backdrop {
        position: fixed;
        inset: 0;
        z-index: 200;
        background: rgba(0, 0, 0, 0.5);
    }

    .tag-modal {
        position: fixed;
        top: 50%;
        left: 50%;
        transform: translate(-50%, -50%);
        z-index: 201;
        background: var(--color-surface);
        border: 1px solid var(--color-border);
        border-radius: var(--radius-lg);
        box-shadow: var(--shadow-lg);
        width: min(480px, calc(100vw - 32px));
        display: flex;
        flex-direction: column;
    }

    .tag-modal-header {
        display: flex;
        align-items: center;
        justify-content: space-between;
        padding: var(--spacing-3) var(--spacing-4);
        border-bottom: 1px solid var(--color-border);
    }

    .tag-modal-title {
        font-size: var(--text-sm);
        font-weight: 500;
        color: var(--color-text);
    }

    .tag-modal-close {
        display: flex;
        align-items: center;
        justify-content: center;
        background: none;
        border: none;
        cursor: pointer;
        color: var(--color-text-muted);
        padding: var(--spacing-1);
        border-radius: var(--radius-sm);
        transition: color var(--transition-fast);
    }

    .tag-modal-close:hover {
        color: var(--color-text);
    }

    .tag-modal-close svg {
        width: 16px;
        height: 16px;
    }

    .tag-modal-body {
        padding: var(--spacing-4);
    }

    /* Sort dropdown */
    .reset-sort-btn {
        color: var(--color-text-muted);
        border-style: dashed;
        font-size: var(--text-xs);
    }

    .reset-sort-btn svg {
        width: 13px;
        height: 13px;
    }

    .sort-wrap {
        position: relative;
    }

    .sort-backdrop {
        position: fixed;
        inset: 0;
        z-index: 90;
    }

    .sort-menu {
        position: absolute;
        top: calc(100% + 4px);
        /* Right-anchored: the button sits at the end of the toolbar, so a
         * left-anchored menu overflows the viewport and gets clipped by
         * .main-content's overflow-x: hidden. */
        right: 0;
        left: auto;
        z-index: 95;
        background: var(--color-surface);
        border: 1px solid var(--color-border);
        border-radius: var(--radius-lg);
        box-shadow: var(--shadow-md);
        list-style: none;
        min-width: 160px;
        max-width: calc(100vw - 2 * var(--spacing-4));
        max-height: 60vh;
        overflow-y: auto;
        overflow-x: hidden;
    }

    .sort-option {
        display: block;
        width: 100%;
        background: none;
        border: none;
        cursor: pointer;
        padding: var(--spacing-3) var(--spacing-4);
        font-size: var(--text-sm);
        color: var(--color-text);
        text-align: left;
        transition: background var(--transition-fast);
    }

    .sort-option:hover {
        background: var(--color-surface-2);
    }

    .sort-option.active {
        color: var(--color-primary);
        font-weight: 500;
    }
</style>

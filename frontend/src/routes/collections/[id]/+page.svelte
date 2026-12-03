<script lang="ts">
    import { onMount, onDestroy } from 'svelte';
    import { page } from '$app/state';
    import { goto } from '$app/navigation';
    import { collections as collectionsApi } from '#lib/api/client.js';
    import type { CollectionDetail, MediaFile } from '#lib/api/types.js';
    import Gallery from '#lib/components/gallery/Gallery.svelte';
    import GalleryToolbar from '#lib/components/gallery/GalleryToolbar.svelte';
    import { galleryStore } from '#lib/stores/gallery.svelte.js';
    import { collectionEvents } from '#lib/stores/collectionEvents.js';
    import { toastStore } from '#lib/stores/toast.svelte.js';

    const id = $derived(Number(page.params.id));
    let detail = $state<CollectionDetail | null>(null);
    let loading = $state(true);
    let error = $state('');

    // Rename state
    let renaming = $state(false);
    let renameValue = $state('');

    function startRename() {
        if (!detail) return;
        renameValue = detail.name;
        renaming = true;
    }

    async function submitRename() {
        const name = renameValue.trim();
        if (!name || !detail) return;
        try {
            await collectionsApi.rename(id, name);
            detail = { ...detail, name };
            renaming = false;
        } catch {
            toastStore.error('Failed to rename collection');
        }
    }

    let deleting = $state(false);

    async function deleteCollection() {
        if (!detail || deleting) return;
        if (!confirm(`Delete collection "${detail.name}"? The files themselves are not deleted.`))
            return;
        deleting = true;
        try {
            await collectionsApi.delete(id);
            await goto('/collections', { replaceState: true });
        } catch {
            toastStore.error('Failed to delete collection');
            deleting = false;
        }
    }

    // Keep galleryStore in sync so selectAll(), range select, getSelectedItems()
    // and GalleryToolbar bulk actions operate on this collection's items.
    $effect(() => {
        galleryStore.setItems(detail?.items ?? []);
    });

    const unsubscribeRemoved = collectionEvents.onRemoved((collectionId, paths) => {
        if (collectionId !== id || !detail) return;
        const gone = new Set(paths);
        const previous = detail.items;
        const items = previous.filter((i) => !gone.has(i.path));
        if (items.length === previous.length) return;
        detail = { ...detail, items, itemCount: items.length };
        const n = previous.length - items.length;
        toastStore.success(`Removed ${n} item${n === 1 ? '' : 's'} from collection`, {
            action: { label: 'Undo', onclick: () => undoRemoval(paths, previous) }
        });
    });

    /** Put removed items back, in the order they had before. */
    async function undoRemoval(paths: string[], previous: MediaFile[]) {
        try {
            await collectionsApi.addItems(id, paths);
            const fresh = await collectionsApi.get(id);
            detail = fresh;
            confirmedItems = fresh.items;
            const byPath = new Map(fresh.items.map((i) => [i.path, i]));
            const restored = previous.flatMap((i) => byPath.get(i.path) ?? []);
            const placed = new Set(restored.map((i) => i.path));
            applyOrder([...restored, ...fresh.items.filter((i) => !placed.has(i.path))]);
        } catch {
            toastStore.error('Failed to undo');
        }
    }

    onDestroy(() => {
        unsubscribeRemoved();
        galleryStore.clearSelection();
        galleryStore.setItems([]);
    });

    onMount(async () => {
        try {
            detail = await collectionsApi.get(id);
        } catch (e: unknown) {
            const msg = e instanceof Error ? e.message : String(e);
            error = msg || 'Failed to load album';
        } finally {
            loading = false;
        }
    });

    // ── Reordering ───────────────────────────────────────────────────────────
    // Items are dragged in the grid itself (see Gallery `reorderable`). The new
    // order is applied immediately and saved in the background. Saves are
    // serialized and coalesced: while one is in flight, further changes just
    // mark the order dirty and the latest order is sent next. If a save fails,
    // the view goes back to the last order the server confirmed.
    let confirmedItems: MediaFile[] = [];
    let saveDirty = false;
    let saveRunning = false;

    $effect(() => {
        // Whenever the collection is (re)loaded or items are removed, that is the truth.
        if (!saveRunning && !saveDirty && detail) confirmedItems = detail.items;
    });

    async function flushOrder() {
        if (saveRunning) return;
        saveRunning = true;
        try {
            while (saveDirty && detail) {
                saveDirty = false;
                const snapshot = detail.items;
                try {
                    await collectionsApi.reorder(
                        id,
                        snapshot.map((i) => i.path)
                    );
                    confirmedItems = snapshot;
                } catch {
                    saveDirty = false;
                    toastStore.error('Failed to save order');
                    // Keep removals that happened meanwhile; only undo the ordering.
                    const present = new Set(detail.items.map((i) => i.path));
                    detail = {
                        ...detail,
                        items: confirmedItems.filter((i) => present.has(i.path))
                    };
                    break;
                }
            }
        } finally {
            saveRunning = false;
        }
    }

    function applyOrder(items: MediaFile[]) {
        if (!detail) return;
        detail = { ...detail, items };
        saveDirty = true;
        void flushOrder();
    }

    function handleReorder(from: number, to: number) {
        if (!detail) return;
        const items = [...detail.items];
        const [moved] = items.splice(from, 1);
        items.splice(to, 0, moved);
        applyOrder(items);
    }

    function reverseOrder() {
        if (!detail) return;
        applyOrder([...detail.items].reverse());
    }
</script>

<svelte:head>
    <title>{detail?.name ?? 'Album'} — Media Viewer</title>
</svelte:head>

<div class="page-header">
    <button class="back-btn" onclick={() => history.back()} aria-label="Back">
        <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
        >
            <polyline points="15 18 9 12 15 6" />
        </svg>
    </button>
    {#if detail}
        {#if renaming}
            <form
                class="rename-form"
                onsubmit={(e) => {
                    e.preventDefault();
                    submitRename();
                }}
            >
                <input
                    class="rename-input"
                    type="text"
                    bind:value={renameValue}
                    aria-label="Collection name"
                    maxlength="100"
                />
                <button class="action-btn action-btn--save" type="submit">Save</button>
                <button
                    class="action-btn action-btn--cancel"
                    type="button"
                    onclick={() => (renaming = false)}
                >
                    Cancel
                </button>
            </form>
        {:else}
            <h2 class="page-title">{detail.name}</h2>
            <span class="page-count">{detail.items.length} items</span>
            <button
                class="action-btn icon-btn"
                onclick={startRename}
                aria-label="Rename collection"
                title="Rename"
            >
                <svg
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                >
                    <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7" />
                    <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z" />
                </svg>
            </button>
            {#if detail.items.length > 1}
                <button
                    class="action-btn icon-btn"
                    onclick={reverseOrder}
                    aria-label="Reverse order"
                    title="Reverse the order of all items"
                >
                    <svg
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        stroke-width="2"
                        stroke-linecap="round"
                        stroke-linejoin="round"
                        aria-hidden="true"
                    >
                        <path d="M7 4v16M7 20l-4-4M7 20l4-4M17 20V4M17 4l-4 4M17 4l4 4" />
                    </svg>
                </button>
            {/if}
            <button
                class="action-btn icon-btn icon-btn--danger"
                onclick={deleteCollection}
                disabled={deleting}
                aria-label="Delete collection"
                title="Delete collection"
            >
                <svg
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    aria-hidden="true"
                >
                    <polyline points="3 6 5 6 21 6" />
                    <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
                    <path d="M10 11v6M14 11v6" />
                    <path d="M9 6V4a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2" />
                </svg>
            </button>
        {/if}
    {/if}
</div>

{#if loading}
    <div class="state-msg"><div class="spinner"></div></div>
{:else if error}
    <div class="state-msg error">{error}</div>
{:else if detail?.items.length === 0}
    <div class="state-msg">This album is empty.</div>
{:else if detail}
    {#if detail.items.length > 1}
        <p class="reorder-hint">
            <span class="hint-fine">Drag items to reorder them.</span>
            <span class="hint-coarse">Press and hold an item, then drag it to reorder.</span>
        </p>
    {/if}
    <Gallery items={detail.items} externalScroll reorderable onreorder={handleReorder} />
    <GalleryToolbar collectionId={id} />
{/if}

<style>
    .page-header {
        display: flex;
        align-items: center;
        gap: var(--spacing-3);
        padding: var(--spacing-3) var(--spacing-4) var(--spacing-2);
        flex-wrap: nowrap;
    }

    .back-btn {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 36px;
        height: 36px;
        border-radius: var(--radius-full);
        border: none;
        background: transparent;
        color: var(--color-text);
        cursor: pointer;
        flex-shrink: 0;
    }

    .back-btn:hover {
        background: var(--color-surface-2);
    }
    .back-btn svg {
        width: 20px;
        height: 20px;
    }

    .page-title {
        font-size: var(--text-xl);
        font-weight: 700;
        flex: 1;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        min-width: 0;
    }

    .page-count {
        font-size: var(--text-sm);
        color: var(--color-text-muted);
        flex-shrink: 0;
    }

    .rename-form {
        display: flex;
        align-items: center;
        gap: var(--spacing-2);
        flex: 1;
        min-width: 0;
    }

    .rename-input {
        flex: 1;
        min-width: 0;
        padding: var(--spacing-1) var(--spacing-2);
        background: var(--color-surface);
        border: 1px solid var(--color-primary);
        border-radius: var(--radius-md);
        color: var(--color-text);
        font-size: var(--text-base);
        font-weight: 700;
        outline: none;
    }

    .action-btn {
        flex-shrink: 0;
        padding: var(--spacing-1) var(--spacing-3);
        border-radius: var(--radius-md);
        border: 1px solid var(--color-border);
        background: var(--color-surface-2);
        color: var(--color-text);
        font-size: var(--text-sm);
        cursor: pointer;
    }

    .icon-btn {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 32px;
        height: 32px;
        padding: 0;
    }

    .icon-btn svg {
        width: 15px;
        height: 15px;
    }

    .icon-btn--danger:hover:not(:disabled) {
        color: var(--color-danger);
        border-color: var(--color-danger);
    }

    @media (pointer: coarse) {
        .icon-btn {
            width: 40px;
            height: 40px;
        }
    }

    .action-btn:hover:not(:disabled) {
        background: var(--color-surface-3);
    }
    .action-btn:disabled {
        opacity: 0.5;
        cursor: default;
    }

    .action-btn--save {
        background: var(--color-primary);
        color: #fff;
        border-color: var(--color-primary);
    }

    .action-btn--save:hover:not(:disabled) {
        opacity: 0.9;
        background: var(--color-primary);
    }

    .action-btn--cancel {
        color: var(--color-text-muted);
    }

    .reorder-hint {
        margin: 0;
        padding: 0 var(--spacing-4) var(--spacing-2);
        font-size: var(--text-xs);
        color: var(--color-text-subtle);
    }

    .hint-coarse {
        display: none;
    }

    @media (pointer: coarse) {
        .hint-fine {
            display: none;
        }
        .hint-coarse {
            display: inline;
        }
    }

    /* Common */
    .state-msg {
        display: flex;
        align-items: center;
        justify-content: center;
        min-height: 200px;
        color: var(--color-text-muted);
        font-size: var(--text-sm);
    }

    .state-msg.error {
        color: var(--color-danger);
    }

    .spinner {
        width: 28px;
        height: 28px;
        border: 3px solid var(--color-border);
        border-top-color: var(--color-primary);
        border-radius: 50%;
        animation: spin 0.7s linear infinite;
    }

    @keyframes spin {
        to {
            transform: rotate(360deg);
        }
    }
</style>

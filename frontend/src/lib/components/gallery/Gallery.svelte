<script lang="ts">
    import { onDestroy, tick } from 'svelte';
    import type { MediaFile } from '#lib/api/types.js';
    import GalleryItem from './GalleryItem.svelte';
    import { galleryStore } from '#lib/stores/gallery.svelte.js';
    import { lightboxStore } from '#lib/stores/lightbox.svelte.js';
    import { favorites as favApi } from '#lib/api/client.js';
    import { toastStore } from '#lib/stores/toast.svelte.js';
    import CollectionsPanel from '#lib/components/lightbox/CollectionsPanel.svelte';
    import GalleryContextMenu from './GalleryContextMenu.svelte';
    import { sortable } from '#lib/utils/sortable.js';
    import { fromAction } from 'svelte/attachments';

    let {
        items,
        onitemupdate,
        externalScroll = false,
        reorderable = false,
        hideable = false,
        onreorder
    }: {
        items: MediaFile[];
        onitemupdate?: (path: string, patch: Partial<MediaFile>) => void;
        /** When true the gallery renders no infinite-scroll sentinels (caller manages pagination). */
        externalScroll?: boolean;
        /** Let the user drag items to reorder them (mouse: drag; touch: press, hold, drag). */
        reorderable?: boolean;
        /** Offer Hide / Unhide in the context menu. */
        hideable?: boolean;
        /** Called on drop with the dragged item's index and its new index. */
        onreorder?: (from: number, to: number) => void;
    } = $props();

    // Only media files (not folders) go into the lightbox
    const mediaItems = $derived(items.filter((i) => i.type !== 'folder'));

    function handleTap(item: MediaFile, shiftKey: boolean) {
        if (galleryStore.selectionMode || shiftKey) {
            if (shiftKey) {
                galleryStore.selectRange(item.path);
            } else {
                galleryStore.toggleSelection(item.path);
            }
            return;
        }
        if (item.type === 'folder') return;
        lightboxStore.show(item, mediaItems);
    }

    async function handleToggleFavorite(item: MediaFile) {
        const newState = !item.isFavorite;
        const patch = { isFavorite: newState };
        // Optimistic update
        galleryStore.updateItem(item.path, patch);
        onitemupdate?.(item.path, patch);
        if (newState) {
            galleryStore.addFavorite(item);
        } else {
            galleryStore.removeFavorite(item.path);
        }
        try {
            if (newState) {
                await favApi.add({ path: item.path, name: item.name, type: item.type });
            } else {
                await favApi.remove(item.path);
            }
        } catch {
            // Revert
            const revert = { isFavorite: !newState };
            galleryStore.updateItem(item.path, revert);
            onitemupdate?.(item.path, revert);
            if (!newState) {
                galleryStore.addFavorite(item);
            } else {
                galleryStore.removeFavorite(item.path);
            }
            toastStore.error('Failed to update favorite');
        }
    }

    // ── Per-item collections panel ────────────────────────────────────────────
    let collectionsItem = $state<MediaFile | null>(null);

    // ── Long-press context menu ───────────────────────────────────────────────
    let contextItem = $state<MediaFile | null>(null);

    function handleCollections(item: MediaFile) {
        collectionsItem = item;
    }

    const collectionsItemPaths = $derived.by(() => {
        if (!collectionsItem) return [];
        if (galleryStore.selectionMode && galleryStore.selectedCount > 0) {
            return galleryStore.getSelectedItems().map((i) => i.path);
        }
        return [collectionsItem.path];
    });

    // True while an item is being dragged to a new position.
    let reordering = false;

    function handleLongPress(item: MediaFile) {
        // A long press that turned into a drag must not also open the menu.
        if (reordering) return;
        // Show context menu for all item types (including folders).
        contextItem = item;
    }

    // Called from the context menu's "Select" button — enters selection mode for that item.
    function handleContextSelect(item: MediaFile) {
        if (item.type === 'folder') return;
        galleryStore.toggleSelection(item.path);
        if (galleryEl) galleryEl.style.touchAction = 'pan-y';
    }

    // ── Drag-to-select ───────────────────────────────────────────────────────
    let galleryEl: HTMLDivElement | undefined = $state();
    let dragAnchorPath: string | null = null;
    let dragPointerId = -1;
    let dragStartX = 0;
    let dragStartY = 0;
    let dragPointerType = 'mouse';

    // Allow vertical scroll in selection mode; horizontal gestures and the
    // pointer-capture path in handleGalleryPointerMove handle drag-to-select.
    $effect(() => {
        if (galleryEl) galleryEl.style.touchAction = galleryStore.selectionMode ? 'pan-y' : '';
    });

    function handleGalleryPointerDown(e: PointerEvent) {
        if (!galleryStore.selectionMode) return;
        const el = (e.target as HTMLElement).closest<HTMLElement>('[data-path]');
        if (!el?.dataset.path) return;
        const hit = items.find((i) => i.path === el.dataset.path);
        if (!hit || hit.type === 'folder') return;
        dragAnchorPath = el.dataset.path;
        dragPointerId = e.pointerId;
        dragStartX = e.clientX;
        dragStartY = e.clientY;
        dragPointerType = e.pointerType;
    }

    function handleGalleryPointerMove(e: PointerEvent) {
        if (dragAnchorPath === null || e.pointerId !== dragPointerId) return;
        const dx = e.clientX - dragStartX;
        const dy = e.clientY - dragStartY;
        const threshold = dragPointerType === 'touch' ? 16 : 8;
        if (Math.sqrt(dx * dx + dy * dy) < threshold) return;
        // Prevent the browser from scrolling during a drag-to-select gesture.
        e.preventDefault();
        // Capture the pointer on the first real drag move so we keep receiving
        // events even when the finger moves outside individual items.
        if (!galleryStore.isDragging) {
            (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
        }
        const under = document
            .elementFromPoint(e.clientX, e.clientY)
            ?.closest<HTMLElement>('[data-path]');
        const toPath = under?.dataset.path ?? dragAnchorPath;
        galleryStore.selectDragRange(dragAnchorPath, toPath);
    }

    function handleGalleryPointerUp(e: PointerEvent) {
        if (e.pointerId !== dragPointerId) return;
        dragAnchorPath = null;
        dragPointerId = -1;
        // Delay so GalleryItem's pointerup fires first and sees isDragging=true
        setTimeout(() => galleryStore.endDrag(), 0);
    }

    // ── Infinite scroll — bottom sentinel (load next) ────────────────────────
    let sentinel: HTMLDivElement | undefined = $state();
    let bottomObserver: IntersectionObserver | null = null;

    function setupBottomObserver(el: HTMLDivElement) {
        bottomObserver?.disconnect();
        bottomObserver = new IntersectionObserver(
            (entries) => {
                if (entries[0].isIntersecting) {
                    galleryStore.loadMore();
                }
            },
            { rootMargin: '0px 0px 400px 0px' }
        );
        bottomObserver.observe(el);
    }

    $effect(() => {
        if (sentinel) setupBottomObserver(sentinel);
    });

    // ── Infinite scroll — top sentinel (load previous) ───────────────────────
    let topSentinel: HTMLDivElement | undefined = $state();
    let topObserver: IntersectionObserver | null = null;

    function setupTopObserver(el: HTMLDivElement) {
        topObserver?.disconnect();
        topObserver = new IntersectionObserver(
            async (entries) => {
                if (!entries[0].isIntersecting || !galleryStore.hasMorePrev) return;
                const container = document.getElementById('main-content');
                const prevScrollHeight = container?.scrollHeight ?? 0;
                await galleryStore.loadPrev();
                await tick();
                // Compensate for prepended items so the viewport stays on the same content.
                if (container) {
                    container.scrollTop += container.scrollHeight - prevScrollHeight;
                }
            },
            { rootMargin: '200px 0px 0px 0px' }
        );
        topObserver.observe(el);
    }

    $effect(() => {
        if (topSentinel) setupTopObserver(topSentinel);
    });

    onDestroy(() => {
        bottomObserver?.disconnect();
        topObserver?.disconnect();
    });
</script>

{#if !externalScroll && galleryStore.hasMorePrev}
    <div class="sentinel top-sentinel" bind:this={topSentinel} aria-hidden="true">
        {#if galleryStore.loadingPrev}
            <div class="load-spinner"></div>
        {/if}
    </div>
{/if}

<div
    class="gallery"
    id="gallery"
    role="list"
    bind:this={galleryEl}
    {@attach fromAction(sortable, () => ({
        itemSelector: '.gallery-item',
        enabled: reorderable && !galleryStore.selectionMode,
        canStart: () => !contextItem,
        onstart: () => (reordering = true),
        onend: () => (reordering = false),
        onreorder: (from, to) => onreorder?.(from, to)
    }))}
    onpointerdown={handleGalleryPointerDown}
    onpointermove={handleGalleryPointerMove}
    onpointerup={handleGalleryPointerUp}
    onpointercancel={handleGalleryPointerUp}
>
    {#each items as item (item.path)}
        <GalleryItem
            {item}
            selected={galleryStore.isSelected(item.path)}
            selectionMode={galleryStore.selectionMode}
            ontap={handleTap}
            onlongpress={handleLongPress}
            ontogglefavorite={handleToggleFavorite}
            oncollections={handleCollections}
        />
    {/each}
</div>

{#if !externalScroll && galleryStore.hasMore}
    <div class="sentinel" bind:this={sentinel} aria-hidden="true">
        {#if galleryStore.loadingMore}
            <div class="load-spinner"></div>
        {/if}
    </div>
{/if}

{#if collectionsItem}
    <CollectionsPanel itemPaths={collectionsItemPaths} onclose={() => (collectionsItem = null)} />
{/if}

{#if contextItem}
    <GalleryContextMenu
        item={contextItem}
        {hideable}
        onclose={() => (contextItem = null)}
        ontogglefavorite={handleToggleFavorite}
        onselect={handleContextSelect}
    />
{/if}

<style>
    .gallery {
        display: grid;
        /* `min(160px, calc(50% - 1px))` keeps auto-fill from collapsing to a
         * single full-width column when the container is narrower than two
         * 160px tracks — narrow viewports (small phones, or Firefox/Chrome page
         * zoom, which shrinks the layout viewport) still get two columns.
         * The 1px is half the 2px gap. Above ~322px the 160px minimum wins and
         * behaviour is unchanged. */
        grid-template-columns: repeat(auto-fill, minmax(min(160px, calc(50% - 1px)), 1fr));
        gap: 2px;
        padding: 2px;
        /* Contain stacking context so overlays don't bleed */
        isolation: isolate;
    }

    @media (min-width: 480px) {
        .gallery {
            grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
        }
    }

    @media (min-width: 768px) {
        .gallery {
            grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
            gap: 3px;
        }
    }

    @media (min-width: 1280px) {
        .gallery {
            grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
        }
    }

    .sentinel {
        grid-column: 1 / -1;
        height: 60px;
        display: flex;
        align-items: center;
        justify-content: center;
    }

    .load-spinner {
        width: 24px;
        height: 24px;
        border: 2px solid var(--color-border);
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

import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render } from '@testing-library/svelte';
import type { MediaFile } from '#lib/api/types.js';

function img(name: string): MediaFile {
    return {
        id: 0,
        name,
        path: `/${name}`,
        parentPath: '/',
        type: 'image',
        size: 0,
        modTime: '2024-01-01T00:00:00Z'
    };
}

const selected = new Set<string>();
vi.mock('#lib/api/client.js', () => ({
    media: { list: vi.fn() },
    favorites: { add: vi.fn(), remove: vi.fn() },
    tags: { setForFile: vi.fn(), list: vi.fn().mockResolvedValue([]), related: vi.fn() },
    collections: {
        list: vi.fn().mockResolvedValue([]),
        memberships: vi.fn().mockResolvedValue({})
    }
}));
vi.mock('#lib/stores/toast.svelte.js', () => ({
    toastStore: { error: vi.fn(), success: vi.fn() }
}));
vi.mock('#lib/stores/lightbox.svelte.js', () => ({
    lightboxStore: { open: false, show: vi.fn(), close: vi.fn(), extendItems: vi.fn() }
}));
vi.mock('$app/navigation', () => ({ goto: vi.fn() }));
vi.mock('#lib/stores/gallery.svelte.js', () => ({
    galleryStore: {
        get selectionMode() {
            return selected.size > 0;
        },
        get selectedCount() {
            return selected.size;
        },
        isSelected: (p: string) => selected.has(p),
        isDragging: false,
        typeFilter: 'all',
        hasMore: false,
        hasMorePrev: false,
        updateItem: vi.fn(),
        favorites: [],
        getSelectedItems: () => [],
        clearSelection: () => selected.clear()
    }
}));

import Gallery from '#lib/components/gallery/Gallery.svelte';

const items = [img('a.jpg'), img('b.jpg'), img('c.jpg')];

function ptr(type: string, x: number, y: number, target?: EventInit) {
    return new PointerEvent(type, {
        clientX: x,
        clientY: y,
        pointerId: 1,
        pointerType: 'mouse',
        button: 0,
        bubbles: true,
        cancelable: true,
        ...target
    });
}

function drag(from: Element, to: Element) {
    document.elementFromPoint = () => to;
    from.dispatchEvent(ptr('pointerdown', 0, 0));
    document.dispatchEvent(ptr('pointermove', 60, 0));
    document.dispatchEvent(ptr('pointerup', 60, 0));
}

describe('Gallery — reorderable', () => {
    beforeEach(() => selected.clear());

    it('reports the from/to indices when an item is dragged onto another', () => {
        const onreorder = vi.fn();
        const { container } = render(Gallery, { items, reorderable: true, onreorder });
        const els = container.querySelectorAll('.gallery-item');
        drag(els[0], els[2]);
        expect(onreorder).toHaveBeenCalledWith(0, 2);
    });

    it('does not reorder unless reorderable is set', () => {
        const onreorder = vi.fn();
        const { container } = render(Gallery, { items, onreorder });
        const els = container.querySelectorAll('.gallery-item');
        drag(els[0], els[2]);
        expect(onreorder).not.toHaveBeenCalled();
    });

    it('does not reorder while items are being selected', () => {
        selected.add('/b.jpg');
        const onreorder = vi.fn();
        const { container } = render(Gallery, { items, reorderable: true, onreorder });
        const els = container.querySelectorAll('.gallery-item');
        drag(els[0], els[2]);
        expect(onreorder).not.toHaveBeenCalled();
    });

    it('does not start a long-press menu while an item is being dragged', async () => {
        vi.useFakeTimers();
        const onreorder = vi.fn();
        const { container } = render(Gallery, { items, reorderable: true, onreorder });
        const els = container.querySelectorAll('.gallery-item');
        document.elementFromPoint = () => els[2];
        els[0].dispatchEvent(ptr('pointerdown', 0, 0));
        document.dispatchEvent(ptr('pointermove', 60, 0));
        vi.advanceTimersByTime(700); // GalleryItem's own 600ms long-press timer fires
        expect(document.querySelector('[aria-label^="Options for"]')).toBeNull();
        document.dispatchEvent(ptr('pointerup', 60, 0));
        vi.useRealTimers();
        expect(onreorder).toHaveBeenCalledWith(0, 2);
    });
});

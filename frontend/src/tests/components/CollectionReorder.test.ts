import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/svelte';

const mocks = vi.hoisted(() => {
    const img = (name: string, id: number) => ({
        id,
        name,
        path: `/${name}`,
        parentPath: '/',
        type: 'image' as const,
        size: 0,
        modTime: '2024-01-01T00:00:00Z',
        thumbnailUrl: `/api/thumbnail/${name}`
    });
    return {
        reorder: vi.fn(),
        detail: () => ({
            id: 1,
            name: 'My Album',
            itemCount: 3,
            createdAt: '',
            updatedAt: '',
            items: [img('a.jpg', 1), img('b.jpg', 2), img('c.jpg', 3)]
        })
    };
});

vi.mock('$app/state', () => ({ page: { params: { id: '1' } } }));
vi.mock('$app/navigation', () => ({ goto: vi.fn() }));
vi.mock('#lib/api/client.js', () => ({
    collections: {
        get: vi.fn().mockImplementation(() => Promise.resolve(mocks.detail())),
        rename: vi.fn(),
        reorder: mocks.reorder,
        list: vi.fn().mockResolvedValue([]),
        memberships: vi.fn().mockResolvedValue({}),
        addItems: vi.fn(),
        removeItems: vi.fn()
    },
    ApiError: class extends Error {},
    favorites: { add: vi.fn(), remove: vi.fn() },
    tags: {
        setForFile: vi.fn(),
        list: vi.fn().mockResolvedValue([]),
        related: vi.fn().mockResolvedValue([])
    }
}));
vi.mock('#lib/stores/gallery.svelte.js', () => ({
    galleryStore: {
        selectionMode: false,
        selectedCount: 0,
        isSelected: vi.fn().mockReturnValue(false),
        typeFilter: 'all',
        hasMore: false,
        hasMorePrev: false,
        updateItem: vi.fn(),
        favorites: [],
        setItems: vi.fn(),
        clearSelection: vi.fn(),
        getSelectedItems: vi.fn().mockReturnValue([])
    }
}));
vi.mock('#lib/stores/lightbox.svelte.js', () => ({
    lightboxStore: { open: false, show: vi.fn(), close: vi.fn() }
}));
vi.mock('#lib/stores/toast.svelte.js', () => ({
    toastStore: { error: vi.fn(), success: vi.fn() }
}));

import CollectionDetailPage from '../../routes/collections/[id]/+page.svelte';
import { toastStore } from '#lib/stores/toast.svelte.js';

const order = (c: HTMLElement) =>
    [...c.querySelectorAll('.gallery-item')].map((e) => e.getAttribute('data-path'));

function ptr(type: string, x: number, y: number) {
    return new PointerEvent(type, {
        clientX: x,
        clientY: y,
        pointerId: 1,
        pointerType: 'mouse',
        button: 0,
        bubbles: true,
        cancelable: true
    });
}

function drag(c: HTMLElement, fromIdx: number, toIdx: number) {
    const els = c.querySelectorAll('.gallery-item');
    document.elementFromPoint = () => els[toIdx];
    els[fromIdx].dispatchEvent(ptr('pointerdown', 0, 0));
    document.dispatchEvent(ptr('pointermove', 60, 0));
    document.dispatchEvent(ptr('pointerup', 60, 0));
}

async function ready(container: HTMLElement) {
    await waitFor(() => expect(container.querySelectorAll('.gallery-item').length).toBe(3));
}

describe('Collection detail — drag to reorder in the grid', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mocks.reorder.mockResolvedValue({});
    });

    it('has no separate Reorder / Save / Cancel mode', async () => {
        const { container } = render(CollectionDetailPage);
        await ready(container);
        expect(screen.queryByRole('button', { name: 'Reorder' })).toBeNull();
        expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();
        expect(screen.queryByRole('listbox')).toBeNull();
    });

    it('moves the item immediately and saves the new order', async () => {
        const { container } = render(CollectionDetailPage);
        await ready(container);
        drag(container, 0, 2);
        await waitFor(() => expect(order(container)).toEqual(['/b.jpg', '/c.jpg', '/a.jpg']));
        await waitFor(() =>
            expect(mocks.reorder).toHaveBeenCalledWith(1, ['/b.jpg', '/c.jpg', '/a.jpg'])
        );
    });

    it('puts the order back and reports an error when saving fails', async () => {
        mocks.reorder.mockRejectedValue(new Error('boom'));
        const { container } = render(CollectionDetailPage);
        await ready(container);
        drag(container, 0, 2);
        await waitFor(() => expect(toastStore.error).toHaveBeenCalled());
        expect(order(container)).toEqual(['/a.jpg', '/b.jpg', '/c.jpg']);
    });

    it('keeps the latest order when several drags happen while a save is in flight', async () => {
        let release!: () => void;
        mocks.reorder.mockImplementationOnce(() => new Promise<void>((r) => (release = () => r())));
        const { container } = render(CollectionDetailPage);
        await ready(container);
        drag(container, 0, 2); // b c a   (first save pending)
        await waitFor(() => expect(order(container)).toEqual(['/b.jpg', '/c.jpg', '/a.jpg']));
        drag(container, 0, 1); // c b a
        await waitFor(() => expect(order(container)).toEqual(['/c.jpg', '/b.jpg', '/a.jpg']));
        release();
        await waitFor(() => expect(mocks.reorder).toHaveBeenCalledTimes(2));
        expect(mocks.reorder).toHaveBeenLastCalledWith(1, ['/c.jpg', '/b.jpg', '/a.jpg']);
        expect(toastStore.error).not.toHaveBeenCalled();
    });
});

describe('Collection detail — reverse order', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mocks.reorder.mockResolvedValue({});
    });

    it('reverses the grid with one click and saves it', async () => {
        const { container } = render(CollectionDetailPage);
        await ready(container);
        await fireEvent.click(screen.getByRole('button', { name: 'Reverse order' }));
        expect(order(container)).toEqual(['/c.jpg', '/b.jpg', '/a.jpg']);
        await waitFor(() =>
            expect(mocks.reorder).toHaveBeenCalledWith(1, ['/c.jpg', '/b.jpg', '/a.jpg'])
        );
    });

    it('reverts when saving fails', async () => {
        mocks.reorder.mockRejectedValue(new Error('boom'));
        const { container } = render(CollectionDetailPage);
        await ready(container);
        await fireEvent.click(screen.getByRole('button', { name: 'Reverse order' }));
        await waitFor(() => expect(toastStore.error).toHaveBeenCalled());
        expect(order(container)).toEqual(['/a.jpg', '/b.jpg', '/c.jpg']);
    });
});

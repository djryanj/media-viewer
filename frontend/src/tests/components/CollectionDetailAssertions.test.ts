import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/svelte';

vi.mock('$app/state', () => ({ page: { params: { id: '1' } } }));
vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

const { getDetailMock } = vi.hoisted(() => {
    const mk = (name: string, id: number) => ({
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
        getDetailMock: vi.fn().mockResolvedValue({
            id: 1,
            name: 'Test Collection',
            itemCount: 3,
            createdAt: '',
            updatedAt: '',
            items: [mk('a.jpg', 1), mk('b.jpg', 2), mk('c.jpg', 3)]
        })
    };
});

vi.mock('#lib/api/client.js', () => ({
    media: { list: vi.fn() },
    collections: {
        get: getDetailMock,
        rename: vi.fn(),
        reorder: vi.fn(),
        list: vi
            .fn()
            .mockResolvedValue([
                { id: 1, name: 'Test Collection', itemCount: 3, createdAt: '', updatedAt: '' }
            ]),
        memberships: vi.fn().mockResolvedValue({ '/a.jpg': [1] }),
        addItems: vi.fn(),
        removeItems: vi.fn().mockResolvedValue(undefined)
    },
    favorites: { add: vi.fn(), remove: vi.fn() },
    tags: {
        setForFile: vi.fn(),
        list: vi.fn().mockResolvedValue([]),
        related: vi.fn().mockResolvedValue([])
    }
}));
vi.mock('#lib/stores/lightbox.svelte.js', () => ({
    lightboxStore: { open: false, show: vi.fn(), close: vi.fn(), extendItems: vi.fn() }
}));
vi.mock('#lib/stores/toast.svelte.js', () => ({
    toastStore: { error: vi.fn(), success: vi.fn() }
}));

// Real galleryStore on purpose: the bug is in how the page feeds it.
import { galleryStore } from '#lib/stores/gallery.svelte.js';
import { lightboxStore } from '#lib/stores/lightbox.svelte.js';
import { toastStore } from '#lib/stores/toast.svelte.js';
import { collections } from '#lib/api/client.js';
import CollectionDetailPage from '../../routes/collections/[id]/+page.svelte';

describe('Collection detail — desktop selection & removal (reported issues)', () => {
    beforeEach(() => {
        galleryStore.clearSelection();
        galleryStore.setItems([]);
        vi.clearAllMocks();
    });

    it('clicking the selection dot selects the item and does not open the lightbox', async () => {
        const { container } = render(CollectionDetailPage);
        await waitFor(() => screen.getByText('Test Collection'));
        const dot = container.querySelector<HTMLButtonElement>('.checkbox')!;
        await fireEvent.click(dot);
        expect(galleryStore.isSelected('/a.jpg')).toBe(true);
        expect(lightboxStore.show).not.toHaveBeenCalled();
    });

    it('selected items resolve to the collection items (bulk actions use this)', async () => {
        const { container } = render(CollectionDetailPage);
        await waitFor(() => screen.getByText('Test Collection'));
        await fireEvent.click(container.querySelector<HTMLButtonElement>('.checkbox')!);
        expect(galleryStore.getSelectedItems().map((i) => i.path)).toEqual(['/a.jpg']);
    });

    it('Select All selects every item in the collection', async () => {
        render(CollectionDetailPage);
        await waitFor(() => screen.getByText('Test Collection'));
        galleryStore.selectAll();
        expect(galleryStore.selectedCount).toBe(3);
    });

    it('shows the selection toolbar (count + bulk actions) once something is selected', async () => {
        const { container } = render(CollectionDetailPage);
        await waitFor(() => screen.getByText('Test Collection'));
        await fireEvent.click(container.querySelector<HTMLButtonElement>('.checkbox')!);
        expect(screen.queryByText(/1 selected/)).not.toBeNull();
    });

    it('offers a direct "Remove from collection" action when items are selected', async () => {
        const { container } = render(CollectionDetailPage);
        await waitFor(() => screen.getByText('Test Collection'));
        await fireEvent.click(container.querySelector<HTMLButtonElement>('.checkbox')!);
        expect(screen.queryByRole('button', { name: /remove from collection/i })).not.toBeNull();
    });
});

describe('Collection detail — removal refreshes the view', () => {
    it('drops an item from the grid right after removing it via the collections panel', async () => {
        const { container } = render(CollectionDetailPage);
        await waitFor(() => screen.getByText('Test Collection', { selector: 'h2' }));
        expect(container.querySelectorAll('.gallery-item').length).toBe(3);
        await fireEvent.click(container.querySelector<HTMLButtonElement>('.collections-btn')!);
        const dialog = await screen.findByRole('dialog');
        const row = await waitFor(() => {
            const b = dialog.querySelector<HTMLButtonElement>('.col-row, [aria-pressed="true"]');
            if (!b) throw new Error('no member row');
            return b;
        });
        await fireEvent.click(row);
        await waitFor(() => expect(container.querySelectorAll('.gallery-item').length).toBe(2));
    });
});

describe('Collection detail — manual order owns the view', () => {
    it('does not offer type filters or a sort menu (they would reload the last folder, not the collection)', async () => {
        render(CollectionDetailPage);
        await waitFor(() => screen.getByText('Test Collection', { selector: 'h2' }));
        expect(screen.queryByRole('group', { name: /filter by type/i })).toBeNull();
        expect(screen.queryByRole('listbox', { name: /sort options/i })).toBeNull();
        expect(document.querySelector('.sort-btn')).toBeNull();
    });
});

describe('Collection detail — undo removal', () => {
    beforeEach(() => {
        galleryStore.clearSelection();
        vi.clearAllMocks();
    });

    async function removeFirstViaToolbar(container: HTMLElement) {
        await waitFor(() => screen.getByText('Test Collection', { selector: 'h2' }));
        await fireEvent.click(container.querySelector<HTMLButtonElement>('.checkbox')!);
        await fireEvent.click(screen.getByRole('button', { name: /remove from collection/i }));
        await waitFor(() => expect(container.querySelectorAll('.gallery-item').length).toBe(2));
    }

    it('offers Undo after items are removed, once, from a single toast', async () => {
        const { container } = render(CollectionDetailPage);
        await removeFirstViaToolbar(container);
        expect(toastStore.success).toHaveBeenCalledTimes(1);
        const [message, options] = vi.mocked(toastStore.success).mock.calls[0];
        expect(message).toMatch(/removed 1 item/i);
        expect(options?.action?.label).toBe('Undo');
    });

    it('Undo adds the items back and restores their original position', async () => {
        const { container } = render(CollectionDetailPage);
        await removeFirstViaToolbar(container);
        const options = vi.mocked(toastStore.success).mock.calls[0][1]!;
        await options.action!.onclick();
        expect(collections.addItems).toHaveBeenCalledWith(1, ['/a.jpg']);
        await waitFor(() => expect(container.querySelectorAll('.gallery-item').length).toBe(3));
        expect(
            [...container.querySelectorAll('.gallery-item')].map((e) => e.getAttribute('data-path'))
        ).toEqual(['/a.jpg', '/b.jpg', '/c.jpg']);
        await waitFor(() =>
            expect(collections.reorder).toHaveBeenCalledWith(1, ['/a.jpg', '/b.jpg', '/c.jpg'])
        );
    });

    it('reports a failed Undo', async () => {
        const { container } = render(CollectionDetailPage);
        await removeFirstViaToolbar(container);
        vi.mocked(collections.addItems).mockRejectedValueOnce(new Error('boom'));
        const options = vi.mocked(toastStore.success).mock.calls[0][1]!;
        await options.action!.onclick();
        expect(toastStore.error).toHaveBeenCalled();
        expect(container.querySelectorAll('.gallery-item').length).toBe(2);
    });
});

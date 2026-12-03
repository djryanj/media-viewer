import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/svelte';
import GalleryToolbar from '#lib/components/gallery/GalleryToolbar.svelte';
import { tagClipboard } from '#lib/stores/tagClipboard.svelte.js';

const mockStore = vi.hoisted(() => ({
    selectionMode: false,
    selectedCount: 0,
    sort: 'name' as const,
    order: 'asc' as const,
    typeFilter: 'all' as string,
    setTypeFilter: vi.fn(),
    setSort: vi.fn(),
    selectAll: vi.fn(),
    clearSelection: vi.fn(),
    getSelectedItems: vi.fn().mockReturnValue([]),
    updateItem: vi.fn()
}));

vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

vi.mock('#lib/stores/gallery.svelte.js', () => ({
    galleryStore: mockStore
}));

vi.mock('#lib/api/client.js', () => ({
    favorites: { bulkAdd: vi.fn(), bulkRemove: vi.fn() },
    tags: {
        bulkAdd: vi.fn().mockResolvedValue({ success: 2, failed: 0 }),
        bulkRemove: vi.fn().mockResolvedValue({ success: 2, failed: 0 }),
        getBatch: vi.fn().mockResolvedValue({}),
        related: vi.fn().mockResolvedValue([]),
        list: vi.fn().mockResolvedValue([])
    },
    collections: { list: vi.fn().mockResolvedValue([]), memberships: vi.fn().mockResolvedValue({}) }
}));

vi.mock('#lib/stores/toast.svelte.js', () => ({
    toastStore: { error: vi.fn(), success: vi.fn() }
}));

describe('GalleryToolbar — type filter chips', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mockStore.typeFilter = 'all';
        mockStore.selectionMode = false;
    });

    it('renders all five type filter chips', () => {
        render(GalleryToolbar);
        expect(screen.getByRole('button', { name: 'All' })).toBeTruthy();
        expect(screen.getByRole('button', { name: 'Folders' })).toBeTruthy();
        expect(screen.getByRole('button', { name: 'Images' })).toBeTruthy();
        expect(screen.getByRole('button', { name: 'Videos' })).toBeTruthy();
        expect(screen.getByRole('button', { name: 'Playlists' })).toBeTruthy();
    });

    it('"All" chip has aria-pressed=true when typeFilter is "all"', () => {
        mockStore.typeFilter = 'all';
        render(GalleryToolbar);
        expect(screen.getByRole('button', { name: 'All' }).getAttribute('aria-pressed')).toBe(
            'true'
        );
    });

    it('non-active chips have aria-pressed=false', () => {
        mockStore.typeFilter = 'all';
        render(GalleryToolbar);
        expect(screen.getByRole('button', { name: 'Images' }).getAttribute('aria-pressed')).toBe(
            'false'
        );
        expect(screen.getByRole('button', { name: 'Videos' }).getAttribute('aria-pressed')).toBe(
            'false'
        );
    });

    it('clicking "Images" calls setTypeFilter("image")', async () => {
        render(GalleryToolbar);
        await fireEvent.click(screen.getByRole('button', { name: 'Images' }));
        expect(mockStore.setTypeFilter).toHaveBeenCalledWith('image');
    });

    it('clicking "Videos" calls setTypeFilter("video")', async () => {
        render(GalleryToolbar);
        await fireEvent.click(screen.getByRole('button', { name: 'Videos' }));
        expect(mockStore.setTypeFilter).toHaveBeenCalledWith('video');
    });

    it('clicking "Folders" calls setTypeFilter("folder")', async () => {
        render(GalleryToolbar);
        await fireEvent.click(screen.getByRole('button', { name: 'Folders' }));
        expect(mockStore.setTypeFilter).toHaveBeenCalledWith('folder');
    });

    it('clicking "Playlists" calls setTypeFilter("playlist")', async () => {
        render(GalleryToolbar);
        await fireEvent.click(screen.getByRole('button', { name: 'Playlists' }));
        expect(mockStore.setTypeFilter).toHaveBeenCalledWith('playlist');
    });

    it('clicking "All" calls setTypeFilter("all")', async () => {
        render(GalleryToolbar);
        await fireEvent.click(screen.getByRole('button', { name: 'All' }));
        expect(mockStore.setTypeFilter).toHaveBeenCalledWith('all');
    });

    it('filter group has role="group" with accessible label', () => {
        render(GalleryToolbar);
        expect(screen.getByRole('group', { name: /filter by type/i })).toBeTruthy();
    });

    it('sort dropdown button is visible in default toolbar', () => {
        render(GalleryToolbar);
        // The sort button shows the current sort label
        expect(screen.getByRole('button', { name: /name.*a.?z/i })).toBeTruthy();
    });

    it('type filter chips are hidden when in selection mode', () => {
        mockStore.selectionMode = true;
        render(GalleryToolbar);
        expect(screen.queryByRole('button', { name: 'Images' })).toBeNull();
    });
});

describe('GalleryToolbar — bulk Collections button in selection mode', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mockStore.typeFilter = 'all';
        mockStore.selectionMode = true;
        mockStore.selectedCount = 2;
        mockStore.getSelectedItems.mockReturnValue([
            {
                path: '/a.jpg',
                name: 'a.jpg',
                type: 'image',
                id: 1,
                parentPath: '',
                size: 0,
                modTime: ''
            },
            {
                path: '/b.jpg',
                name: 'b.jpg',
                type: 'image',
                id: 2,
                parentPath: '',
                size: 0,
                modTime: ''
            }
        ]);
    });

    it('shows "Add to collection" button in selection mode', () => {
        render(GalleryToolbar);
        expect(screen.getByRole('button', { name: /add to collection/i })).toBeTruthy();
    });

    it('clicking Collections button opens the panel (aria-pressed toggles)', async () => {
        render(GalleryToolbar);
        const btn = screen.getByRole('button', { name: /add to collection/i });
        expect(btn.getAttribute('aria-pressed')).toBe('false');
        await fireEvent.click(btn);
        expect(btn.getAttribute('aria-pressed')).toBe('true');
    });

    it('closing with Escape hides the panel', async () => {
        render(GalleryToolbar);
        const btn = screen.getByRole('button', { name: /add to collection/i });
        await fireEvent.click(btn);
        expect(btn.getAttribute('aria-pressed')).toBe('true');
        await fireEvent.keyDown(document.body, { key: 'Escape' });
        expect(btn.getAttribute('aria-pressed')).toBe('false');
    });
});

describe('GalleryToolbar — Merge Tags button visibility', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mockStore.typeFilter = 'all';
        mockStore.selectionMode = true;
        mockStore.selectedCount = 2;
    });

    it('shows "Merge Tags" button when ≥2 non-folder items are selected', () => {
        mockStore.getSelectedItems.mockReturnValue([
            {
                path: '/a.jpg',
                name: 'a.jpg',
                type: 'image',
                id: 1,
                parentPath: '',
                size: 0,
                modTime: ''
            },
            {
                path: '/b.jpg',
                name: 'b.jpg',
                type: 'image',
                id: 2,
                parentPath: '',
                size: 0,
                modTime: ''
            }
        ]);
        render(GalleryToolbar);
        expect(screen.getByRole('button', { name: /merge tags/i })).toBeTruthy();
    });

    it('hides "Merge Tags" button when only 1 non-folder item is selected', () => {
        mockStore.selectedCount = 1;
        mockStore.getSelectedItems.mockReturnValue([
            {
                path: '/a.jpg',
                name: 'a.jpg',
                type: 'image',
                id: 1,
                parentPath: '',
                size: 0,
                modTime: ''
            }
        ]);
        render(GalleryToolbar);
        expect(screen.queryByRole('button', { name: /merge tags/i })).toBeNull();
    });

    it('hides "Merge Tags" button when all selected items are folders', () => {
        mockStore.getSelectedItems.mockReturnValue([
            {
                path: '/pics',
                name: 'pics',
                type: 'folder',
                id: 1,
                parentPath: '',
                size: 0,
                modTime: ''
            },
            {
                path: '/vids',
                name: 'vids',
                type: 'folder',
                id: 2,
                parentPath: '',
                size: 0,
                modTime: ''
            }
        ]);
        render(GalleryToolbar);
        expect(screen.queryByRole('button', { name: /merge tags/i })).toBeNull();
    });

    it('shows "Merge Tags" when mix of folder and 2+ non-folder items selected', () => {
        mockStore.selectedCount = 3;
        mockStore.getSelectedItems.mockReturnValue([
            {
                path: '/pics',
                name: 'pics',
                type: 'folder',
                id: 1,
                parentPath: '',
                size: 0,
                modTime: ''
            },
            {
                path: '/a.jpg',
                name: 'a.jpg',
                type: 'image',
                id: 2,
                parentPath: '',
                size: 0,
                modTime: ''
            },
            {
                path: '/b.jpg',
                name: 'b.jpg',
                type: 'image',
                id: 3,
                parentPath: '',
                size: 0,
                modTime: ''
            }
        ]);
        render(GalleryToolbar);
        expect(screen.getByRole('button', { name: /merge tags/i })).toBeTruthy();
    });
});

describe('GalleryToolbar — bulk tagging', () => {
    const file = (path: string, tags: string[]) => ({
        path,
        name: path,
        type: 'image',
        id: 1,
        parentPath: '',
        size: 0,
        modTime: '',
        tags
    });

    beforeEach(async () => {
        vi.clearAllMocks();
        const { tags } = await import('#lib/api/client.js');
        vi.mocked(tags.bulkAdd).mockResolvedValue({ success: 2, failed: 0 });
        vi.mocked(tags.bulkRemove).mockResolvedValue({ success: 2, failed: 0 });
        mockStore.selectionMode = true;
        mockStore.selectedCount = 2;
        mockStore.getSelectedItems.mockReturnValue([
            file('/a.jpg', ['x', 'both']),
            file('/b.jpg', ['both'])
        ]);
        tagClipboard.clear();
    });

    async function openTagPanel() {
        render(GalleryToolbar);
        await fireEvent.click(screen.getByRole('button', { name: 'Tag selected' }));
    }

    it('distinguishes tags on every selected item from tags on only some', async () => {
        await openTagPanel();
        expect(screen.getByText('both')).toBeTruthy();
        expect(screen.getByRole('button', { name: 'x, on 1 of 2 items' })).toBeTruthy();
    });

    it('adds a tag to every selected item in one bulk call', async () => {
        const { tags } = await import('#lib/api/client.js');
        await openTagPanel();
        const input = screen.getByRole('combobox', { name: 'Tag input' });
        await fireEvent.input(input, { target: { value: 'new' } });
        await fireEvent.keyDown(input, { key: 'Enter' });
        await waitFor(() =>
            expect(tags.bulkAdd).toHaveBeenCalledWith({
                paths: ['/a.jpg', '/b.jpg'],
                tags: ['new']
            })
        );
        expect(mockStore.updateItem).toHaveBeenCalledWith('/b.jpg', { tags: ['both', 'new'] });
    });

    it('the quick paste button adds the clipboard tags in one bulk call', async () => {
        const { tags } = await import('#lib/api/client.js');
        tagClipboard.copy(['p', 'both']);
        render(GalleryToolbar);
        await fireEvent.click(screen.getByRole('button', { name: 'Paste tags to selected' }));
        await waitFor(() =>
            expect(tags.bulkAdd).toHaveBeenCalledWith({
                paths: ['/a.jpg', '/b.jpg'],
                tags: ['p', 'both']
            })
        );
    });
});

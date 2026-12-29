/**
 * The controls for hiding: toolbar toggle and selection actions, context menu
 * entry, and how a hidden item looks.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/svelte';
import GalleryToolbar from '#lib/components/gallery/GalleryToolbar.svelte';
import GalleryContextMenu from '#lib/components/gallery/GalleryContextMenu.svelte';
import GalleryItem from '#lib/components/gallery/GalleryItem.svelte';
import { galleryStore } from '#lib/stores/gallery.svelte.js';
import { hiddenStore } from '#lib/stores/hidden.svelte.js';
import type { MediaFile } from '#lib/api/types.js';

const api = vi.hoisted(() => ({
    hide: vi.fn().mockResolvedValue(undefined),
    unhide: vi.fn().mockResolvedValue(undefined)
}));

vi.mock('$app/navigation', () => ({ goto: vi.fn(), beforeNavigate: vi.fn() }));
vi.mock('#lib/api/client.js', () => ({
    hidden: api,
    media: {},
    favorites: {},
    tags: {},
    collections: {}
}));

function file(path: string, extra: Partial<MediaFile> = {}): MediaFile {
    return {
        id: path.length,
        name: path,
        path,
        parentPath: '',
        type: 'image',
        size: 1,
        modTime: '2024-06-01T12:00:00Z',
        ...extra
    };
}

const menu = (item: MediaFile, hideable = true) =>
    render(GalleryContextMenu, {
        item,
        hideable,
        onclose: vi.fn(),
        ontogglefavorite: vi.fn(),
        onselect: vi.fn()
    });

function select(...items: MediaFile[]) {
    galleryStore.setItems(items);
    for (const item of items) galleryStore.toggleSelection(item.path);
}

beforeEach(() => {
    vi.clearAllMocks();
    hiddenStore.reset();
    galleryStore.clearSelection();
    galleryStore.setItems([]);
});

describe('toolbar toggle', () => {
    it('shows and hides hidden items', async () => {
        render(GalleryToolbar);
        const toggle = screen.getByRole('button', { name: 'Show hidden items' });
        expect(toggle.getAttribute('aria-pressed')).toBe('false');

        await fireEvent.click(toggle);
        expect(hiddenStore.show).toBe(true);
        expect(toggle.getAttribute('aria-pressed')).toBe('true');
    });
});

describe('selection actions', () => {
    it('hides the whole selection', async () => {
        select(file('a.jpg'), file('b.jpg'));
        render(GalleryToolbar);
        expect(screen.queryByRole('button', { name: 'Unhide selected' })).toBeNull();

        await fireEvent.click(screen.getByRole('button', { name: 'Hide selected' }));

        expect(api.hide).toHaveBeenCalledWith(['a.jpg', 'b.jpg']);
        await vi.waitFor(() => expect(galleryStore.selectionMode).toBe(false));
    });

    it('unhides only what is directly hidden', async () => {
        select(
            file('a.jpg', { hidden: true }),
            file('b.jpg', { hidden: true, hiddenInherited: true })
        );
        render(GalleryToolbar);
        expect(screen.queryByRole('button', { name: 'Hide selected' })).toBeNull();

        await fireEvent.click(screen.getByRole('button', { name: 'Unhide selected' }));
        expect(api.unhide).toHaveBeenCalledWith(['a.jpg']);
    });

    it('offers neither on a collection page', () => {
        select(file('a.jpg'));
        render(GalleryToolbar, { collectionId: 1 });
        expect(screen.queryByRole('button', { name: /hide selected/i })).toBeNull();
    });
});

describe('context menu', () => {
    it.each(['image', 'folder', 'playlist'] as const)('offers Hide on a %s', async (type) => {
        menu(file('x', { type }));
        await fireEvent.click(screen.getByRole('button', { name: 'Hide' }));
        expect(api.hide).toHaveBeenCalledWith(['x']);
    });

    it('offers Unhide on a hidden item', async () => {
        menu(file('a.jpg', { hidden: true }));
        await fireEvent.click(screen.getByRole('button', { name: 'Unhide' }));
        expect(api.unhide).toHaveBeenCalledWith(['a.jpg']);
    });

    it('explains an item hidden by its folder', () => {
        menu(file('a.jpg', { hidden: true, hiddenInherited: true }));
        expect(screen.queryByRole('button', { name: /hide/i })).toBeNull();
        expect(screen.getByText('Hidden by its folder')).toBeTruthy();
    });

    it('offers nothing where hiding has no effect', () => {
        menu(file('a.jpg'), false);
        expect(screen.queryByRole('button', { name: 'Hide' })).toBeNull();
    });
});

describe('gallery item', () => {
    const props = {
        selected: false,
        selectionMode: false,
        ontap: vi.fn(),
        onlongpress: vi.fn(),
        ontogglefavorite: vi.fn(),
        oncollections: vi.fn()
    };

    it('is dimmed and labelled when hidden', () => {
        const { container } = render(GalleryItem, {
            item: file('a.jpg', { hidden: true }),
            ...props
        });
        const el = container.querySelector('.gallery-item')!;
        expect(el.classList.contains('hidden-item')).toBe(true);
        expect(el.getAttribute('aria-label')).toBe('a.jpg (hidden)');
    });

    it('looks normal otherwise', () => {
        const { container } = render(GalleryItem, { item: file('a.jpg'), ...props });
        expect(container.querySelector('.hidden-item')).toBeNull();
    });
});

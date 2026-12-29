/**
 * Integration: the real search page, gallery grid, toolbar, context menu and
 * stores working together. Only the network and SvelteKit's router are stubbed.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, cleanup } from '@testing-library/svelte';
import SearchPage from '../../routes/search/+page.svelte';
import { hiddenStore } from '#lib/stores/hidden.svelte.js';
import { galleryStore } from '#lib/stores/gallery.svelte.js';
import { setHidden } from '#lib/utils/setHidden.js';
import type { MediaFile } from '#lib/api/types.js';

vi.mock('$app/navigation', () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock('$app/state', () => ({ page: { url: new URL('http://x/search?q=trip') } }));

function result(path: string, type: MediaFile['type']): MediaFile {
    return {
        id: path.length,
        name: path.split('/').pop()!,
        path,
        parentPath: '',
        type,
        size: 1,
        modTime: '2024-06-01T12:00:00Z'
    };
}

const results = [
    result('trip', 'folder'),
    result('trip/a.jpg', 'image'),
    result('trip2.jpg', 'image')
];

let fetchMock: ReturnType<typeof vi.fn>;
const searches = () =>
    fetchMock.mock.calls.map((c) => c[0] as string).filter((u) => u.startsWith('/api/search?'));
const shown = () =>
    [...document.querySelectorAll('.gallery-item')].map((el) => el.getAttribute('data-path'));

beforeEach(() => {
    hiddenStore.reset();
    galleryStore.clearSelection();
    fetchMock = vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: async () => ({ items: results, totalItems: results.length })
    });
    vi.stubGlobal('fetch', fetchMock);
    vi.stubGlobal(
        'IntersectionObserver',
        class {
            observe() {}
            unobserve() {}
            disconnect() {}
        }
    );
});

afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
});

describe('hiding from search results', () => {
    it('removes a hidden folder along with everything inside it', async () => {
        render(SearchPage);
        await vi.waitFor(() => expect(shown()).toHaveLength(3));

        await setHidden([results[0]], true);

        // trip2.jpg only shares a prefix with the folder.
        await vi.waitFor(() => expect(shown()).toEqual(['trip2.jpg']));
    });

    it('searches again when hidden items are shown from the toolbar', async () => {
        render(SearchPage);
        await vi.waitFor(() => expect(shown()).toHaveLength(3));
        expect(searches().at(-1)).not.toContain('showHidden');

        await fireEvent.click(screen.getByRole('button', { name: 'Show hidden items' }));

        await vi.waitFor(() => expect(searches().at(-1)).toContain('showHidden=true'));
    });
});

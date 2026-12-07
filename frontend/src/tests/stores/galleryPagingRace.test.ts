import { describe, it, expect, beforeEach, vi } from 'vitest';
import { galleryStore } from '#lib/stores/gallery.svelte.js';
import { media as mediaApi } from '#lib/api/client.js';
import type { MediaFile, DirectoryListing } from '#lib/api/types.js';

const TOTAL = 3000;

vi.mock('#lib/api/client.js', () => ({
    media: { list: vi.fn() },
    collections: { memberships: vi.fn().mockResolvedValue({}), get: vi.fn() }
}));

function file(i: number): MediaFile {
    return {
        id: i,
        name: `f${i}.jpg`,
        path: `/f${i}.jpg`,
        parentPath: '/',
        type: 'image',
        size: 1,
        modTime: '2024-01-01T00:00:00Z'
    };
}

function page(offset: number, size: number): DirectoryListing {
    const n = Math.max(0, Math.min(size, TOTAL - offset));
    return {
        path: '/',
        name: 'root',
        breadcrumb: [],
        items: Array.from({ length: n }, (_, k) => file(offset + k)),
        favorites: [],
        totalItems: TOTAL,
        page: 1,
        pageSize: size,
        totalPages: 1
    };
}

// Every list() call returns a promise the test resolves by hand, so the
// test controls the order in which responses arrive.
type Pending = { offset: number; size: number; resolve: () => void };
let pending: Pending[] = [];

function pathsAreUnique(): boolean {
    const paths = galleryStore.items.map((i) => i.path);
    return new Set(paths).size === paths.length;
}

/** The window must be contiguous: item k lives at loadOffset + k. */
function windowIsContiguous(): boolean {
    return galleryStore.items.every((it, k) => it.path === `/f${galleryStore.loadOffset + k}.jpg`);
}

const tick = () => new Promise((r) => setTimeout(r, 0));

beforeEach(async () => {
    pending = [];
    vi.mocked(mediaApi.list).mockImplementation(
        (_path?: string, offset = 0, size = 500) =>
            new Promise<DirectoryListing>((resolve) => {
                pending.push({ offset, size, resolve: () => resolve(page(offset, size)) });
            })
    );
    // Initial load of page 0.
    const nav = galleryStore.navigate('/');
    pending.shift()!.resolve();
    await nav;
});

describe('galleryStore — overlapping paging requests', () => {
    it('does not duplicate rows when overlapping jumps resolve around a loadPrev', async () => {
        // The scrubber drag fires several jumps in quick succession...
        const jumpA = galleryStore.jumpTo(847);
        const jumpB = galleryStore.jumpTo(834);
        const [a, b] = pending.splice(0, 2);

        // ...the first one resolves, and the scroll handler asks for the
        // previous page (a no-op if the newer jump is still loading)...
        a.resolve();
        await jumpA;
        const prev = galleryStore.loadPrev();
        const prevReqs = pending.splice(0);

        // ...then the second jump's (different) window arrives, followed by
        // any previous-page response that was requested for the first window.
        b.resolve();
        await jumpB;
        prevReqs.forEach((r) => r.resolve());
        await prev;
        await tick();

        expect(pathsAreUnique()).toBe(true);
        expect(windowIsContiguous()).toBe(true);
    });

    it('does not duplicate rows when a loadPrev is in flight while a newer jump lands', async () => {
        const jumpA = galleryStore.jumpTo(1500);
        const [a] = pending.splice(0, 1);
        a.resolve();
        await jumpA;

        const prev = galleryStore.loadPrev();
        const [p] = pending.splice(0, 1);
        const jumpB = galleryStore.jumpTo(1490);
        const [b] = pending.splice(0, 1);

        b.resolve();
        await jumpB;
        p.resolve();
        await prev;
        await tick();

        expect(pathsAreUnique()).toBe(true);
        expect(windowIsContiguous()).toBe(true);
    });

    it('does not duplicate rows when a loadMore lands after a newer jumpTo', async () => {
        const more = galleryStore.loadMore();
        const [m] = pending.splice(0, 1);

        const jump = galleryStore.jumpTo(2000);
        const [j] = pending.splice(0, 1);
        j.resolve();
        await jump;
        m.resolve();
        await more;
        await tick();

        expect(pathsAreUnique()).toBe(true);
        expect(windowIsContiguous()).toBe(true);
    });
});

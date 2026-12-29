import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { media, hidden } from '#lib/api/client.js';
import { hiddenStore } from '#lib/stores/hidden.svelte.js';
import { galleryStore } from '#lib/stores/gallery.svelte.js';
import { setHidden } from '#lib/utils/setHidden.js';
import { toastStore } from '#lib/stores/toast.svelte.js';
import type { MediaFile } from '#lib/api/types.js';

function file(path: string, extra: Partial<MediaFile> = {}): MediaFile {
    return {
        id: 1,
        name: path,
        path,
        parentPath: '',
        type: 'image',
        size: 1,
        modTime: '2024-06-01T12:00:00Z',
        ...extra
    };
}

let fetchMock: ReturnType<typeof vi.fn>;
const urls = () => fetchMock.mock.calls.map((c) => c[0] as string);

function respond(body: unknown, ok = true) {
    return { ok, status: ok ? 200 : 500, json: async () => body, text: async () => 'nope' };
}

beforeEach(() => {
    fetchMock = vi
        .fn()
        .mockResolvedValue(respond({ items: [file('a.jpg'), file('b.jpg')], totalItems: 2 }));
    vi.stubGlobal('fetch', fetchMock);
    hiddenStore.reset();
    galleryStore.setItems([]);
});

afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
});

describe('showHidden on browsing requests', () => {
    it('is absent by default', async () => {
        await media.list('p');
        await media.summary('p');
        await media.search('q');
        await media.suggest('q');
        expect(urls().filter((u) => u.includes('showHidden'))).toEqual([]);
    });

    it('is sent on every browsing request while showing hidden items', async () => {
        hiddenStore.toggle();
        await media.list('p');
        await media.summary('p');
        await media.search('q');
        await media.suggest('q');
        expect(urls().filter((u) => u.includes('showHidden=true'))).toHaveLength(4);
    });
});

describe('hidden API', () => {
    it('hides and unhides paths', async () => {
        await hidden.hide(['a.jpg']);
        await hidden.unhide(['a.jpg']);
        expect(fetchMock.mock.calls.map(([url, init]) => [url, init.method, init.body])).toEqual([
            ['/api/hidden', 'POST', '{"paths":["a.jpg"]}'],
            ['/api/hidden', 'DELETE', '{"paths":["a.jpg"]}']
        ]);
    });
});

describe('setHidden', () => {
    it('removes hidden items from the gallery while they are not shown', async () => {
        await galleryStore.navigate('dir1');
        const listener = vi.fn();
        const off = hiddenStore.onChange(listener);

        expect(await setHidden([file('a.jpg')], true)).toBe(true);

        expect(galleryStore.items.map((i) => i.path)).toEqual(['b.jpg']);
        expect(galleryStore.totalItems).toBe(1);
        expect(listener).toHaveBeenCalledWith(['a.jpg'], true);
        off();
    });

    it('keeps them, marked, while hidden items are shown', async () => {
        hiddenStore.toggle();
        await galleryStore.navigate('dir2');

        await setHidden([file('a.jpg')], true);
        expect(galleryStore.items.map((i) => [i.path, !!i.hidden])).toEqual([
            ['a.jpg', true],
            ['b.jpg', false]
        ]);

        await setHidden([file('a.jpg', { hidden: true })], false);
        expect(galleryStore.items.every((i) => !i.hidden)).toBe(true);
    });

    it('changes nothing and reports the failure if the request fails', async () => {
        await galleryStore.navigate('dir3');
        fetchMock.mockResolvedValue(respond({}, false));
        const error = vi.spyOn(toastStore, 'error');

        expect(await setHidden([file('a.jpg')], true)).toBe(false);
        expect(galleryStore.items).toHaveLength(2);
        expect(error).toHaveBeenCalled();
    });

    it('does not reuse listings cached under the other setting', async () => {
        await galleryStore.navigate('one');
        await galleryStore.navigate('two');
        hiddenStore.toggle();
        fetchMock.mockClear();

        await galleryStore.navigate('one');

        expect(urls()[0]).toContain('showHidden=true');
    });

    it('reload keeps the folder and type filter', async () => {
        await galleryStore.navigate('dir4');
        await galleryStore.setTypeFilter('image');
        fetchMock.mockClear();

        await galleryStore.reload();

        expect(urls()[0]).toContain('path=dir4');
        expect(urls()[0]).toContain('type=image');
        expect(galleryStore.typeFilter).toBe('image');
    });
});

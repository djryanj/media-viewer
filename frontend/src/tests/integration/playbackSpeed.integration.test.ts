/**
 * Integration: the real Lightbox and playlist page driving the real VideoPlayer
 * and speed memory. Only the network and SvelteKit's router are stubbed.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, cleanup } from '@testing-library/svelte';
import Lightbox from '#lib/components/lightbox/Lightbox.svelte';
import PlaylistPage from '../../routes/playlists/[name]/+page.svelte';
import { lightboxStore } from '#lib/stores/lightbox.svelte.js';
import { controlsStore } from '#lib/stores/controls.svelte.js';
import type { MediaFile } from '#lib/api/types.js';

const playlist = vi.hoisted(() => ({
    name: 'mix',
    path: 'mix.wpl',
    items: ['one.mp4', 'two.mp4', 'three.mp4'].map((p) => ({
        name: p,
        path: p,
        exists: true,
        mediaType: 'video' as const
    }))
}));

vi.mock('$app/navigation', () => ({ beforeNavigate: vi.fn(), goto: vi.fn() }));
vi.mock('$app/state', () => ({ page: { params: { name: 'mix' } } }));
vi.mock('hls.js', () => ({
    default: class {
        static isSupported() {
            return false;
        }
        destroy() {}
    }
}));
vi.mock('#lib/api/client.js', () => ({
    playlists: { get: vi.fn().mockResolvedValue(playlist) },
    favorites: { add: vi.fn(), remove: vi.fn() },
    tags: {
        list: vi.fn().mockResolvedValue([]),
        related: vi.fn().mockResolvedValue([])
    },
    collections: {
        list: vi.fn().mockResolvedValue([]),
        memberships: vi.fn().mockResolvedValue({})
    }
}));

function makeVideo(id: number, path: string): MediaFile {
    return {
        id,
        name: path,
        path,
        parentPath: '',
        type: 'video',
        size: 1024,
        modTime: '2024-06-01T12:00:00Z'
    };
}

const videos = playlist.items.map((item, i) => makeVideo(i + 1, item.path));

/** The player for `path`, once it has loaded its source. */
async function playing(path: string): Promise<HTMLVideoElement> {
    let video!: HTMLVideoElement;
    await vi.waitFor(() => {
        video = document.querySelector('video') as HTMLVideoElement;
        expect(video?.src).toContain(`/api/stream/${path}`);
    });
    // Stand in for the browser starting playback.
    await fireEvent.play(video);
    return video;
}

async function choose(label: string) {
    await fireEvent.click(screen.getByRole('button', { name: /^Playback speed/ }));
    await fireEvent.click(screen.getByRole('menuitemradio', { name: label }));
}

const press = (key: string) => fireEvent.keyDown(window, { key });

beforeEach(() => {
    localStorage.clear();
    lightboxStore.close();
    controlsStore.reset();
    vi.stubGlobal(
        'fetch',
        vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve({}) })
    );
});

afterEach(() => {
    cleanup();
    lightboxStore.close();
    vi.unstubAllGlobals();
});

describe('playback speed across the lightbox', () => {
    it('carries over to the next video, and each video recalls its own', async () => {
        render(Lightbox);
        lightboxStore.show(videos[0], videos);

        await playing('one.mp4');
        await choose('1.5x');

        await press('ArrowRight');
        expect((await playing('two.mp4')).playbackRate).toBe(1.5);
        await choose('1x');

        // one.mp4 was last watched at 1.5x, although two.mp4 is running at 1x.
        await press('ArrowLeft');
        expect((await playing('one.mp4')).playbackRate).toBe(1.5);

        await press('ArrowRight');
        expect((await playing('two.mp4')).playbackRate).toBe(1);

        // Never watched: takes the speed of the video just before it.
        await press('ArrowRight');
        expect((await playing('three.mp4')).playbackRate).toBe(1);
    });

    it('Escape closes the speed menu before it closes the lightbox', async () => {
        render(Lightbox);
        lightboxStore.show(videos[0], videos);
        await playing('one.mp4');

        await fireEvent.click(screen.getByRole('button', { name: /^Playback speed/ }));
        await fireEvent.keyDown(screen.getByRole('menuitemradio', { name: '1x' }), {
            key: 'Escape'
        });

        expect(screen.queryByRole('menu')).toBeNull();
        expect(lightboxStore.open).toBe(true);
    });
});

describe('playback speed in the playlist player', () => {
    it('follows playlist advance and is shared with the lightbox', async () => {
        const lightbox = render(Lightbox);
        lightboxStore.show(videos[1], videos);
        await playing('two.mp4');
        await choose('3x');
        lightboxStore.close();
        lightbox.unmount();

        render(PlaylistPage);
        const first = await playing('one.mp4');
        expect(first.playbackRate).toBe(3);
        expect(first.muted).toBe(true);
        await choose('2x');

        // two.mp4 remembers the 3x it was watched at in the lightbox.
        await fireEvent(document.querySelector('video')!, new Event('ended'));
        expect((await playing('two.mp4')).playbackRate).toBe(3);

        await press('ArrowRight');
        const third = await playing('three.mp4');
        expect(third.playbackRate).toBe(3);
        await choose('0.5x');
        expect(third.muted).toBe(false);

        await press('ArrowLeft');
        await press('ArrowLeft');
        expect((await playing('one.mp4')).playbackRate).toBe(2);
    });
});

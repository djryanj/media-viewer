import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, cleanup } from '@testing-library/svelte';
import VideoPlayer from '#lib/components/lightbox/VideoPlayer.svelte';
import { controlsStore } from '#lib/stores/controls.svelte.js';
import { needsLiteStream, rememberSpeed } from '#lib/stores/playbackSpeed.js';

interface BufferConfig {
    startPosition?: number;
    maxBufferLength?: number;
    backBufferLength?: number;
}

const hls = vi.hoisted(() => ({
    instances: [] as {
        startPosition?: number;
        config: BufferConfig;
        source?: string;
        destroyed: boolean;
    }[]
}));

vi.mock('hls.js', () => ({
    default: class Hls {
        static Events = { MANIFEST_PARSED: 'parsed', ERROR: 'error' };
        static isSupported() {
            return true;
        }
        state: (typeof hls.instances)[number];
        config: BufferConfig;
        constructor(config: BufferConfig) {
            this.config = { ...config };
            this.state = {
                startPosition: config.startPosition,
                config: this.config,
                destroyed: false
            };
            hls.instances.push(this.state);
        }
        loadSource(url: string) {
            this.state.source = url;
        }
        attachMedia() {}
        on() {}
        destroy() {
            this.state.destroyed = true;
        }
    }
}));
vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

interface Call {
    method: string;
    url: string;
    body?: { quality?: string };
}
let calls: Call[];

function stubServer(info: object, { sessions = true } = {}) {
    calls = [];
    vi.stubGlobal(
        'fetch',
        vi.fn(async (url: string, init?: RequestInit) => {
            const call: Call = { method: init?.method ?? 'GET', url };
            if (init?.body) call.body = JSON.parse(init.body as string);
            calls.push(call);
            if (url.startsWith('/api/stream-info/')) return Response.json(info);
            if (call.method === 'POST') {
                if (!sessions) return new Response('disabled', { status: 500 });
                const id = call.body?.quality === 'lite' ? 'lite1' : 'full1';
                return Response.json({
                    sessionId: id,
                    playlistUrl: `/api/hls/${id}/playlist.m3u8`
                });
            }
            return new Response(null, { status: 204 });
        })
    );
}

const posts = () => calls.filter((c) => c.method === 'POST');
const deletes = () => calls.filter((c) => c.method === 'DELETE').map((c) => c.url);
const HEAVY = { bitRate: 20_000_000, needsTranscode: false };

async function renderPlayer() {
    const result = render(VideoPlayer, { path: 'a.mp4', autoplay: false });
    const video = result.container.querySelector('video') as HTMLVideoElement;
    await vi.waitFor(() => expect(video.src !== '' || hls.instances.length > 0).toBe(true));
    return { ...result, video };
}

/** The source loads, then playback gets to `time`. */
async function watchTo(video: HTMLVideoElement, time: number) {
    await fireEvent(video, new Event('loadeddata'));
    video.currentTime = time;
}

async function choose(label: string) {
    await fireEvent.click(screen.getByRole('button', { name: /^Playback speed/ }));
    await fireEvent.click(screen.getByRole('menuitemradio', { name: label }));
}

beforeEach(() => {
    localStorage.clear();
    controlsStore.reset();
    hls.instances.length = 0;
});

afterEach(() => {
    // Unmount while the server is still stubbed: closing releases the session.
    cleanup();
    vi.unstubAllGlobals();
});

describe('needsLiteStream', () => {
    it.each([
        [20_100_000, 2, true],
        [17_000_000, 2, false],
        [9_400_000, 5, true],
        [5_000_000, 5, false],
        [80_000_000, 1, false],
        [0, 10, false]
    ])('%i bit/s at %ix → %s', (bitRate, speed, expected) => {
        expect(needsLiteStream(bitRate, speed)).toBe(expected);
    });
});

describe('VideoPlayer — lighter stream at high speed', () => {
    it('starts on the lite stream when the remembered speed needs it', async () => {
        stubServer(HEAVY);
        rememberSpeed('a.mp4', 5);
        await renderPlayer();

        expect(posts().map((c) => c.body?.quality)).toEqual(['lite']);
        expect(hls.instances[0].source).toBe('/api/hls/lite1/playlist.m3u8');
    });

    it('switches to it mid-video, keeping the position', async () => {
        stubServer(HEAVY);
        const { video } = await renderPlayer();
        await watchTo(video, 42);
        await choose('5x');

        await vi.waitFor(() => expect(hls.instances).toHaveLength(1));
        expect(hls.instances[0].startPosition).toBe(42);
        expect(video.playbackRate).toBe(5);
    });

    it('returns to the original at a lower speed and releases the encoder', async () => {
        stubServer(HEAVY);
        const { video } = await renderPlayer();
        await watchTo(video, 42);
        await choose('5x');
        await vi.waitFor(() => expect(hls.instances).toHaveLength(1));
        await watchTo(video, 90);
        await choose('1x');

        await vi.waitFor(() => expect(video.src).toContain('/api/stream/a.mp4'));
        expect(video.currentTime).toBe(90);
        expect(hls.instances[0].destroyed).toBe(true);
        expect(deletes()).toEqual(['/api/hls/lite1']);
    });

    it('does not reload between two speeds that both need it', async () => {
        stubServer(HEAVY);
        const { video } = await renderPlayer();
        await choose('5x');
        await vi.waitFor(() => expect(hls.instances).toHaveLength(1));
        await watchTo(video, 10);
        await choose('10x');

        expect(posts()).toHaveLength(1);
        expect(hls.instances).toHaveLength(1);
    });

    it('leaves a light video on the original', async () => {
        stubServer({ bitRate: 5_000_000, needsTranscode: false });
        const { video } = await renderPlayer();
        await watchTo(video, 10);
        await choose('5x');

        expect(posts()).toHaveLength(0);
        expect(video.src).toContain('/api/stream/a.mp4');
    });

    it('keeps playing the original from the same place if the server cannot transcode', async () => {
        stubServer(HEAVY, { sessions: false });
        const { video } = await renderPlayer();
        await watchTo(video, 42);
        await choose('5x');

        await vi.waitFor(() => expect(posts()).toHaveLength(1));
        await vi.waitFor(() => expect(video.src).toContain('/api/stream/a.mp4'));
        expect(video.currentTime).toBe(42);
    });

    it('moves a transcoded video from the full rendition to the lite one', async () => {
        stubServer({ bitRate: 20_000_000, needsTranscode: true });
        const { video } = await renderPlayer();
        expect(posts()[0].body?.quality).toBeUndefined();
        await watchTo(video, 30);
        await choose('3x');

        await vi.waitFor(() => expect(hls.instances).toHaveLength(2));
        expect(posts()[1].body?.quality).toBe('lite');
        expect(deletes()).toEqual(['/api/hls/full1']);
    });

    it('releases the encoder when the player closes', async () => {
        stubServer({ bitRate: 1_000_000, needsTranscode: true });
        const { unmount } = await renderPlayer();
        unmount();

        expect(deletes()).toEqual(['/api/hls/full1']);
    });
});

describe('VideoPlayer — buffer at high speed', () => {
    const LIGHT_TRANSCODE = { bitRate: 1_000_000, needsTranscode: true };

    it.each([
        [1, 30],
        [2, 30],
        [5, 75],
        [10, 150]
    ])('at %ix holds %i s of video ahead', async (speed, seconds) => {
        stubServer(LIGHT_TRANSCODE);
        rememberSpeed('a.mp4', speed);
        await renderPlayer();

        expect(hls.instances[0].config.maxBufferLength).toBe(seconds);
    });

    it('limits the video kept behind the playhead', async () => {
        stubServer(LIGHT_TRANSCODE);
        await renderPlayer();

        expect(hls.instances[0].config.backBufferLength).toBe(30);
    });

    it('resizes when the speed changes on the same stream', async () => {
        stubServer(HEAVY);
        const { video } = await renderPlayer();
        await choose('5x');
        await vi.waitFor(() => expect(hls.instances).toHaveLength(1));
        await watchTo(video, 10);
        await choose('10x');

        expect(hls.instances).toHaveLength(1);
        expect(hls.instances[0].config.maxBufferLength).toBe(150);
    });

    it("follows a speed set from the browser's own menu", async () => {
        stubServer(LIGHT_TRANSCODE);
        const { video } = await renderPlayer();
        video.playbackRate = 4;
        await fireEvent(video, new Event('ratechange'));

        expect(hls.instances[0].config.maxBufferLength).toBe(60);
    });
});

describe('VideoPlayer — repackaged files', () => {
    const BADLY_LAID_OUT = { bitRate: 5_000_000, needsTranscode: false, needsRemux: true };

    it('plays the segmented stream, saying it is preparing the video', async () => {
        stubServer(BADLY_LAID_OUT);
        await renderPlayer();

        expect(posts().map((c) => c.body?.quality)).toEqual([undefined]);
        expect(hls.instances[0].source).toBe('/api/hls/full1/playlist.m3u8');
        expect(await screen.findByText('Preparing video')).toBeTruthy();
    });

    it('falls back to the original if the server cannot make one', async () => {
        stubServer(BADLY_LAID_OUT, { sessions: false });
        const { video } = await renderPlayer();

        await vi.waitFor(() => expect(video.src).toContain('/api/stream/a.mp4'));
    });

    it('returns to it after the lighter stream', async () => {
        stubServer({ ...BADLY_LAID_OUT, bitRate: 20_000_000 });
        const { video } = await renderPlayer();
        await choose('5x');
        await vi.waitFor(() => expect(hls.instances).toHaveLength(2));
        await watchTo(video, 42);
        await choose('1x');

        await vi.waitFor(() => expect(hls.instances).toHaveLength(3));
        expect(posts().map((c) => c.body?.quality)).toEqual([undefined, 'lite', undefined]);
        expect(hls.instances[2].startPosition).toBe(42);
    });
});

describe('VideoPlayer — waiting after a seek', () => {
    const REMUX = { bitRate: 5_000_000, needsTranscode: false, needsRemux: true };
    const spinner = () => document.querySelector('.vp-loading');
    const pause = () => new Promise((resolve) => setTimeout(resolve, 450));

    /** Renders, and gets past the initial load. */
    async function playing(info: object) {
        stubServer(info);
        const { video } = await renderPlayer();
        await fireEvent(video, new Event('play'));
        expect(spinner()).toBeNull();
        return video;
    }

    it.each(['seeking', 'waiting'])('shows the spinner on a slow %s', async (event) => {
        const video = await playing(REMUX);
        await fireEvent(video, new Event(event));

        expect(await screen.findByText('Preparing video')).toBeTruthy();
    });

    it.each(['seeked', 'playing', 'canplay'])('takes it away on %s', async (event) => {
        const video = await playing(REMUX);
        await fireEvent(video, new Event('waiting'));
        await screen.findByText('Preparing video');
        await fireEvent(video, new Event(event));

        expect(spinner()).toBeNull();
    });

    it('does not flash it for a quick seek', async () => {
        const video = await playing(REMUX);
        await fireEvent(video, new Event('seeking'));
        await fireEvent(video, new Event('seeked'));
        await pause();

        expect(spinner()).toBeNull();
    });

    it('says transcoding when the server is re-encoding', async () => {
        const video = await playing({ bitRate: 1_000_000, needsTranscode: true });
        await fireEvent(video, new Event('waiting'));

        expect(await screen.findByText('Transcoding video')).toBeTruthy();
    });

    it('leaves a file played directly alone', async () => {
        stubServer({ bitRate: 5_000_000, needsTranscode: false });
        const { video } = await renderPlayer();
        await fireEvent(video, new Event('play'));
        await fireEvent(video, new Event('waiting'));
        await pause();

        expect(spinner()).toBeNull();
    });
});

describe('VideoPlayer — playback debugging', () => {
    const reports = () => calls.filter((c) => c.url.startsWith('/api/playback-debug?'));
    const PLAIN = { bitRate: 5_000_000, needsTranscode: false };

    it('shows nothing and reports nothing by default', async () => {
        stubServer(PLAIN);
        const { video, container } = await renderPlayer();
        await fireEvent(video, new Event('waiting'));

        expect(container.querySelector('[data-testid="playback-debug"]')).toBeNull();
        expect(reports()).toHaveLength(0);
    });

    it('shows statistics and reports events when the server asks for it', async () => {
        stubServer({ ...PLAIN, playbackDebug: true });
        const { video, container, unmount } = await renderPlayer();

        await vi.waitFor(() =>
            expect(container.querySelector('[data-testid="playback-debug"]')).toBeTruthy()
        );
        await fireEvent(video, new Event('waiting'));
        expect(reports().some((c) => c.url.includes('ev=waiting'))).toBe(true);

        unmount();
        expect(document.querySelector('[data-testid="playback-debug"]')).toBeNull();
    });
});

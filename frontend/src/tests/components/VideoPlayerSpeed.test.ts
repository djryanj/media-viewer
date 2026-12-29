import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/svelte';
import { tick } from 'svelte';
import VideoPlayer from '#lib/components/lightbox/VideoPlayer.svelte';
import { controlsStore } from '#lib/stores/controls.svelte.js';
import { rememberSpeed, speedFor } from '#lib/stores/playbackSpeed.js';

vi.mock('hls.js', () => ({
    default: class Hls {
        static isSupported() {
            return false;
        }
        destroy() {}
    }
}));
vi.mock('$app/navigation', () => ({ goto: vi.fn() }));

async function renderPlayer(path = 'a.mp4', props: Record<string, unknown> = {}) {
    vi.stubGlobal(
        'fetch',
        vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve({}) })
    );
    const result = render(VideoPlayer, { path, autoplay: false, ...props });
    const video = result.container.querySelector('video') as HTMLVideoElement;
    await vi.waitFor(() => expect(video.src).toContain(`/api/stream/${path}`));
    return { ...result, video };
}

const speedButton = () => screen.getByRole('button', { name: /^Playback speed/ });
const menuItem = (label: string) => screen.getByRole('menuitemradio', { name: label });
const volumeSlider = () => screen.getByRole('slider', { name: 'Volume' }) as HTMLInputElement;

async function choose(label: string) {
    await fireEvent.click(speedButton());
    await fireEvent.click(menuItem(label));
}

beforeEach(() => {
    localStorage.clear();
    controlsStore.reset();
});

afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
});

describe('VideoPlayer — speed menu', () => {
    it('shows the current speed on the button', async () => {
        await renderPlayer();
        expect(speedButton().textContent?.trim()).toBe('1x');
        expect(speedButton().getAttribute('aria-label')).toBe('Playback speed: 1x');
    });

    it('lists every speed with the current one checked', async () => {
        await renderPlayer();
        expect(screen.queryByRole('menu')).toBeNull();
        await fireEvent.click(speedButton());

        const items = screen.getAllByRole('menuitemradio');
        expect(items.map((i) => i.textContent?.trim())).toEqual([
            '0.5x',
            '0.75x',
            '1x',
            '1.25x',
            '1.5x',
            '2x',
            '3x',
            '5x',
            '10x'
        ]);
        expect(
            items.filter((i) => i.getAttribute('aria-checked') === 'true').map((i) => i.textContent)
        ).toEqual(['1x']);
    });

    it('applies the chosen speed with pitch preserved, and closes', async () => {
        const { video } = await renderPlayer();
        await choose('1.5x');

        expect(video.playbackRate).toBe(1.5);
        expect(video.defaultPlaybackRate).toBe(1.5);
        expect(video.preservesPitch).toBe(true);
        expect(speedButton().textContent?.trim()).toBe('1.5x');
        expect(screen.queryByRole('menu')).toBeNull();
    });

    it('moves with the arrow keys and closes on Escape without leaking the keys', async () => {
        await renderPlayer();
        const onKey = vi.fn();
        window.addEventListener('keydown', onKey);
        await fireEvent.click(speedButton());
        await tick();

        expect(document.activeElement).toBe(menuItem('1x'));
        await fireEvent.keyDown(document.activeElement!, { key: 'ArrowDown' });
        expect(document.activeElement).toBe(menuItem('1.25x'));
        await fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
        await fireEvent.keyDown(document.activeElement!, { key: 'ArrowUp' });
        expect(document.activeElement).toBe(menuItem('0.75x'));

        await fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
        await tick();
        expect(screen.queryByRole('menu')).toBeNull();
        expect(document.activeElement).toBe(speedButton());
        expect(onKey).not.toHaveBeenCalled();
        window.removeEventListener('keydown', onKey);
    });

    it('lets Space activate a menu item rather than toggle playback', async () => {
        const { video } = await renderPlayer();
        const play = vi.spyOn(video, 'play').mockResolvedValue(undefined);
        await fireEvent.click(speedButton());
        await tick();

        const notPrevented = await fireEvent.keyDown(document.activeElement!, { key: ' ' });
        expect(notPrevented).toBe(true);
        expect(play).not.toHaveBeenCalled();
    });

    it('a click on the video closes the menu without toggling playback', async () => {
        const { video } = await renderPlayer();
        const play = vi.spyOn(video, 'play').mockResolvedValue(undefined);
        await fireEvent.click(speedButton());
        await fireEvent.click(video);

        expect(screen.queryByRole('menu')).toBeNull();
        expect(play).not.toHaveBeenCalled();
    });

    it('keeps the controls up while open', async () => {
        const { video, container } = await renderPlayer();
        vi.useFakeTimers();
        await fireEvent.play(video);
        await fireEvent.click(speedButton());
        await vi.advanceTimersByTimeAsync(10_000);
        expect(container.querySelector('.vp-controls')!.classList.contains('visible')).toBe(true);
    });
});

describe('VideoPlayer — changing settings mid-playback', () => {
    it('does not reload the video when speed, volume or mute change', async () => {
        const { video } = await renderPlayer();
        const load = vi.spyOn(video, 'load');

        await choose('1.5x');
        await choose('5x');
        await choose('1x');
        await fireEvent.input(volumeSlider(), { target: { value: '0.5' } });
        await fireEvent.click(screen.getByRole('button', { name: 'Mute' }));
        await tick();

        expect(load).not.toHaveBeenCalled();
        expect(fetch).toHaveBeenCalledTimes(1);
    });
});

describe('VideoPlayer — speed memory', () => {
    it('starts at the speed stored for this video, not the carried-over one', async () => {
        rememberSpeed('a.mp4', 1.5);
        rememberSpeed('other.mp4', 1);
        const { video } = await renderPlayer('a.mp4');
        expect(video.playbackRate).toBe(1.5);
        expect(speedButton().textContent?.trim()).toBe('1.5x');
    });

    it('starts at the carried-over speed for a video with no memory', async () => {
        rememberSpeed('other.mp4', 2);
        const { video } = await renderPlayer('a.mp4');
        expect(video.playbackRate).toBe(2);
    });

    it('records the speed a video was watched at, even if it was inherited', async () => {
        rememberSpeed('other.mp4', 2);
        const { video } = await renderPlayer('a.mp4');
        await fireEvent.play(video);

        rememberSpeed('third.mp4', 0.5);
        expect(speedFor('a.mp4')).toBe(2);
    });

    it('makes a recalled speed the carried-over one once watched', async () => {
        rememberSpeed('a.mp4', 1.25);
        rememberSpeed('other.mp4', 2);
        const { video } = await renderPlayer('a.mp4');
        await fireEvent.play(video);
        expect(speedFor('unseen.mp4')).toBe(1.25);
    });

    it('applies the new video’s speed when the path changes', async () => {
        rememberSpeed('b.mp4', 0.75);
        rememberSpeed('a.mp4', 2);
        const { video, rerender } = await renderPlayer('a.mp4');
        expect(video.playbackRate).toBe(2);

        await rerender({ path: 'b.mp4', autoplay: false });
        await vi.waitFor(() => expect(video.src).toContain('b.mp4'));
        expect(video.playbackRate).toBe(0.75);
    });
});

describe('VideoPlayer — audio at high speed', () => {
    it.each(['3x', '5x', '10x'])('switches audio off at %s', async (label) => {
        const { video } = await renderPlayer();
        await choose(label);

        expect(video.muted).toBe(true);
        const mute = screen.getByRole('button', { name: /audio off at 3x and above/i });
        expect((mute as HTMLButtonElement).disabled).toBe(true);
        expect(volumeSlider().disabled).toBe(true);
    });

    it('restores audio below 3x and leaves the saved preference alone', async () => {
        const { video } = await renderPlayer();
        await choose('5x');
        expect(localStorage.getItem('playerMuted')).not.toBe('true');

        await choose('2x');
        expect(video.muted).toBe(false);
        expect(volumeSlider().disabled).toBe(false);
        expect(screen.getByRole('button', { name: 'Mute' })).toBeTruthy();
    });

    it('stays muted below 3x if the user had muted', async () => {
        const { video } = await renderPlayer();
        await fireEvent.click(screen.getByRole('button', { name: 'Mute' }));
        await choose('3x');
        await choose('1x');
        expect(video.muted).toBe(true);
    });

    it('starts muted when the recalled speed is 3x or above', async () => {
        rememberSpeed('a.mp4', 10);
        const { video } = await renderPlayer('a.mp4');
        expect(video.muted).toBe(true);
    });

    it('mutes if the speed is raised outside the player controls', async () => {
        const { video } = await renderPlayer();
        video.playbackRate = 4;
        await fireEvent(video, new Event('ratechange'));
        expect(video.muted).toBe(true);
    });
});

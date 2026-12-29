import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import {
    PLAYBACK_SPEEDS,
    MAX_REMEMBERED_VIDEOS,
    isAudioOffSpeed,
    rememberSpeed,
    speedFor
} from '#lib/stores/playbackSpeed.js';

describe('playback speed memory', () => {
    beforeEach(() => {
        localStorage.clear();
    });

    afterEach(() => {
        vi.restoreAllMocks();
    });

    it('offers exactly the supported speeds, slowest first', () => {
        expect(PLAYBACK_SPEEDS).toEqual([0.5, 0.75, 1, 1.25, 1.5, 2, 3, 5, 10]);
    });

    it('switches audio off at 3x and above only', () => {
        expect(PLAYBACK_SPEEDS.filter(isAudioOffSpeed)).toEqual([3, 5, 10]);
    });

    it('starts at 1x with nothing stored', () => {
        expect(speedFor('a.mp4')).toBe(1);
    });

    it('carries the last watched speed over to a video with no memory', () => {
        rememberSpeed('a.mp4', 1.5);
        expect(speedFor('b.mp4')).toBe(1.5);
    });

    it('prefers the speed stored for a video over the carried-over one', () => {
        rememberSpeed('a.mp4', 1.5);
        rememberSpeed('b.mp4', 1);
        expect(speedFor('a.mp4')).toBe(1.5);

        rememberSpeed('a.mp4', 1.5);
        expect(speedFor('b.mp4')).toBe(1);
    });

    it('ignores stored values that are not a supported speed', () => {
        localStorage.setItem('playerSpeed', '42');
        localStorage.setItem('playerSpeedByPath', JSON.stringify([['a.mp4', -1]]));
        expect(speedFor('a.mp4')).toBe(1);
    });

    it.each(['not json', '{}', 'null', '[1,2]'])('survives corrupt storage: %s', (raw) => {
        localStorage.setItem('playerSpeedByPath', raw);
        expect(speedFor('a.mp4')).toBe(1);
        rememberSpeed('a.mp4', 2);
        expect(speedFor('a.mp4')).toBe(2);
    });

    it('drops the least recently watched video once the cap is reached', () => {
        const entries = Array.from({ length: MAX_REMEMBERED_VIDEOS }, (_, i) => [`v${i}.mp4`, 2]);
        localStorage.setItem('playerSpeedByPath', JSON.stringify(entries));

        rememberSpeed('v0.mp4', 2); // watched again, so no longer the oldest
        rememberSpeed('new.mp4', 0.5);

        const stored = new Map<string, number>(
            JSON.parse(localStorage.getItem('playerSpeedByPath')!)
        );
        expect(stored.size).toBe(MAX_REMEMBERED_VIDEOS);
        expect(stored.has('v1.mp4')).toBe(false);
        expect(stored.has('v0.mp4')).toBe(true);
        expect(stored.has('new.mp4')).toBe(true);
    });

    it('still carries the speed over when storage is unavailable', () => {
        vi.spyOn(localStorage, 'getItem').mockImplementation(() => {
            throw new Error('denied');
        });
        vi.spyOn(localStorage, 'setItem').mockImplementation(() => {
            throw new Error('denied');
        });
        expect(() => rememberSpeed('a.mp4', 1.25)).not.toThrow();
        expect(speedFor('b.mp4')).toBe(1.25);
    });
});

/**
 * Video playback speed memory, persisted in localStorage.
 *
 * Two things are remembered: the speed of the last video watched, which carries
 * over to videos never seen before, and the speed each video was last watched
 * at, which wins over the carried-over one.
 */

export const PLAYBACK_SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 2, 3, 5, 10] as const;

/** Audio is switched off at this speed and above. */
export const AUDIO_OFF_SPEED = 3;

/** Above this data rate, in bits per second, sped-up playback gets the lighter stream. */
export const LITE_STREAM_RATE = 40_000_000;

/** Cap on per-video entries; the least recently watched are dropped first. */
export const MAX_REMEMBERED_VIDEOS = 2000;

const CURRENT_KEY = 'playerSpeed';
const BY_PATH_KEY = 'playerSpeedByPath';

/** Carries the speed between videos when localStorage is unavailable. */
let fallbackSpeed = 1;

export function isAudioOffSpeed(speed: number): boolean {
    return speed >= AUDIO_OFF_SPEED;
}

/**
 * Whether playing a video of this bit rate at `speed` needs more data than the
 * network can be relied on to deliver. Normal speed always plays the original.
 */
export function needsLiteStream(bitRate: number | undefined, speed: number): boolean {
    return speed > 1 && (bitRate ?? 0) * speed > LITE_STREAM_RATE;
}

function isSupported(speed: unknown): speed is number {
    return (PLAYBACK_SPEEDS as readonly unknown[]).includes(speed);
}

function currentSpeed(): number {
    try {
        const stored = Number(localStorage.getItem(CURRENT_KEY));
        return isSupported(stored) ? stored : 1;
    } catch {
        return fallbackSpeed;
    }
}

/** Entries are [path, speed], oldest first. */
function loadByPath(): Map<string, number> {
    try {
        return new Map(JSON.parse(localStorage.getItem(BY_PATH_KEY) ?? '[]'));
    } catch {
        return new Map();
    }
}

/** The speed a video should start at. */
export function speedFor(path: string): number {
    const stored = loadByPath().get(path);
    return isSupported(stored) ? stored : currentSpeed();
}

/** Record that `path` is being watched at `speed`. */
export function rememberSpeed(path: string, speed: number): void {
    fallbackSpeed = speed;

    const byPath = loadByPath();
    // Re-inserting moves the entry to the newest end.
    byPath.delete(path);
    byPath.set(path, speed);
    for (const oldest of byPath.keys()) {
        if (byPath.size <= MAX_REMEMBERED_VIDEOS) break;
        byPath.delete(oldest);
    }

    try {
        localStorage.setItem(CURRENT_KEY, String(speed));
        localStorage.setItem(BY_PATH_KEY, JSON.stringify([...byPath]));
    } catch {
        /* storage full or blocked: the speed still applies for this visit */
    }
}

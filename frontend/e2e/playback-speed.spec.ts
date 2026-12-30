import { test, expect, type Page } from '@playwright/test';
import { STORAGE_STATE } from './global-setup';

// Needs the sample library: run-with-test-server.sh writes sample-playlist.wpl
// into MEDIA_DIR. Tests skip themselves when there is no media.

test.use({ storageState: STORAGE_STATE });

// The ephemeral server indexes the library in the background, and the videos
// are played for real.
test.setTimeout(90_000);

const video = (page: Page) => page.locator('video.vp-video');
const speedButton = (page: Page) => page.getByRole('button', { name: /^Playback speed/ });

/**
 * The player swaps to a lighter stream when bit rate x speed is high, and CI's
 * samples differ widely in bit rate, so each test that cares states its own.
 */
async function reportBitRate(page: Page, bitRate: number) {
    await page.route('**/api/stream-info/**', async (route) => {
        const response = await route.fetch();
        await route.fulfill({ response, json: { ...(await response.json()), bitRate } });
    });
}

async function openPlaylist(page: Page): Promise<boolean> {
    const res = await page.request.get('/api/playlists/sample-playlist');
    if (!res.ok()) return false;
    await page.goto('/playlists/sample-playlist');
    await expect(video(page)).toBeVisible({ timeout: 15_000 });
    return true;
}

/**
 * Waits until the player is showing playlist item `n` and it is playing. The
 * video is set to loop: CI's samples are only a few seconds long, and at high
 * speed would otherwise end and advance the playlist mid-test.
 */
async function playingItem(page: Page, n: number) {
    await expect(video(page)).toHaveAttribute('src', new RegExp(`sample_video_0${n}`));
    await video(page).evaluate((v: HTMLVideoElement) => (v.loop = true));
    await expect
        .poll(() => video(page).evaluate((v: HTMLVideoElement) => !v.paused && v.readyState >= 3))
        .toBe(true);
}

/** Controls auto-hide during playback; pointer movement brings them back. */
async function revealControls(page: Page) {
    const box = (await page.locator('.vp').boundingBox())!;
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 3);
    await page.mouse.move(box.x + box.width / 2 + 10, box.y + box.height / 3);
    await expect(page.locator('.vp-controls')).toHaveClass(/visible/);
}

async function choose(page: Page, label: string) {
    await revealControls(page);
    await speedButton(page).click();
    await page.getByRole('menuitemradio', { name: label, exact: true }).click();
    await expect(speedButton(page)).toHaveText(label);
}

const state = (page: Page) =>
    video(page).evaluate((v: HTMLVideoElement) => ({
        rate: v.playbackRate,
        muted: v.muted,
        preservesPitch: v.preservesPitch
    }));

/** Media seconds played per wall-clock second, over `ms`, across loop wraps. */
async function measuredRate(page: Page, ms: number): Promise<number> {
    return video(page).evaluate(
        (v: HTMLVideoElement, duration) =>
            new Promise<number>((resolve) => {
                let last = v.currentTime;
                let played = 0;
                const startedAt = performance.now();
                const sample = () => {
                    const step = v.currentTime - last;
                    played += step < 0 ? step + v.duration : step;
                    last = v.currentTime;
                };
                const timer = setInterval(sample, 100);
                setTimeout(() => {
                    clearInterval(timer);
                    sample();
                    resolve(played / ((performance.now() - startedAt) / 1000));
                }, duration);
            }),
        ms
    );
}

test('@smoke @video speed carries over, and each video recalls its own after a reload', async ({
    page
}) => {
    if (!(await openPlaylist(page))) test.skip();

    await playingItem(page, 1);
    await choose(page, '1.5x');

    await page.keyboard.press('ArrowRight');
    await playingItem(page, 2);
    expect((await state(page)).rate).toBe(1.5);
    await choose(page, '1x');

    await page.keyboard.press('ArrowLeft');
    await playingItem(page, 1);
    expect((await state(page)).rate).toBe(1.5);

    await page.reload();
    await playingItem(page, 1);
    expect((await state(page)).rate).toBe(1.5);
    await page.keyboard.press('ArrowRight');
    await playingItem(page, 2);
    expect((await state(page)).rate).toBe(1);

    // Never watched: takes the speed of the video just before it.
    await page.keyboard.press('ArrowRight');
    await playingItem(page, 3);
    expect((await state(page)).rate).toBe(1);
});

test('@smoke @video the video really plays faster, with audio off from 3x', async ({ page }) => {
    // Low enough to stay on the original file at every speed used here.
    await reportBitRate(page, 1_000_000);
    if (!(await openPlaylist(page))) test.skip();
    // Item 2 has an audio track.
    await playingItem(page, 1);
    await page.keyboard.press('ArrowRight');
    await playingItem(page, 2);

    // Changing speed mid-playback must not restart the video.
    await expect
        .poll(() => video(page).evaluate((v: HTMLVideoElement) => v.currentTime))
        .toBeGreaterThan(2);
    await video(page).evaluate((v: HTMLVideoElement) => {
        v.addEventListener('emptied', () => (v.dataset.reloaded = 'true'));
    });

    await choose(page, '2x');
    expect(await state(page)).toEqual({ rate: 2, muted: false, preservesPitch: true });
    const double = await measuredRate(page, 2000);
    expect(double).toBeGreaterThan(1.6);
    expect(double).toBeLessThan(2.4);

    await choose(page, '5x');
    expect(await state(page)).toEqual({ rate: 5, muted: true, preservesPitch: true });
    await expect(page.getByRole('button', { name: /audio off at 3x/i })).toBeDisabled();
    await expect(page.getByRole('slider', { name: 'Volume' })).toBeDisabled();
    expect(await measuredRate(page, 2000)).toBeGreaterThan(4);

    await choose(page, '0.5x');
    expect(await state(page)).toEqual({ rate: 0.5, muted: false, preservesPitch: true });
    await expect(page.getByRole('button', { name: 'Mute' })).toBeEnabled();
    await expect(video(page)).not.toHaveAttribute('data-reloaded', 'true');
});

test('@smoke @video a high bit rate video gets a lighter stream at high speed', async ({
    page
}) => {
    await reportBitRate(page, 20_000_000);
    if (!(await openPlaylist(page))) test.skip();
    await playingItem(page, 1);
    await page.keyboard.press('ArrowRight');
    await playingItem(page, 2);
    const position = () => video(page).evaluate((v: HTMLVideoElement) => v.currentTime);
    await expect.poll(position).toBeGreaterThan(2);
    // Paused, so the short sample cannot run out while the stream is swapped.
    await video(page).evaluate((v: HTMLVideoElement) => v.pause());
    const before = await position();

    const ready = () =>
        video(page).evaluate((v: HTMLVideoElement) => v.paused && v.readyState >= 2);
    await choose(page, '5x');
    // hls.js feeds the element through a MediaSource.
    await expect(video(page)).toHaveAttribute('src', /^blob:/);
    await expect.poll(ready, { timeout: 30_000 }).toBe(true);
    expect(Math.abs((await position()) - before)).toBeLessThan(0.5);

    await video(page).evaluate((v: HTMLVideoElement) => {
        v.loop = true;
        return v.play();
    });
    // Let the encoder finish, so the rate measured is the player's.
    await expect
        .poll(
            () =>
                video(page).evaluate((v: HTMLVideoElement) =>
                    v.buffered.length ? v.duration - v.buffered.end(v.buffered.length - 1) : 1e9
                ),
            { timeout: 30_000 }
        )
        .toBeLessThan(0.5);
    expect(await measuredRate(page, 2000)).toBeGreaterThan(4);

    await video(page).evaluate((v: HTMLVideoElement) => v.pause());
    const after = await position();
    await choose(page, '1x');
    await expect(video(page)).toHaveAttribute('src', /sample_video_02/);
    await expect.poll(ready).toBe(true);
    expect(Math.abs((await position()) - after)).toBeLessThan(0.5);
});

test('@smoke @video in the lightbox the menu works from the keyboard', async ({ page }) => {
    const item = page.locator('[data-type="video"]').first();
    for (let attempt = 0; attempt < 15; attempt++) {
        await page.goto('/');
        await page.waitForLoadState('load');
        await page
            .getByRole('group', { name: /filter by type/i })
            .getByRole('button', { name: 'Videos', exact: true })
            .click();
        if (await item.isVisible({ timeout: 2000 }).catch(() => false)) break;
        await page.waitForTimeout(2000);
    }
    if (!(await item.isVisible().catch(() => false))) test.skip();
    await item.click();
    const lightbox = page.locator('.lightbox');
    await expect(lightbox).toBeVisible();

    await revealControls(page);
    await speedButton(page).focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('menuitemradio', { name: '1x', exact: true })).toBeFocused();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Space');
    await expect(speedButton(page)).toHaveText('1.5x');
    expect((await state(page)).rate).toBe(1.5);

    await choose(page, '0.5x');
    await choose(page, '10x');

    // Escape closes the menu first, and only then the lightbox.
    await page.keyboard.press('Enter');
    await page.keyboard.press('Escape');
    await expect(page.getByRole('menu')).toHaveCount(0);
    await expect(lightbox).toBeVisible();
});

for (const [orientation, viewport] of [
    ['portrait', { width: 390, height: 844 }],
    ['landscape', { width: 844, height: 390 }]
] as const) {
    test.describe(`touch, ${orientation}`, () => {
        test.use({ hasTouch: true, isMobile: true, viewport });

        test(`@smoke @video every speed is reachable by tap in ${orientation}`, async ({
            page
        }) => {
            if (!(await openPlaylist(page))) test.skip();
            await playingItem(page, 1);

            // A tap on a hidden-controls surface toggles them; pause so they stay.
            await video(page).evaluate((v: HTMLVideoElement) => v.pause());
            await speedButton(page).tap();

            const menu = page.getByRole('menu');
            const box = (await menu.boundingBox())!;
            expect(box.y).toBeGreaterThanOrEqual(0);
            expect(box.x).toBeGreaterThanOrEqual(0);
            expect(box.x + box.width).toBeLessThanOrEqual(viewport.width);

            await page.getByRole('menuitemradio', { name: '10x', exact: true }).tap();
            await expect(speedButton(page)).toHaveText('10x');
            expect((await state(page)).rate).toBe(10);
        });
    });
}

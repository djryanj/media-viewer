import { test, expect } from '@playwright/test';
import { STORAGE_STATE } from './global-setup';

// Needs a library with videos (MEDIA_DIR=./sample-media locally; CI provides one).
// Skips itself when the gallery has no video to open.

test.use({ storageState: STORAGE_STATE });

// The ephemeral server indexes the library in the background.
test.setTimeout(90_000);

test('@smoke @video toggling loop does not restart the video', async ({ page }) => {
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

    const video = page.locator('video.vp-video');
    const read = () =>
        video.evaluate((v: HTMLVideoElement) => ({ time: v.currentTime, loop: v.loop }));
    await expect.poll(async () => (await read()).time, { timeout: 15_000 }).toBeGreaterThan(0);

    // Park the video mid-way: CI's samples are too short to leave playing. A
    // reload would send it back to the start and resume it.
    await video.evaluate(async (v: HTMLVideoElement) => {
        v.pause();
        const seeked = new Promise((resolve) => v.addEventListener('seeked', resolve));
        v.currentTime = v.duration / 2;
        await seeked;
        v.addEventListener('emptied', () => (v.dataset.reloaded = 'true'));
    });
    const parked = (await read()).time;

    for (let toggle = 0; toggle < 2; toggle++) {
        const before = await read();
        await page.keyboard.press('l');
        await expect.poll(async () => (await read()).loop).toBe(!before.loop);
        // Give a reload, if one were going to happen, time to show.
        await page.waitForTimeout(500);
        expect((await read()).time).toBe(parked);
    }
    await expect(video).not.toHaveAttribute('data-reloaded', 'true');
});

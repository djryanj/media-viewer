import { randomUUID } from 'node:crypto';
import { test, expect, type Page } from '@playwright/test';
import { STORAGE_STATE } from './global-setup';

test.use({ storageState: STORAGE_STATE });

/** Creates a collection from the first three media files; returns its id and paths. */
async function createCollection(page: Page, name: string) {
    const res = await page.request.get('/api/media?limit=3&sort=name&order=asc');
    const data = (await res.json()) as { items?: { path: string }[] };
    const paths = (data.items ?? []).map((m) => m.path);
    test.skip(paths.length < 3, 'needs at least 3 media files in the library');
    // Names must be unique on the server, and tests can run in parallel copies.
    const created = await page.request.post('/api/collections', {
        data: { name: `${name} ${randomUUID()}`, paths }
    });
    expect(created.ok()).toBeTruthy();
    const { id } = (await created.json()) as { id: number };
    return { id, paths };
}

const gridOrder = (page: Page) =>
    page
        .locator('.gallery-item')
        .evaluateAll((els) => els.map((e) => (e as HTMLElement).dataset.path));

async function serverOrder(page: Page, id: number) {
    const res = await page.request.get(`/api/collections/${id}`);
    const body = (await res.json()) as { items: { path: string }[] };
    return body.items.map((i) => i.path);
}

async function center(page: Page, index: number) {
    const box = await page.locator('.gallery-item').nth(index).boundingBox();
    if (!box) throw new Error(`item ${index} has no bounding box`);
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

test('@smoke @collections dragging an item with the mouse reorders the collection and persists it', async ({
    page
}) => {
    const { id, paths } = await createCollection(page, 'e2e reorder (mouse)');
    try {
        await page.goto(`/collections/${id}`);
        await expect(page.locator('.gallery-item')).toHaveCount(3);
        expect(await gridOrder(page)).toEqual(paths);

        const from = await center(page, 0);
        const to = await center(page, 2);
        await page.mouse.move(from.x, from.y);
        await page.mouse.down();
        await page.mouse.move(from.x + 20, from.y + 5, { steps: 4 });
        await page.mouse.move(to.x, to.y, { steps: 10 });
        await page.mouse.up();

        const expected = [paths[1], paths[2], paths[0]];
        await expect.poll(() => gridOrder(page)).toEqual(expected);
        // Saved without pressing anything, and still there after a reload.
        await expect.poll(() => serverOrder(page, id)).toEqual(expected);
        await page.reload();
        await expect(page.locator('.gallery-item')).toHaveCount(3);
        expect(await gridOrder(page)).toEqual(expected);
        // The drag must not have opened the lightbox.
        await expect(page.locator('[role="dialog"][aria-modal="true"]')).toHaveCount(0);
    } finally {
        await page.request.delete(`/api/collections/${id}`);
    }
});

test.describe('touch', () => {
    test.use({ hasTouch: true });

    test('@smoke @collections press-hold-drag with a finger reorders the collection', async ({
        page
    }) => {
        const { id, paths } = await createCollection(page, 'e2e reorder (touch)');
        try {
            await page.goto(`/collections/${id}`);
            await expect(page.locator('.gallery-item')).toHaveCount(3);

            const cdp = await page.context().newCDPSession(page);
            const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', x?: number, y?: number) =>
                cdp.send('Input.dispatchTouchEvent', {
                    type,
                    touchPoints: type === 'touchEnd' ? [] : [{ x: x!, y: y! }]
                });

            const from = await center(page, 0);
            const to = await center(page, 2);
            await touch('touchStart', from.x, from.y);
            await page.waitForTimeout(450); // hold: lifts the item
            await expect(page.locator('.gallery-item').first()).toHaveAttribute(
                'data-sort-ready',
                ''
            );
            const steps = 8;
            for (let i = 1; i <= steps; i++) {
                await touch(
                    'touchMove',
                    from.x + ((to.x - from.x) * i) / steps,
                    from.y + ((to.y - from.y) * i) / steps
                );
            }
            await touch('touchEnd');

            const expected = [paths[1], paths[2], paths[0]];
            await expect.poll(() => gridOrder(page)).toEqual(expected);
            await expect.poll(() => serverOrder(page, id)).toEqual(expected);
            await expect(page.locator('[role="dialog"][aria-modal="true"]')).toHaveCount(0);
        } finally {
            await page.request.delete(`/api/collections/${id}`);
        }
    });

    test('@smoke @collections a quick swipe scrolls instead of reordering', async ({ page }) => {
        const { id, paths } = await createCollection(page, 'e2e reorder (swipe)');
        try {
            await page.goto(`/collections/${id}`);
            await expect(page.locator('.gallery-item')).toHaveCount(3);
            const cdp = await page.context().newCDPSession(page);
            const from = await center(page, 0);
            const to = await center(page, 2);
            const send = (type: string, x?: number, y?: number) =>
                cdp.send('Input.dispatchTouchEvent', {
                    type,
                    touchPoints: type === 'touchEnd' ? [] : [{ x: x!, y: y! }]
                });
            await send('touchStart', from.x, from.y);
            for (let i = 1; i <= 6; i++) {
                await send('touchMove', from.x + ((to.x - from.x) * i) / 6, from.y + 20 * i);
            }
            await send('touchEnd');
            await page.waitForTimeout(300);
            expect(await gridOrder(page)).toEqual(paths);
            expect(await serverOrder(page, id)).toEqual(paths);
        } finally {
            await page.request.delete(`/api/collections/${id}`);
        }
    });
});

import { test, expect, type Page } from '@playwright/test';
import { STORAGE_STATE } from './global-setup';

// Needs a library with media (MEDIA_DIR=./sample-media locally; CI provides one).
// Hidden state is shared by the whole test server, so this spec only ever hides
// one folder that no other spec opens by name, and always unhides it again.

test.use({ storageState: STORAGE_STATE });
test.describe.configure({ mode: 'serial' });
test.setTimeout(90_000);

/** A root folder to hide, chosen from what the library has. */
async function findFolder(page: Page): Promise<{ path: string; child: string } | null> {
    for (let attempt = 0; attempt < 15; attempt++) {
        const root = await page.request.get('/api/files?pageSize=500&type=folder');
        const { items } = (await root.json()) as { items: { path: string; type: string }[] };
        // The last folder by name, to stay out of other specs' way.
        for (const folder of items.filter((i) => i.type === 'folder').reverse()) {
            const inside = await page.request.get(
                `/api/files?path=${encodeURIComponent(folder.path)}`
            );
            const listing = (await inside.json()) as { items: { path: string; type: string }[] };
            const child = listing.items.find((i) => i.type !== 'folder');
            if (child) return { path: folder.path, child: child.path };
        }
        await page.waitForTimeout(2000);
    }
    return null;
}

const tile = (page: Page, path: string) => page.locator(`.gallery-item[data-path="${path}"]`);
const toggle = (page: Page) => page.getByRole('button', { name: 'Show hidden items' });

/** Long press opens the context menu. */
async function openMenu(page: Page, path: string) {
    await tile(page, path).scrollIntoViewIfNeeded();
    await tile(page, path).hover();
    await page.mouse.down();
    await expect(page.getByRole('dialog', { name: /^Options for/ })).toBeVisible();
    await page.mouse.up();
}

let folder: { path: string; child: string } | null = null;

test.afterEach(async ({ page }) => {
    if (folder) await page.request.delete('/api/hidden', { data: { paths: [folder.path] } });
});

test('@smoke @gallery a hidden folder can be revealed and unhidden', async ({ page }) => {
    folder = await findFolder(page);
    if (!folder) test.skip();
    const { path, child } = folder!;

    await page.goto('/');
    await expect(tile(page, path)).toBeVisible({ timeout: 15_000 });

    await openMenu(page, path);
    await page.getByRole('button', { name: 'Hide', exact: true }).click();
    await expect(tile(page, path)).toHaveCount(0);

    // Stays hidden after a reload, and so does what is inside it.
    await page.reload();
    await expect(page.locator('.gallery-item').first()).toBeVisible();
    await expect(tile(page, path)).toHaveCount(0);
    await page.goto(`/?path=${encodeURIComponent(path)}`);
    await expect(page.getByRole('group', { name: /filter by type/i })).toBeVisible();
    await expect(tile(page, child)).toHaveCount(0);
    const found = await page.request.get(`/api/search?q=${encodeURIComponent(path)}&pageSize=200`);
    const { items } = (await found.json()) as { items: { path: string }[] };
    expect(items.map((i) => i.path).filter((p) => p === path || p.startsWith(`${path}/`))).toEqual(
        []
    );

    // Show it, dimmed, and bring it back.
    await page.goto('/');
    await toggle(page).click();
    await expect(tile(page, path)).toHaveClass(/hidden-item/);
    await openMenu(page, path);
    await page.getByRole('button', { name: 'Unhide', exact: true }).click();
    await expect(tile(page, path)).not.toHaveClass(/hidden-item/);

    await toggle(page).click();
    await expect(tile(page, path)).toBeVisible();
});

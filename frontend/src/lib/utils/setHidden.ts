import { hidden as hiddenApi } from '#lib/api/client.js';
import { galleryStore } from '#lib/stores/gallery.svelte.js';
import { hiddenStore } from '#lib/stores/hidden.svelte.js';
import { toastStore } from '#lib/stores/toast.svelte.js';
import type { MediaFile } from '#lib/api/types.js';

/** Hide or unhide items and update what is on screen. Returns false on failure. */
export async function setHidden(items: MediaFile[], hide: boolean): Promise<boolean> {
    const paths = items.map((i) => i.path);
    if (!paths.length) return false;
    try {
        await (hide ? hiddenApi.hide(paths) : hiddenApi.unhide(paths));
    } catch {
        toastStore.error(hide ? 'Failed to hide' : 'Failed to unhide');
        return false;
    }
    galleryStore.applyHidden(paths, hide);
    hiddenStore.notify(paths, hide);
    toastStore.success(`${hide ? 'Hid' : 'Unhid'} ${paths.length} item(s)`);
    return true;
}

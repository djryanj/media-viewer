/**
 * Whether hidden items are being shown, and notice of changes to what is hidden.
 *
 * Deliberately not persisted: after a reload the library is decluttered again.
 */

type Listener = (paths: string[], hidden: boolean) => void;

function createHiddenStore() {
    let show = $state(false);
    const listeners = new Set<Listener>();

    return {
        get show() {
            return show;
        },
        toggle() {
            show = !show;
        },
        reset() {
            show = false;
        },
        /** For pages that keep their own item list. Returns an unsubscribe. */
        onChange(listener: Listener) {
            listeners.add(listener);
            return () => {
                listeners.delete(listener);
            };
        },
        notify(paths: string[], hidden: boolean) {
            listeners.forEach((listener) => listener(paths, hidden));
        }
    };
}

export const hiddenStore = createHiddenStore();

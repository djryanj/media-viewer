/**
 * Toast notification store.
 */

type ToastVariant = 'success' | 'error' | 'info';

export type ToastAction = {
    label: string;
    onclick: () => void | Promise<void>;
};

type Toast = {
    id: number;
    message: string;
    variant: ToastVariant;
    action?: ToastAction;
};

function createToastStore() {
    let toasts = $state<Toast[]>([]);
    let nextId = 0;

    return {
        get toasts() {
            return toasts;
        },

        show(
            message: string,
            variant: ToastVariant = 'info',
            duration = 3500,
            action?: ToastAction
        ) {
            const id = ++nextId;
            toasts = [...toasts, { id, message, variant, action }];
            setTimeout(() => this.dismiss(id), duration);
        },

        /** `action` adds a button (e.g. Undo); such toasts stay a little longer. */
        success(message: string, options?: { action?: ToastAction }) {
            this.show(message, 'success', options?.action ? 8000 : 3500, options?.action);
        },

        error(message: string) {
            this.show(message, 'error', 5000);
        },

        dismiss(id: number) {
            toasts = toasts.filter((t) => t.id !== id);
        }
    };
}

export const toastStore = createToastStore();

/**
 * Pointer-events drag-to-reorder, as a Svelte action.
 *
 * HTML5 drag-and-drop (`draggable`, `ondragstart`, ...) does not fire on touch
 * screens, so this implements reordering with pointer events instead, which work
 * the same for mouse, pen and touch:
 *
 *  - mouse/pen: press and move a few pixels to pick an item up.
 *  - touch: press and *hold* (~300ms) to lift the item, then move. Moving before
 *    the hold completes is left to the browser, so the list still scrolls.
 *    Holding still is left alone too, so a long-press menu still works.
 *
 * While dragging, the picked-up item follows the pointer (CSS transform) and the
 * item underneath gets `data-sort-over`; style them with CSS:
 *
 *   [data-sort-ready]  touch: lifted, waiting for movement
 *   [data-sorting]     the item being dragged
 *   [data-sort-over]   the current drop target
 *
 * On release the action calls `onreorder(from, to)` with indices into the items
 * matching `itemSelector` (DOM order). It does not reorder the DOM itself; the
 * caller updates its data and re-renders.
 */

export interface SortableOptions {
    /** CSS selector for the draggable items, relative to the action node. */
    itemSelector: string;
    /** Called on drop with the dragged item's index and the target's index. */
    onreorder: (from: number, to: number) => void;
    /** Set to false to switch reordering off (e.g. while selecting items). */
    enabled?: boolean;
    /** Called once when a drag actually begins (after the thresholds). */
    onstart?: () => void;
    /** Called when a drag that began has ended (dropped or cancelled). */
    onend?: () => void;
    /** Return false to refuse to start a drag (e.g. a menu is open). */
    canStart?: () => boolean;
    /** Touch hold needed before an item can be lifted. Default 300ms. */
    holdMs?: number;
}

const MOUSE_THRESHOLD = 5;
const TOUCH_SCROLL_THRESHOLD = 8;
const EDGE = 48;
const SCROLL_STEP = 14;
const INTERACTIVE = 'button, a, input, textarea, select, [data-no-sort]';

interface Session {
    pointerId: number;
    touch: boolean;
    item: HTMLElement;
    startX: number;
    startY: number;
    x: number;
    y: number;
    ready: boolean;
    dragging: boolean;
    scrolledX: number;
    scrolledY: number;
    over: HTMLElement | null;
    timer: ReturnType<typeof setTimeout> | null;
}

function scrollableAncestors(node: HTMLElement): HTMLElement[] {
    const out: HTMLElement[] = [];
    for (let el: HTMLElement | null = node; el; el = el.parentElement) {
        const cs = getComputedStyle(el);
        const y = /(auto|scroll)/.test(cs.overflowY) && el.scrollHeight > el.clientHeight;
        const x = /(auto|scroll)/.test(cs.overflowX) && el.scrollWidth > el.clientWidth;
        if (x || y) out.push(el);
    }
    const root = document.scrollingElement as HTMLElement | null;
    if (root && !out.includes(root)) out.push(root);
    return out;
}

export function sortable(node: HTMLElement, initial: SortableOptions) {
    let opts = initial;
    let session: Session | null = null;
    let raf = 0;

    const items = () => Array.from(node.querySelectorAll<HTMLElement>(opts.itemSelector));
    const enabled = () => opts.enabled !== false;

    function itemFrom(target: EventTarget | null): HTMLElement | null {
        if (!(target instanceof Element)) return null;
        const item = target.closest<HTMLElement>(opts.itemSelector);
        return item && node.contains(item) ? item : null;
    }

    function setOver(next: HTMLElement | null) {
        if (session?.over === next) return;
        session?.over?.removeAttribute('data-sort-over');
        if (session) session.over = next;
        next?.setAttribute('data-sort-over', '');
    }

    function applyTransform() {
        if (!session) return;
        const dx = session.x - session.startX + session.scrolledX;
        const dy = session.y - session.startY + session.scrolledY;
        session.item.style.transform = `translate(${dx}px, ${dy}px)`;
    }

    function hitTest() {
        if (!session) return;
        const under = document.elementFromPoint(session.x, session.y);
        const target = itemFrom(under);
        setOver(target && target !== session.item ? target : null);
    }

    // ── Edge auto-scroll, so long lists can be reordered across the viewport ──
    function autoscroll() {
        raf = 0;
        if (!session?.dragging) return;
        let moved = false;
        for (const el of scrollableAncestors(node)) {
            const isRoot = el === document.scrollingElement;
            const r = isRoot
                ? { left: 0, top: 0, right: innerWidth, bottom: innerHeight }
                : el.getBoundingClientRect();
            const beforeX = el.scrollLeft;
            const beforeY = el.scrollTop;
            if (session.y < r.top + EDGE) el.scrollTop -= SCROLL_STEP;
            else if (session.y > r.bottom - EDGE) el.scrollTop += SCROLL_STEP;
            if (session.x < r.left + EDGE) el.scrollLeft -= SCROLL_STEP;
            else if (session.x > r.right - EDGE) el.scrollLeft += SCROLL_STEP;
            const dx = el.scrollLeft - beforeX;
            const dy = el.scrollTop - beforeY;
            if (dx || dy) {
                session.scrolledX += dx;
                session.scrolledY += dy;
                moved = true;
            }
        }
        if (moved) {
            applyTransform();
            hitTest();
        }
        raf = requestAnimationFrame(autoscroll);
    }

    // ── Click suppression after a drag ───────────────────────────────────────
    function swallowNextClick() {
        const handler = (e: Event) => {
            e.stopPropagation();
            e.preventDefault();
            cleanup();
        };
        const cleanup = () => {
            node.removeEventListener('click', handler, true);
            clearTimeout(t);
        };
        node.addEventListener('click', handler, true);
        // If no click follows (e.g. the item moved away), don't leave it armed.
        const t = setTimeout(cleanup, 300);
    }

    // ── Session lifecycle ────────────────────────────────────────────────────
    function endSession() {
        if (!session) return;
        const s = session;
        session = null;
        if (s.dragging) opts.onend?.();
        if (s.timer) clearTimeout(s.timer);
        if (raf) cancelAnimationFrame(raf);
        raf = 0;
        s.over?.removeAttribute('data-sort-over');
        s.item.removeAttribute('data-sorting');
        s.item.removeAttribute('data-sort-ready');
        s.item.style.transform = '';
        s.item.style.zIndex = '';
        s.item.style.pointerEvents = '';
        document.removeEventListener('pointermove', onMove, true);
        document.removeEventListener('pointerup', onUp, true);
        document.removeEventListener('pointercancel', onCancel, true);
        document.removeEventListener('touchmove', onTouchMove, true);
    }

    function onDown(e: PointerEvent) {
        if (!enabled() || session) return;
        if (e.pointerType === 'mouse' && e.button !== 0) return;
        const item = itemFrom(e.target);
        if (!item) return;
        // Presses on inner controls (checkbox, star, remove...) are not drags.
        const inner = (e.target as Element).closest(INTERACTIVE);
        if (inner && item.contains(inner) && inner !== item) return;

        const touch = e.pointerType === 'touch';
        session = {
            pointerId: e.pointerId,
            touch,
            item,
            startX: e.clientX,
            startY: e.clientY,
            x: e.clientX,
            y: e.clientY,
            ready: !touch,
            dragging: false,
            scrolledX: 0,
            scrolledY: 0,
            over: null,
            timer: null
        };
        if (touch) {
            session.timer = setTimeout(() => {
                if (!session) return;
                session.timer = null;
                session.ready = true;
                session.item.setAttribute('data-sort-ready', '');
                navigator.vibrate?.(8);
            }, opts.holdMs ?? 300);
        }
        document.addEventListener('pointermove', onMove, true);
        document.addEventListener('pointerup', onUp, true);
        document.addEventListener('pointercancel', onCancel, true);
        document.addEventListener('touchmove', onTouchMove, { capture: true, passive: false });
    }

    function onMove(e: PointerEvent) {
        if (!session || e.pointerId !== session.pointerId) return;
        session.x = e.clientX;
        session.y = e.clientY;
        const dist = Math.hypot(session.x - session.startX, session.y - session.startY);

        if (!session.dragging) {
            if (session.touch && !session.ready) {
                // Moved before the hold finished: the user is scrolling.
                if (dist > TOUCH_SCROLL_THRESHOLD) endSession();
                return;
            }
            if (dist < MOUSE_THRESHOLD) return;
            if (opts.canStart && !opts.canStart()) {
                endSession();
                return;
            }
            session.dragging = true;
            session.item.removeAttribute('data-sort-ready');
            session.item.setAttribute('data-sorting', '');
            session.item.style.zIndex = '50';
            // Let hit-testing see what is *under* the dragged item.
            session.item.style.pointerEvents = 'none';
            opts.onstart?.();
            raf = requestAnimationFrame(autoscroll);
        }
        e.preventDefault();
        applyTransform();
        hitTest();
    }

    function onTouchMove(e: Event) {
        // Once an item is lifted, the finger drags it instead of scrolling.
        if (session && (session.ready || session.dragging) && e.cancelable) e.preventDefault();
    }

    function onUp(e: PointerEvent) {
        if (!session || e.pointerId !== session.pointerId) return;
        const { dragging, item, over } = session;
        const list = items();
        const from = list.indexOf(item);
        const to = over ? list.indexOf(over) : -1;
        endSession();
        if (!dragging) return;
        swallowNextClick();
        if (from !== -1 && to !== -1 && from !== to) opts.onreorder(from, to);
    }

    function onCancel(e: PointerEvent) {
        if (!session || e.pointerId !== session.pointerId) return;
        const wasDragging = session.dragging;
        endSession();
        if (wasDragging) swallowNextClick();
    }

    // Stop the browser starting a native image/link drag, which would cancel
    // our pointer stream.
    function onNativeDragStart(e: Event) {
        if (enabled()) e.preventDefault();
    }

    node.addEventListener('pointerdown', onDown);
    node.addEventListener('dragstart', onNativeDragStart);

    return {
        update(next: SortableOptions) {
            opts = next;
            if (!enabled()) endSession();
        },
        destroy() {
            endSession();
            node.removeEventListener('pointerdown', onDown);
            node.removeEventListener('dragstart', onNativeDragStart);
        }
    };
}

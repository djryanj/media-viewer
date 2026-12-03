import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { sortable, type SortableOptions } from '#lib/utils/sortable.js';

function ptr(
    type: string,
    x: number,
    y: number,
    pointerType: 'mouse' | 'touch' = 'mouse',
    extra: PointerEventInit = {}
) {
    return new PointerEvent(type, {
        clientX: x,
        clientY: y,
        pointerId: 1,
        pointerType,
        button: 0,
        bubbles: true,
        cancelable: true,
        ...extra
    });
}

function setup(opts: Partial<SortableOptions> = {}) {
    document.body.innerHTML = `
        <div id="list">
            <div class="it" id="a"><span class="inner">A</span><button class="b">x</button></div>
            <div class="it" id="b">B</div>
            <div class="it" id="c">C</div>
        </div>`;
    const list = document.getElementById('list')!;
    const onreorder = vi.fn();
    const options: SortableOptions = { itemSelector: '.it', onreorder, ...opts };
    const action = sortable(list, options);
    const el = (id: string) => document.getElementById(id)!;
    // Hit-testing: report whichever element the test says the pointer is over.
    let over: Element | null = null;
    document.elementFromPoint = () => over;
    return {
        list,
        onreorder,
        action,
        el,
        pointOver(target: Element | null) {
            over = target;
        }
    };
}

describe('sortable — mouse', () => {
    afterEach(() => {
        document.body.innerHTML = '';
        vi.useRealTimers();
    });

    it('reorders when an item is dragged onto another', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t.onreorder).toHaveBeenCalledWith(0, 2);
    });

    it('does nothing for a plain click (movement under the threshold)', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 2, 1));
        document.dispatchEvent(ptr('pointerup', 2, 1));
        expect(t.onreorder).not.toHaveBeenCalled();
        const click = vi.fn();
        t.list.addEventListener('click', click);
        t.el('a').dispatchEvent(new MouseEvent('click', { bubbles: true }));
        expect(click).toHaveBeenCalled();
    });

    it('does not reorder when dropped on itself or outside any item', () => {
        const t = setup();
        t.el('b').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('b'));
        document.dispatchEvent(ptr('pointermove', 30, 0));
        document.dispatchEvent(ptr('pointerup', 30, 0));
        t.el('b').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(null);
        document.dispatchEvent(ptr('pointermove', 30, 0));
        document.dispatchEvent(ptr('pointerup', 30, 0));
        expect(t.onreorder).not.toHaveBeenCalled();
    });

    it('swallows the click that follows a drag', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('b'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        const click = vi.fn();
        t.list.addEventListener('click', click);
        t.el('b').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
        expect(click).not.toHaveBeenCalled();
    });

    it('marks the dragged item and the drop target while dragging, and cleans up after', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        expect(t.el('a').hasAttribute('data-sorting')).toBe(true);
        expect(t.el('c').hasAttribute('data-sort-over')).toBe(true);
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t.el('a').hasAttribute('data-sorting')).toBe(false);
        expect(t.el('c').hasAttribute('data-sort-over')).toBe(false);
        expect(t.el('a').style.transform).toBe('');
    });

    it('pointercancel aborts without reordering', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointercancel', 40, 0));
        expect(t.onreorder).not.toHaveBeenCalled();
        expect(t.el('a').hasAttribute('data-sorting')).toBe(false);
    });

    it('ignores presses that start on an inner button', () => {
        const t = setup();
        t.el('a')
            .querySelector('.b')!
            .dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t.onreorder).not.toHaveBeenCalled();
    });

    it('ignores non-primary mouse buttons', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0, 'mouse', { button: 2 }));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t.onreorder).not.toHaveBeenCalled();
    });

    it('is inert when disabled, and can be re-enabled via update()', () => {
        const t = setup({ enabled: false });
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t.onreorder).not.toHaveBeenCalled();
        t.action.update({ itemSelector: '.it', onreorder: t.onreorder, enabled: true });
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t.onreorder).toHaveBeenCalledWith(0, 2);
    });

    it('calls onstart once when a drag begins, and respects canStart', () => {
        const onstart = vi.fn();
        const t = setup({ onstart });
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('b'));
        document.dispatchEvent(ptr('pointermove', 20, 0));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(onstart).toHaveBeenCalledTimes(1);

        const t2 = setup({ canStart: () => false });
        t2.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t2.pointOver(t2.el('b'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t2.onreorder).not.toHaveBeenCalled();
    });

    it('calls onend when a drag finishes or is cancelled, but not for a plain click', () => {
        const onend = vi.fn();
        const t = setup({ onend });
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        document.dispatchEvent(ptr('pointerup', 0, 0));
        expect(onend).not.toHaveBeenCalled();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('b'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointercancel', 40, 0));
        expect(onend).toHaveBeenCalledTimes(1);
    });

    it('prevents the browser-native drag (images/links) inside the list', () => {
        const t = setup();
        const ev = new Event('dragstart', { bubbles: true, cancelable: true });
        t.el('a').dispatchEvent(ev);
        expect(ev.defaultPrevented).toBe(true);
    });

    it('stops reacting after destroy()', () => {
        const t = setup();
        t.action.destroy();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 40, 0));
        document.dispatchEvent(ptr('pointerup', 40, 0));
        expect(t.onreorder).not.toHaveBeenCalled();
    });
});

describe('sortable — touch', () => {
    beforeEach(() => vi.useFakeTimers());
    afterEach(() => {
        vi.useRealTimers();
        document.body.innerHTML = '';
    });

    it('lets the browser scroll when the finger moves before the hold completes', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0, 'touch'));
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 0, 40, 'touch'));
        vi.advanceTimersByTime(500);
        document.dispatchEvent(ptr('pointermove', 0, 80, 'touch'));
        document.dispatchEvent(ptr('pointerup', 0, 80, 'touch'));
        expect(t.onreorder).not.toHaveBeenCalled();
        expect(t.el('a').hasAttribute('data-sorting')).toBe(false);
    });

    it('reorders after a hold followed by a drag', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0, 'touch'));
        vi.advanceTimersByTime(350);
        expect(t.el('a').hasAttribute('data-sort-ready')).toBe(true);
        t.pointOver(t.el('c'));
        document.dispatchEvent(ptr('pointermove', 30, 0, 'touch'));
        document.dispatchEvent(ptr('pointerup', 30, 0, 'touch'));
        expect(t.onreorder).toHaveBeenCalledWith(0, 2);
        expect(t.el('a').hasAttribute('data-sort-ready')).toBe(false);
    });

    it('a hold without movement is left alone (so long-press menus still work)', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0, 'touch'));
        vi.advanceTimersByTime(800);
        document.dispatchEvent(ptr('pointerup', 0, 0, 'touch'));
        expect(t.onreorder).not.toHaveBeenCalled();
        const click = vi.fn();
        t.list.addEventListener('click', click);
        t.el('a').dispatchEvent(new MouseEvent('click', { bubbles: true }));
        expect(click).toHaveBeenCalled();
    });

    it('prevents scrolling (touchmove) once the item is lifted', () => {
        const t = setup();
        t.el('a').dispatchEvent(ptr('pointerdown', 0, 0, 'touch'));
        const early = new Event('touchmove', { bubbles: true, cancelable: true });
        document.dispatchEvent(early);
        expect(early.defaultPrevented).toBe(false);
        vi.advanceTimersByTime(350);
        const late = new Event('touchmove', { bubbles: true, cancelable: true });
        document.dispatchEvent(late);
        expect(late.defaultPrevented).toBe(true);
    });
});

// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createTimerList } from './timer-list';

const timer = (id, name, seconds = 5, expired = false) => ({ id, name, expired, days: 0, hours: 0, minutes: 1, seconds });

describe('timer list', () => {
    let tbody;
    let onEdit;
    let onRemove;
    let render;

    beforeEach(() => {
        document.body.innerHTML = '<table><tbody></tbody></table>';
        tbody = document.querySelector('tbody');
        onEdit = vi.fn();
        onRemove = vi.fn();
        render = createTimerList({ doc: document, tbody, onEdit, onRemove });
    });

    const ids = () => [...tbody.children].map((tr) => tr.dataset.id);
    const cells = (i) => [...tbody.children[i].children].slice(0, 5).map((td) => td.textContent);

    it('renders one row per timer in the given order', () => {
        render([timer('a', 'Launch', 7), timer('b', '', 0, true)]);
        expect(ids()).toEqual(['a', 'b']);
        expect(cells(0)).toEqual(['Launch', '0', '0', '1', '7']);
        expect(tbody.children[1].classList.contains('expired')).toBe(true);
        expect(tbody.children[1].querySelector('.danger').getAttribute('aria-label')).toBe('Remove Untitled timer');
        expect(tbody.children[1].querySelector('.name-cell').classList.contains('untitled')).toBe(true);
        expect(cells(1)[0]).toBe('Untitled timer');
    });

    it('reuses rows, so focus survives a redraw', () => {
        render([timer('a', 'Launch', 7)]);
        const row = tbody.children[0];
        const editBtn = row.querySelector('button');
        editBtn.focus();

        render([timer('a', 'Launch', 6)]);
        expect(tbody.children[0]).toBe(row);
        expect(document.activeElement).toBe(editBtn);
        expect(cells(0)[4]).toBe('6');
    });

    it('reorders, adds and removes rows', () => {
        render([timer('a', 'A'), timer('b', 'B'), timer('c', 'C')]);
        const rowC = tbody.children[2];
        render([timer('c', 'C'), timer('d', 'D'), timer('a', 'A')]);
        expect(ids()).toEqual(['c', 'd', 'a']);
        expect(tbody.children[0]).toBe(rowC);
        render([]);
        expect(tbody.children).toHaveLength(0);
    });

    it('passes the latest version of the timer to the buttons', () => {
        render([timer('a', 'Old')]);
        render([timer('a', 'New')]);
        const [editBtn, removeBtn] = tbody.querySelectorAll('button');
        editBtn.click();
        removeBtn.click();
        expect(onEdit).toHaveBeenCalledWith(expect.objectContaining({ id: 'a', name: 'New' }));
        expect(onRemove).toHaveBeenCalledWith(expect.objectContaining({ id: 'a', name: 'New' }));
    });

    it('shows the full name as a tooltip', () => {
        const long = 'x'.repeat(100);
        render([timer('a', long)]);
        expect(tbody.querySelector('.name-cell').title).toBe(long);
    });
});

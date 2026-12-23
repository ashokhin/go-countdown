const COUNTDOWN_FIELDS = ['days', 'hours', 'minutes', 'seconds'];

// createTimerList returns render(timers), which keeps the table body in step
// with timers (each with id, name, expired and the countdown fields). Rows
// are reused by timer id and only changed text is written, so the
// once-a-second redraw never drops keyboard focus or hover from a row's
// buttons. onEdit/onRemove get the timer as of the latest render.
export function createTimerList({ doc, tbody, onEdit, onRemove }) {
    const rows = new Map();

    function createRow(id) {
        const tr = doc.createElement('tr');
        tr.dataset.id = id;

        const nameCell = doc.createElement('td');
        nameCell.className = 'name-cell';
        tr.appendChild(nameCell);

        const cells = { name: nameCell };
        for (const field of COUNTDOWN_FIELDS) {
            const td = doc.createElement('td');
            td.className = 'num-cell';
            cells[field] = td;
            tr.appendChild(td);
        }

        // The flex row of buttons is a nested <div>, not styling on the <td>
        // itself: display:flex on a table cell overrides its default
        // display:table-cell and breaks it out of the row's layout.
        const actionsCell = doc.createElement('td');
        const actions = doc.createElement('div');
        actions.className = 'actions-cell';
        const row = { tr, cells, timer: null };

        const editBtn = iconButton(doc, '✎', 'icon-btn');
        editBtn.addEventListener('click', () => onEdit(row.timer));
        const removeBtn = iconButton(doc, '✕', 'icon-btn danger');
        removeBtn.addEventListener('click', () => onRemove(row.timer));

        actions.append(editBtn, removeBtn);
        actionsCell.appendChild(actions);
        tr.appendChild(actionsCell);

        row.editBtn = editBtn;
        row.removeBtn = removeBtn;
        return row;
    }

    function updateRow(row, t) {
        row.timer = t;
        row.tr.classList.toggle('expired', t.expired);
        const label = t.name || 'Untitled timer';
        setText(row.cells.name, label);
        row.cells.name.classList.toggle('untitled', !t.name);
        if (row.cells.name.title !== label) row.cells.name.title = label;
        for (const field of COUNTDOWN_FIELDS) setText(row.cells[field], String(t[field]));
        setAttr(row.editBtn, 'aria-label', `Edit ${label}`);
        setAttr(row.removeBtn, 'aria-label', `Remove ${label}`);
    }

    return function render(timers) {
        const seen = new Set();
        timers.forEach((t, i) => {
            seen.add(t.id);
            let row = rows.get(t.id);
            if (!row) {
                row = createRow(t.id);
                rows.set(t.id, row);
            }
            updateRow(row, t);
            // Only move a row that is out of place: moving a node that
            // holds focus would blur it.
            const at = tbody.children[i];
            if (at !== row.tr) tbody.insertBefore(row.tr, at ?? null);
        });
        for (const [id, row] of rows) {
            if (!seen.has(id)) {
                row.tr.remove();
                rows.delete(id);
            }
        }
    };
}

function iconButton(doc, text, className) {
    const btn = doc.createElement('button');
    btn.type = 'button';
    btn.className = className;
    btn.textContent = text;
    return btn;
}

function setText(el, text) {
    if (el.textContent !== text) el.textContent = text;
}

function setAttr(el, name, value) {
    if (el.getAttribute(name) !== value) el.setAttribute(name, value);
}

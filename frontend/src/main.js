import { GetTimers, AddTimer, UpdateTimer, RemoveTimer, GetAppInfo, CheckForUpdate, InstallUpdate } from '../wailsjs/go/app/App';
import { EventsOn, BrowserOpenURL } from '../wailsjs/runtime/runtime';
import { breakdown, msUntilNextSecond } from './countdown';
import { createTimerList } from './timer-list';
import { createUpdateBanner } from './update-banner';
import { FONT_SCALE_MAX, FONT_SCALE_MIN, FONT_SCALE_STEP, clampFontScale, parseFontScale, zoomShortcut } from './zoom';

const timerRows = document.getElementById('timer-rows');
const emptyState = document.getElementById('empty-state');
const tableWrap = document.getElementById('table-wrap');
const addTimerBtn = document.getElementById('add-timer-btn');
const zoomOutBtn = document.getElementById('zoom-out-btn');
const zoomInBtn = document.getElementById('zoom-in-btn');

const themeSwitchBtns = document.querySelectorAll('.theme-switch-btn');
const aboutBtn = document.getElementById('about-btn');
const aboutBackdrop = document.getElementById('about-backdrop');
const aboutCloseBtn = document.getElementById('about-close-btn');
const aboutBody = document.getElementById('about-body');
const aboutRepoLink = document.getElementById('about-repo-link');

const modalBackdrop = document.getElementById('modal-backdrop');
const modalTitle = document.getElementById('modal-title');
const modalCloseBtn = document.getElementById('modal-close-btn');
const modalSubmitBtn = document.getElementById('modal-submit-btn');
const timerForm = document.getElementById('timer-form');
const nameInput = document.getElementById('timer-name');
const targetInput = document.getElementById('timer-target');
const formError = document.getElementById('form-error');

// editingID is null while adding a new timer, or the ID of the timer being
// edited — the one thing that distinguishes the two modes the shared modal
// supports (see openAdd/openEdit and the form's submit handler below).
let editingID = null;

// latestTimers holds the last list received from Go (id/name/target only —
// see TimerView on the Go side). The backend only pushes this on an actual
// Add/Update/Remove, not once a second: each entry's target is a plain
// unix-millis timestamp, so the day/hour/minute/second breakdown below is
// recomputed locally on every tick() instead of round-tripping through the
// WebView bridge every second just to redraw numbers JS can derive itself.
let latestTimers = [];

const renderRows = createTimerList({
    doc: document,
    tbody: timerRows,
    onEdit: openEdit,
    onRemove: removeTimer,
});

function tick() {
    const now = Date.now();
    const timers = latestTimers.map((t) => ({ ...t, ...breakdown(t.target, now) }));
    emptyState.hidden = timers.length > 0;
    tableWrap.hidden = timers.length === 0;
    renderRows(timers);
}

function setTimers(timers) {
    latestTimers = timers ?? [];
    tick();
}

// The countdown redraws just past every whole second (see
// msUntilNextSecond), so all rows change together and in step with the
// clock.
function scheduleTick() {
    setTimeout(() => {
        tick();
        scheduleTick();
    }, msUntilNextSecond(Date.now()));
}

// Settings live in localStorage, which can be unavailable (e.g. a
// locked-down webview profile). Losing a saved preference isn't worth
// failing over, so both helpers swallow storage errors.
function readSetting(key) {
    try {
        return localStorage.getItem(key);
    } catch {
        return null;
    }
}

function writeSetting(key, value) {
    try {
        localStorage.setItem(key, value);
    } catch {
        // see above
    }
}

// Modal layers (timer form, About, confirm dialog). Opening one remembers
// what had focus, closing it gives focus back; Tab stays inside the topmost
// open layer.
const layers = [];

function openLayer(backdrop, focusTarget) {
    layers.push({ backdrop, returnFocus: document.activeElement });
    backdrop.hidden = false;
    focusTarget.focus();
}

function closeLayer(backdrop) {
    const i = layers.findIndex((l) => l.backdrop === backdrop);
    backdrop.hidden = true;
    if (i < 0) return;
    const [layer] = layers.splice(i, 1);
    if (layer.returnFocus?.isConnected) layer.returnFocus.focus();
}

function trapTab(ev) {
    const top = layers.at(-1);
    if (!top) return;
    const focusable = [...top.backdrop.querySelectorAll('button, input, [tabindex]:not([tabindex="-1"])')]
        .filter((el) => !el.hidden && !el.disabled);
    if (focusable.length === 0) return;
    const first = focusable[0];
    const last = focusable.at(-1);
    if (ev.shiftKey && document.activeElement === first) {
        ev.preventDefault();
        last.focus();
    } else if (!ev.shiftKey && (document.activeElement === last || !top.backdrop.contains(document.activeElement))) {
        ev.preventDefault();
        first.focus();
    }
}

// In-page replacement for window.confirm/alert: the native ones are titled
// with the webview's origin ("wails.localhost says"), which can't be
// changed. Resolves true on OK, false on Cancel/Escape/backdrop click; a
// dialog without a cancel label behaves as an alert.
const dialogBackdrop = document.getElementById('dialog-backdrop');
const dialogTitle = document.getElementById('dialog-title');
const dialogMessage = document.getElementById('dialog-message');
const dialogOkBtn = document.getElementById('dialog-ok-btn');
const dialogCancelBtn = document.getElementById('dialog-cancel-btn');
let dialogResolve = null;

function showDialog({ title, message, okLabel = 'OK', cancelLabel = null }) {
    dialogTitle.textContent = title;
    dialogMessage.textContent = message;
    dialogOkBtn.textContent = okLabel;
    dialogCancelBtn.textContent = cancelLabel ?? '';
    dialogCancelBtn.hidden = cancelLabel === null;
    openLayer(dialogBackdrop, dialogOkBtn);
    return new Promise((resolve) => {
        dialogResolve = resolve;
    });
}

function closeDialog(result) {
    closeLayer(dialogBackdrop);
    const resolve = dialogResolve;
    dialogResolve = null;
    if (resolve) resolve(result);
}

dialogOkBtn.addEventListener('click', () => closeDialog(true));
dialogCancelBtn.addEventListener('click', () => closeDialog(false));
dialogBackdrop.addEventListener('click', (ev) => {
    if (ev.target === dialogBackdrop) closeDialog(false);
});

async function removeTimer(t) {
    const name = t.name || 'this timer';
    const ok = await showDialog({
        title: 'Remove timer',
        message: `Remove "${name}"?`,
        okLabel: 'Remove',
        cancelLabel: 'Cancel',
    });
    if (!ok) return;
    try {
        await RemoveTimer(t.id);
    } catch (err) {
        await showDialog({ title: 'Error', message: `Could not remove timer: ${err}` });
    }
}

// toLocalInputValue formats a Date the way <input type="datetime-local">
// expects: local time, no timezone suffix.
function toLocalInputValue(date) {
    const pad = (n) => String(n).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

function showError(message) {
    formError.textContent = message;
    formError.hidden = false;
}

function clearError() {
    formError.hidden = true;
    formError.textContent = '';
}

function openModal() {
    clearError();
    openLayer(modalBackdrop, nameInput);
}

function closeModal() {
    closeLayer(modalBackdrop);
    clearError();
}

function openAdd() {
    editingID = null;
    modalTitle.textContent = 'Add Timer';
    modalSubmitBtn.textContent = 'Add Timer';
    nameInput.value = '';
    targetInput.value = toLocalInputValue(new Date(Date.now() + 60 * 60 * 1000));
    openModal();
}

function openEdit(t) {
    editingID = t.id;
    modalTitle.textContent = 'Edit Timer';
    modalSubmitBtn.textContent = 'Save';
    nameInput.value = t.name;
    targetInput.value = toLocalInputValue(new Date(t.target));
    openModal();
}

// Font-size zoom. --font-scale (see style.css) scales only the timer list,
// so this only ever needs to touch the one variable; unlike
// the Fyne version, no layout needs manual recomputation for it — the page
// just reflows on its own.
const FONT_SCALE_STORAGE_KEY = 'fontScale';

// Rounded to one decimal so repeated 0.1 steps don't accumulate float error
// (0.1 + 0.2 = 0.30000000000000004) in the saved value.
function applyFontScale(scale) {
    scale = Math.round(clampFontScale(scale) * 10) / 10;
    document.documentElement.style.setProperty('--font-scale', scale);
    writeSetting(FONT_SCALE_STORAGE_KEY, String(scale));
    zoomOutBtn.disabled = scale <= FONT_SCALE_MIN;
    zoomInBtn.disabled = scale >= FONT_SCALE_MAX;
}

function currentFontScale() {
    return parseFontScale(readSetting(FONT_SCALE_STORAGE_KEY));
}

function zoomBy(action) {
    if (action === 'reset') applyFontScale(1);
    else applyFontScale(currentFontScale() + (action === 'in' ? FONT_SCALE_STEP : -FONT_SCALE_STEP));
}

zoomOutBtn.addEventListener('click', () => zoomBy('out'));
zoomInBtn.addEventListener('click', () => zoomBy('in'));
applyFontScale(currentFontScale());

// Theme switch: light / dark / system. "system" removes data-theme so the
// plain @media (prefers-color-scheme) rule in style.css takes over; "light"
// and "dark" set data-theme explicitly, overriding the OS regardless of its
// own setting (see the :not([data-theme="light"]) guard in style.css).
const THEME_STORAGE_KEY = 'theme';

function storedTheme() {
    const stored = readSetting(THEME_STORAGE_KEY);
    return stored === 'light' || stored === 'dark' ? stored : 'system';
}

function applyTheme(theme) {
    if (theme === 'light' || theme === 'dark') {
        document.documentElement.setAttribute('data-theme', theme);
    } else {
        document.documentElement.removeAttribute('data-theme');
        theme = 'system';
    }
    writeSetting(THEME_STORAGE_KEY, theme);
    for (const btn of themeSwitchBtns) {
        const active = btn.dataset.themeValue === theme;
        btn.classList.toggle('active', active);
        btn.setAttribute('aria-pressed', String(active));
    }
}

for (const btn of themeSwitchBtns) {
    btn.addEventListener('click', () => applyTheme(btn.dataset.themeValue));
}

applyTheme(storedTheme());

// About dialog. Info itself is fetched once per open rather than cached —
// it's a single cheap call, and refetching means a change on the Go side
// (e.g. Version) shows up without needing a page reload.
function field(dl, term, value) {
    const dt = document.createElement('dt');
    dt.textContent = term;
    const dd = document.createElement('dd');
    dd.textContent = value;
    dl.appendChild(dt);
    dl.appendChild(dd);
}

async function openAbout() {
    let info;
    try {
        info = await GetAppInfo();
    } catch (err) {
        await showDialog({ title: 'Error', message: `Could not load app info: ${err}` });
        return;
    }
    aboutBody.replaceChildren();
    field(aboutBody, 'Version', info.version);
    field(aboutBody, 'Author', info.author);
    field(aboutBody, 'License', `${info.license} © ${info.year}`);
    aboutRepoLink.onclick = () => BrowserOpenURL(info.repoUrl);
    openLayer(aboutBackdrop, aboutCloseBtn);
}

function closeAbout() {
    closeLayer(aboutBackdrop);
}

aboutBtn.addEventListener('click', openAbout);
aboutCloseBtn.addEventListener('click', closeAbout);
aboutBackdrop.addEventListener('click', (ev) => {
    if (ev.target === aboutBackdrop) closeAbout();
});

addTimerBtn.addEventListener('click', openAdd);
modalCloseBtn.addEventListener('click', closeModal);

modalBackdrop.addEventListener('click', (ev) => {
    if (ev.target === modalBackdrop) closeModal();
});

document.addEventListener('keydown', (ev) => {
    if (ev.key === 'Tab') {
        trapTab(ev);
        return;
    }
    if (ev.key === 'Escape') {
        // Only the topmost layer closes, e.g. an error dialog over the form.
        const top = layers.at(-1);
        if (top?.backdrop === dialogBackdrop) closeDialog(false);
        else if (top?.backdrop === modalBackdrop) closeModal();
        else if (top?.backdrop === aboutBackdrop) closeAbout();
        return;
    }
    const zoom = zoomShortcut(ev);
    if (zoom) {
        ev.preventDefault();
        zoomBy(zoom);
        return;
    }
    if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && ev.key.toLowerCase() === 'n' && layers.length === 0) {
        ev.preventDefault();
        openAdd();
    }
});

timerForm.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    clearError();

    if (!targetInput.value) {
        showError('Please choose a date and time.');
        return;
    }
    const targetMs = new Date(targetInput.value).getTime();
    if (Number.isNaN(targetMs)) {
        showError('Invalid date/time.');
        return;
    }

    // Disabled while the call is in flight, so a double click (or Enter
    // pressed twice) can't add the same timer twice.
    modalSubmitBtn.disabled = true;
    try {
        if (editingID) {
            await UpdateTimer(editingID, nameInput.value, targetMs);
        } else {
            await AddTimer(nameInput.value, targetMs);
        }
        closeModal();
    } catch (err) {
        showError(String(err));
    } finally {
        modalSubmitBtn.disabled = false;
    }
});

EventsOn('timers:updated', setTimers);
GetTimers()
    .then(setTimers)
    .catch((err) => showDialog({ title: 'Error', message: `Could not load timers: ${err}` }));
scheduleTick();

// Update check runs at startup and then every 10 minutes. The backend sends
// the OS notification once per version.
const UPDATE_CHECK_INTERVAL_MS = 10 * 60 * 1000;
const checkForUpdate = createUpdateBanner({
    doc: document,
    checkForUpdate: CheckForUpdate,
    installUpdate: InstallUpdate,
    openURL: BrowserOpenURL,
});

checkForUpdate();
setInterval(checkForUpdate, UPDATE_CHECK_INTERVAL_MS);

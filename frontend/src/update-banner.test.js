// @vitest-environment jsdom
import { readFileSync } from 'node:fs';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createUpdateBanner } from './update-banner';

// The real markup, so a renamed element id fails the tests.
const page = readFileSync('index.html', 'utf8');
const el = (id) => document.getElementById(id);

function setup(overrides = {}) {
    const info = { available: true, latest: 'v2.0.0', url: 'https://example.invalid', canInstall: true, ...overrides };
    const api = {
        doc: document,
        checkForUpdate: vi.fn(async () => ({ ...info })),
        installUpdate: vi.fn(async () => {}),
        openURL: vi.fn(),
    };
    return { info, api, check: createUpdateBanner(api) };
}

describe('update banner', () => {
    beforeEach(() => {
        document.documentElement.innerHTML = new DOMParser()
            .parseFromString(page, 'text/html').documentElement.innerHTML;
    });

    it('stays hidden without an update or when the check fails', async () => {
        const { api, check } = setup({ available: false });
        await check();
        api.checkForUpdate.mockRejectedValueOnce(new Error('offline'));
        await check();
        expect(el('update-banner').hidden).toBe(true);
    });

    it('offers installation only when it is possible', async () => {
        const { info, api, check } = setup({ canInstall: false });
        await check();
        expect(el('update-banner').hidden).toBe(false);
        expect(el('update-install-btn').hidden).toBe(true);
        el('update-open-btn').click();
        expect(api.openURL).toHaveBeenCalledWith(info.url);
    });

    it('does not reopen a dismissed version but shows a newer one', async () => {
        const { info, check } = setup();
        await check();
        el('update-dismiss-btn').click();
        await check();
        expect(el('update-banner').hidden).toBe(true);

        info.latest = 'v2.1.0';
        await check();
        expect(el('update-banner').hidden).toBe(false);
        expect(el('update-text').textContent).toContain('v2.1.0');
    });

    it('keeps a running download through a re-check', async () => {
        const { api, check } = setup();
        api.installUpdate.mockReturnValue(new Promise(() => {}));
        await check();
        el('update-install-btn').click();
        await check();
        expect(el('update-text').textContent).toContain('Downloading');
        expect(el('update-install-btn').disabled).toBe(true);
    });

    it('allows a retry after a failed installation', async () => {
        const { api, check } = setup();
        api.installUpdate.mockRejectedValueOnce('checksum mismatch');
        await check();
        el('update-install-btn').click();
        await vi.waitFor(() => expect(el('update-text').textContent).toContain('checksum mismatch'));
        expect(el('update-install-btn').disabled).toBe(false);
    });
});

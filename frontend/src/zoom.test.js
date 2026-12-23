import { describe, expect, it } from 'vitest';
import { FONT_SCALE_MAX, FONT_SCALE_MIN, clampFontScale, parseFontScale, zoomShortcut } from './zoom';

describe('zoom', () => {
    it('keeps the scale within limits', () => {
        expect(clampFontScale(0.1)).toBe(FONT_SCALE_MIN);
        expect(clampFontScale(10)).toBe(FONT_SCALE_MAX);
        expect(clampFontScale(1.3)).toBe(1.3);
    });

    it('reads a saved value', () => {
        expect(parseFontScale('1.5')).toBe(1.5);
        expect(parseFontScale('99')).toBe(FONT_SCALE_MAX);
        expect(parseFontScale(null)).toBe(1);
        expect(parseFontScale('abc')).toBe(1);
    });

    it.each([
        [{ ctrlKey: true, key: '=' }, 'in'],
        [{ ctrlKey: true, key: '+' }, 'in'],
        [{ metaKey: true, key: '-' }, 'out'],
        [{ ctrlKey: true, key: '0' }, 'reset'],
        [{ key: '+' }, null],
        [{ ctrlKey: true, altKey: true, key: '0' }, null],
        [{ ctrlKey: true, key: 'n' }, null],
    ])('maps %o to %s', (ev, want) => {
        expect(zoomShortcut(ev)).toBe(want);
    });
});

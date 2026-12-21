export const FONT_SCALE_MIN = 0.7;
export const FONT_SCALE_MAX = 2.5;
export const FONT_SCALE_STEP = 0.1;

export function clampFontScale(scale) {
    return Math.min(FONT_SCALE_MAX, Math.max(FONT_SCALE_MIN, scale));
}

// parseFontScale reads a saved value, falling back to 1 for a missing or
// unreadable one.
export function parseFontScale(stored) {
    const scale = parseFloat(stored);
    return Number.isFinite(scale) ? clampFontScale(scale) : 1;
}

import { describe, expect, it } from 'vitest';
import { breakdown, msUntilNextSecond } from './countdown';

describe('breakdown', () => {
    const now = 1_000_000;

    it('splits the remaining time', () => {
        const left = (2 * 86400 + 3 * 3600 + 4 * 60 + 5) * 1000;
        expect(breakdown(now + left, now)).toEqual({ expired: false, days: 2, hours: 3, minutes: 4, seconds: 5 });
    });

    it('drops the incomplete second', () => {
        expect(breakdown(now + 59_999, now)).toMatchObject({ minutes: 0, seconds: 59 });
    });

    it.each([0, -5000])('is expired with zeros at %i ms left', (left) => {
        expect(breakdown(now + left, now)).toEqual({ expired: true, days: 0, hours: 0, minutes: 0, seconds: 0 });
    });
});

describe('msUntilNextSecond', () => {
    it.each([
        [1_000_000, 1005],
        [1_000_400, 605],
        [1_000_999, 6],
    ])('at %i waits %i ms', (now, wait) => {
        expect(msUntilNextSecond(now)).toBe(wait);
        expect((now + wait) % 1000).toBe(5);
    });
});

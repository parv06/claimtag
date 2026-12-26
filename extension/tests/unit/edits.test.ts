import { describe, expect, it } from 'vitest';
import { apply, before, inOrder, names, type Edit } from '../../lib/edits';

const e = (start: number, end: number, w: string, name = 'n'): Edit => ({ start, end, with: w, name });

describe('edits', () => {
  it('are made in their order, whatever order they come in', () => {
    expect(apply('0123456789', [e(7, 9, 'B'), e(1, 3, 'A')])).toBe('0A3456B9');
    expect(apply('0123', [])).toBe('0123');
    expect(apply('0123', [e(0, 4, 'X')])).toBe('X');
  });

  it('that overlap leave nothing of either', () => {
    expect(apply('0123456789', [e(2, 6, 'A'), e(3, 5, 'B')])).toBe('01A6789');
    expect(apply('0123456789', [e(2, 6, 'A', 'a'), e(4, 8, 'B', 'b')])).toBe('01AB89');
    expect(inOrder([e(2, 6, 'A', 'a'), e(4, 8, 'B', 'b')])[0]!.name).toBe('a and b');
  });

  it('are moved back to the text as it was', () => {
    // Every place in a text with three masks of different lengths in it.
    const text = 'ab SECRET cd LONGSECRET ef X gh';
    const done = [
      e(3, 9, 'ctag_1'),
      e(13, 23, 'c'),
      e(27, 28, 'ctag_much_longer'),
    ];
    const masked = apply(text, done);
    for (const word of ['ab', 'cd', 'ef', 'gh']) {
      const at = masked.indexOf(word);
      const [back] = before([e(at, at + 2, '')], done);
      expect(text.slice(back!.start, back!.end)).toBe(word);
    }
    // One that begins or ends inside a mask takes all of what the mask stands for.
    const at = masked.indexOf('ctag_1');
    expect(before([e(at + 2, at + 8, '')], done).map((b) => text.slice(b.start, b.end))).toEqual(['SECRET c']);
    expect(before([e(at - 2, at + 3, '')], done).map((b) => text.slice(b.start, b.end))).toEqual(['b SECRET']);
    // One that touches a mask does not.
    expect(before([e(at + 6, at + 8, '')], done).map((b) => text.slice(b.start, b.end))).toEqual([' c']);
    expect(before([e(at - 1, at, '')], done).map((b) => text.slice(b.start, b.end))).toEqual([' ']);
  });

  it('names each kind once, and not all of a long list', () => {
    expect(names([e(0, 1, '', 'a'), e(1, 2, '', 'b'), e(2, 3, '', 'a')])).toBe('a, b');
    expect(names('abcdefg'.split('').map((n) => e(0, 1, '', n)))).toBe('a, b, c, d, e and 2 more');
  });
});

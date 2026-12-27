// The page script leaves a note about itself in its own part of the page,
// which the page's scripts do not see. With it the script never starts twice
// in one page, and the popup can say whether the open page is protected.
export interface Here {
  since: 'start' | 'late'; // before the page's own scripts, or in a page that was open already
  on: boolean;
}

type Place = Record<symbol, Here | undefined>;

// arrive is null when the script is in this page already.
export function arrive(since: Here['since']): Here | null {
  const place = Symbol.for('claimtag');
  if ((globalThis as unknown as Place)[place]) return null;
  return ((globalThis as unknown as Place)[place] = { since, on: true });
}

// The browser runs these two by themselves inside a page. So they use nothing
// from outside.
export function look(): Here['since'] | null {
  const it = (globalThis as unknown as Place)[Symbol.for('claimtag')];
  return it?.on ? it.since : null;
}

export function wake(): boolean {
  const it = (globalThis as unknown as Place)[Symbol.for('claimtag')];
  if (it) it.on = true;
  return !!it;
}

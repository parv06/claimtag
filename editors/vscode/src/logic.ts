// The parts of the plugin that do not need the editor, so they can be tested.
import type { Hit, Secret, VaultStatus } from './client';

// A claimtag mask: the prefix and 26 characters of base32.
export const MASK = /ctag_[a-z2-7]{26}/g;

export interface Finding {
  line: number;
  start: number; // column where the secret starts
  end: number; // column after its last character
  replacement: string; // what the vault would put there
}

// findSecrets compares a text with its masked version and returns where
// they differ, line by line. A line with two secrets gives one finding
// that covers both and everything between them.
export function findSecrets(original: string, masked: string): Finding[] | 'whole-file' {
  if (original === masked) return [];
  const a = original.split('\n');
  const b = masked.split('\n');
  // A secret that spans lines changes the number of lines. Its place cannot
  // be worked out here, so the whole file is reported.
  if (a.length !== b.length) return 'whole-file';
  const out: Finding[] = [];
  for (let i = 0; i < a.length; i++) {
    const x = a[i]!;
    const y = b[i]!;
    if (x === y) continue;
    let p = 0;
    while (p < x.length && p < y.length && x[p] === y[p]) p++;
    let s = 0;
    while (s < x.length - p && s < y.length - p && x[x.length - 1 - s] === y[y.length - 1 - s]) s++;
    out.push({ line: i, start: p, end: x.length - s, replacement: y.slice(p, y.length - s) });
  }
  return out;
}

// maskAt returns the mask under a column of a line, if there is one. It
// also knows the same-shape masks, which have no prefix.
export function maskAt(line: string, column: number, secrets: Secret[]): { secret: Secret; start: number; end: number } | null {
  MASK.lastIndex = 0;
  for (let m = MASK.exec(line); m; m = MASK.exec(line)) {
    if (column < m.index || column > m.index + m[0].length) continue;
    const secret = secrets.find((s) => s.mask === m[0]);
    return secret ? { secret, start: m.index, end: m.index + m[0].length } : null;
  }
  for (const secret of secrets) {
    if (!secret.shape_mask) continue;
    for (let at = line.indexOf(secret.shape_mask); at >= 0; at = line.indexOf(secret.shape_mask, at + 1)) {
      if (column >= at && column <= at + secret.shape_mask.length) return { secret, start: at, end: at + secret.shape_mask.length };
    }
  }
  return null;
}

// hoverText is Markdown. Names and hosts come from the vault and are put in
// code spans, so nothing in them is read as Markdown.
export function hoverText(secret: Secret): string {
  const code = (s: string) => '`' + s.replace(/`/g, "'") + '`';
  const lines = [`**claimtag mask** for ${code(secret.name)}`, '', 'This is not the secret. It opens nothing by itself.'];
  const b = secret.binding;
  if (b) {
    lines.push(
      '',
      `Bound to ${code(`${b.scheme}://${b.host}${b.path_prefix}`)}`,
      `Methods: ${code(b.methods.join(', '))} · header: ${code(b.header)} · alias: ${code(b.alias)}`,
      '',
      'The vault puts the original in only for a request to that address.',
    );
  } else {
    lines.push('', 'Not bound to an address yet: `claimtag bind` sets where the original may go.');
  }
  return lines.join('\n');
}

export function statusText(status: VaultStatus | null): { text: string; tooltip: string } {
  if (!status) return { text: '$(shield) claimtag: not running', tooltip: 'The vault service (claimtagd) is not running. Open files are not checked.' };
  if (!status.initialized) return { text: '$(shield) claimtag: no vault', tooltip: 'No vault yet. Run "claimtag init" in a terminal.' };
  if (status.locked) return { text: '$(lock) claimtag: locked', tooltip: 'The vault is locked. Run "claimtag unlock" in a terminal. Open files are not checked.' };
  return { text: `$(shield) claimtag: ${status.secrets}`, tooltip: `The vault is unlocked and holds ${status.secrets} secret(s). Open files are checked for them.` };
}

export function names(hits: Hit[], secrets: Secret[]): string {
  const seen = new Set<string>();
  for (const h of hits) seen.add(secrets.find((s) => s.id === h.id)?.name ?? 'a secret');
  return [...seen].join(', ');
}

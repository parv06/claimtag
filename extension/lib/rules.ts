// Key formats alone: what is left when the search itself (engine.ts) cannot
// run. The formats are the same file the command-line tool uses.
import data from '../../rules/formats.json';
import type { Edit } from './edits';

interface Format {
  id: string;
  name: string;
  pattern: string;
}

const formats = (data as { formats: Format[] }).formats.map((f) => ({
  ...f,
  re: new RegExp(f.pattern, 'g'),
}));

// blockEnd returns where a private key ends whose first line begins at
// `start`: behind its last line, or where the lines stop to look like a key.
// The format knows the first line only, and the key is in the others.
function blockEnd(text: string, start: number, end: number): number {
  const last = /-----END [A-Z ]{0,40}PRIVATE KEY(?: BLOCK)?-----/g;
  last.lastIndex = end;
  const m = last.exec(text);
  const next = text.indexOf('-----BEGIN ', end);
  if (m && (next < 0 || m.index < next)) return m.index + m[0].length;
  let at = end;
  for (const [i, line] of text.slice(end, next < 0 ? undefined : next).split('\n').entries()) {
    if (i === 0) {
      at += /^[A-Za-z0-9+/=\\ -]*/.exec(line)![0].length; // in JSON the whole key is on this line
      if (at < end + line.trimEnd().length) break;
    } else if (/^\s*(?:[A-Za-z0-9+/=\\]*|[A-Za-z-]{1,20}: .{0,200})\s*$/.test(line)) {
      at += 1 + line.length;
    } else {
      break;
    }
  }
  return end + text.slice(end, at).trimEnd().length;
}

// applyRules finds every string that has the form of a provider key.
// A claimtag mask is never a finding.
export function applyRules(text: string): Edit[] {
  const spans: { start: number; end: number; name: string }[] = [];
  for (const f of formats) {
    f.re.lastIndex = 0;
    for (let m = f.re.exec(text); m; m = f.re.exec(text)) {
      if (m[0].length === 0) {
        f.re.lastIndex++;
        continue;
      }
      if (/x{8}$/i.test(m[0])) continue; // ghp_xxxxxxxxxxxx: the real one belongs there
      let end = m.index + m[0].length;
      if (f.id === 'private-key') end = blockEnd(text, m.index, end);
      spans.push({ start: m.index, end, name: f.name });
    }
  }
  spans.sort((a, b) => a.start - b.start || b.end - a.end);
  const numbers = new Map<string, number>(); // of a value: equal ones get the same
  const out: Edit[] = [];
  let at = 0;
  for (const s of spans) {
    if (s.start < at) continue; // inside an earlier finding
    const value = text.slice(s.start, s.end);
    if (!numbers.has(value)) numbers.set(value, numbers.size + 1);
    out.push({ start: s.start, end: s.end, with: `[hidden by claimtag: ${s.name} (${numbers.get(value)})]`, name: s.name });
    at = s.end;
  }
  return out;
}

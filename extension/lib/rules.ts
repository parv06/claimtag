// Rules mode: with no vault to ask, the extension can only recognise the
// published formats of provider keys. The formats are the same file the
// command-line tool uses.
import data from '../../rules/formats.json';
import type { Found } from './messages';

interface Format {
  id: string;
  name: string;
  pattern: string;
}

const formats = (data as { formats: Format[] }).formats.map((f) => ({
  ...f,
  re: new RegExp(f.pattern, 'g'),
}));

export interface RuleResult {
  text: string; // the text with each finding replaced
  found: Found[];
}

export function placeholder(name: string): string {
  return `[${name} removed by claimtag]`;
}

// applyRules replaces every string that has the form of a provider key.
// A claimtag mask is never a finding.
export function applyRules(text: string): RuleResult {
  const spans: { start: number; end: number; name: string }[] = [];
  for (const f of formats) {
    f.re.lastIndex = 0;
    for (let m = f.re.exec(text); m; m = f.re.exec(text)) {
      if (m[0].length === 0) {
        f.re.lastIndex++;
        continue;
      }
      spans.push({ start: m.index, end: m.index + m[0].length, name: f.name });
    }
  }
  spans.sort((a, b) => a.start - b.start || b.end - a.end);
  let out = '';
  let at = 0;
  const found: Found[] = [];
  for (const s of spans) {
    if (s.start < at) continue; // inside an earlier finding
    out += text.slice(at, s.start) + placeholder(s.name);
    at = s.end;
    if (!found.some((f) => f.name === s.name)) found.push({ name: s.name, mask: placeholder(s.name) });
  }
  return { text: out + text.slice(at), found };
}

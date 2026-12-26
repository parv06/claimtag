// Changes to a text by their places. The vault and the search both answer
// with these: the text itself is never sent back.

export interface Edit {
  start: number;
  end: number;
  with: string; // what goes there: a mask, or a note
  name: string; // what it was: a secret's name, or what the value looks like
}

// inOrder sorts edits and joins the ones that overlap, so that every
// character that is to go goes once.
export function inOrder(list: Edit[]): Edit[] {
  const out: Edit[] = [];
  for (const e of [...list].sort((a, b) => a.start - b.start || b.end - a.end)) {
    const last = out.at(-1);
    if (!last || e.start >= last.end) {
      out.push({ ...e });
    } else if (e.end > last.end) {
      last.end = e.end;
      last.with += e.with;
      if (e.name !== last.name) last.name += ` and ${e.name}`;
    }
  }
  return out;
}

export function apply(text: string, list: Edit[]): string {
  let out = '';
  let at = 0;
  for (const e of inOrder(list)) {
    out += text.slice(at, e.start) + e.with;
    at = e.end;
  }
  return out + text.slice(at);
}

// before moves places in the text that `done` has been applied to back to
// where they are in the text as it was.
export function before(list: Edit[], done: Edit[]): Edit[] {
  const steps = inOrder(done);
  const back = (place: number, end: boolean): number => {
    let shift = 0; // how much longer the text was up to here
    for (const d of steps) {
      const from = d.start - shift;
      if (place <= from) break;
      if (place < from + d.with.length) return end ? d.end : d.start; // inside what was put there
      shift += d.end - d.start - d.with.length;
    }
    return place + shift;
  };
  return list.map((e) => ({ ...e, start: back(e.start, false), end: back(e.end, true) }));
}

// names lists what the edits are about, each name once.
export function names(list: Edit[]): string {
  const all = [...new Set(list.map((e) => e.name))];
  return all.length > 5 ? `${all.slice(0, 5).join(', ')} and ${all.length - 5} more` : all.join(', ');
}

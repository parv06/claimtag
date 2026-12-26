// What can be read in a file that goes into a page.

export const MAX_TEXT = 8 << 20; // bytes: the vault looks through no more at once
const MAX_PACKED = 32 << 20; // a document with pictures in it is larger than its text

// Pictures and sound hold no text that could be looked through.
export function hasNoText(f: File): boolean {
  return /^(?:image\/(?!svg)|audio\/|video\/|font\/)/.test(f.type);
}

export type Content = { text: string } | { packed: Uint8Array } | { tooLarge: string };

// contentOf reads a file by what is in it and not by its name: a private key
// is called id_ed25519, and a password file has no ending at all.
export async function contentOf(f: File): Promise<Content> {
  const head = new Uint8Array(await f.slice(0, 8192).arrayBuffer());
  let coding = 'utf-8';
  if (head[0] === 0xff && head[1] === 0xfe) coding = 'utf-16le';
  else if (head[0] === 0xfe && head[1] === 0xff) coding = 'utf-16be';
  else if (head.includes(0) || new TextDecoder('windows-1252').decode(head.subarray(0, 5)) === '%PDF-') {
    return f.size > MAX_PACKED ? { tooLarge: '32 MB' } : { packed: new Uint8Array(await f.arrayBuffer()) };
  }
  if (f.size > MAX_TEXT) return { tooLarge: '8 MB' };
  const bytes = await f.arrayBuffer();
  try {
    return { text: new TextDecoder(coding, { fatal: true }).decode(bytes) };
  } catch {
    // Text in an older encoding: every byte is a character, and what is a
    // secret is ASCII.
    return { text: new TextDecoder('windows-1252').decode(bytes) };
  }
}

export function transferOf(files: File[], strings: [string, string][] = []): DataTransfer {
  const dt = new DataTransfer();
  for (const f of files) dt.items.add(f);
  for (const [type, data] of strings) {
    try {
      dt.setData(type, data);
    } catch {
      /* a kind of data only the browser itself may set */
    }
  }
  return dt;
}

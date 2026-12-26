import { crc32 } from 'node:zlib';

// zip packs files the simple way: each as it is, with no compression.
export function zip(files: Record<string, string | Buffer>): Buffer {
  const parts: Buffer[] = [];
  const list: Buffer[] = [];
  let at = 0;
  for (const [name, content] of Object.entries(files)) {
    const body = Buffer.from(content);
    const title = Buffer.from(name);
    const both = Buffer.alloc(26); // what the two headers of a file have in common
    both.writeUInt16LE(20, 0);
    both.writeUInt32LE(crc32(body), 10);
    both.writeUInt32LE(body.length, 14);
    both.writeUInt32LE(body.length, 18);
    both.writeUInt16LE(title.length, 22);
    parts.push(Buffer.from('PK\x03\x04'), both, title, body);
    const rest = Buffer.alloc(14);
    rest.writeUInt32LE(at, 10);
    list.push(Buffer.from('PK\x01\x02\x14\x00'), both, rest, title);
    at += 30 + title.length + body.length;
  }
  const index = Buffer.concat(list);
  const end = Buffer.alloc(18);
  end.writeUInt16LE(Object.keys(files).length, 4);
  end.writeUInt16LE(Object.keys(files).length, 6);
  end.writeUInt32LE(index.length, 8);
  end.writeUInt32LE(at, 12);
  return Buffer.concat([...parts, index, Buffer.from('PK\x05\x06'), end]);
}

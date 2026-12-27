// Plays the recordings of terminal-record.py into xterm.js, the terminal of VS Code,
// and takes pictures of what its screen shows.
//
//   node terminal-draw.mjs RECORDINGS FOLDER VSCODE NODE_MODULES [LOGO]
//
// VSCODE is VS Code's folder resources/app. xterm.js is read from there, so no
// copy of it lies in this repository. LOGO is an SVG file. FOLDER then holds the
// pictures and frames.json, which says how long each picture of the film stays and
// which ones are the still pictures.
//
// Two things are added to what the programs print: the frame of the window, and a
// thin line round each original (a box with a key) and each mask (a tag).
//
// After the mark "masked" no original may be on the screen. Every state is looked
// at, also one that is too short for a picture, and a piece of an original counts.
// If there is one, this script stops.
import { closeSync, existsSync, openSync, readFileSync, readSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const [recordings, folder, vscode, modules, logo] = process.argv.slice(2);
const { chromium } = createRequire(join(modules, '/'))('playwright-core');

// Times in milliseconds. A GIF knows no picture shorter than 20, and browsers slow
// down what is faster than that.
const KEY = 40; // from one typed letter to the next
const LEAST = 40; // a state that is gone sooner gets no picture
const MOST = 240; // longer than this nobody waits for a program
const PIECE = 10; // letters of an original in a row that count as one

const stories = [];
for (const text of readFileSync(recordings, 'utf8').trim().split('\n')) {
  const line = JSON.parse(text);
  if (Array.isArray(line)) stories.at(-1).events.push(line);
  else stories.push({ ...line, events: [] });
}

// fromVSCode returns a file of a package that VS Code brings along. The packages
// lie in one archive: a header with sizes and places, then the files.
function fromVSCode(name) {
  const loose = join(vscode, 'node_modules', name);
  if (existsSync(loose)) return readFileSync(loose, 'utf8');
  const archive = openSync(join(vscode, 'node_modules.asar'), 'r');
  const part = (at, size) => {
    const bytes = Buffer.alloc(size);
    readSync(archive, bytes, 0, size, at);
    return bytes;
  };
  const sizes = part(0, 16);
  let entry = JSON.parse(part(16, sizes.readUInt32LE(12)).toString());
  for (const step of name.split('/')) entry = entry.files[step];
  const text = part(8 + sizes.readUInt32LE(4) + Number(entry.offset), entry.size).toString();
  closeSync(archive);
  return text;
}

// The same frame as in windows-frame.py: the strip with the title is a cloakroom
// tag's, so it has a hole.
const style = `${fromVSCode('@xterm/xterm/css/xterm.css')}
  body { margin: 0; width: 1600px; background: #FBF7EE }
  .picture { padding: 37px; width: max-content }
  .window { width: 1520px; border: 3px solid #1E2A2B; border-radius: 20px; overflow: hidden; background: #16201F }
  .strip { position: relative; height: 54px; border-bottom: 2px solid #1E2A2B; background: #EFDDB8; font: bold 27px/53px "Noto Sans"; text-align: center; color: #1E2A2B }
  .strip i { position: absolute; left: 19px; top: 14px; width: 20px; height: 20px; border: 3px solid #1E2A2B; border-radius: 50%; background: #FBF7EE }
  .inside { position: relative; margin: 18px 0; width: max-content; overflow: hidden }
  .picture > img { display: block; height: 38px; margin: 29px 0 -11px auto }
  svg { position: absolute; left: 0; top: 0; overflow: visible; pointer-events: none }`;
const image = logo ? `<img src="data:image/svg+xml;base64,${readFileSync(logo, 'base64')}">` : '';
const scripts = ['@xterm/xterm/lib/xterm.js', '@xterm/addon-webgl/lib/addon-webgl.js', '@xterm/addon-unicode11/lib/addon-unicode11.js'].map(fromVSCode);

// terminal runs in the page. It makes a terminal of this size, and two functions:
// play gives it output and returns the title and the lines of the screen, show gets
// the page ready for a picture and returns its height.
function terminal({ width: cols, height: rows, originals }) {
  let size = 26;
  while (Math.floor(size * 0.602) * cols > 1490) size--; // a wide table has smaller letters
  const term = new Terminal({
    cols,
    rows,
    allowProposedApi: true,
    allowTransparency: true, // letters then have grey edges and no coloured ones
    fontFamily: '"DejaVu Sans Mono"',
    fontSize: size,
    lineHeight: 1.25,
    cursorInactiveStyle: 'block',
    scrollback: 0, // else there is a bar at the right as soon as the text scrolls
    theme: {
      background: '#16201F',
      foreground: '#E9E4D6',
      cursor: '#E9E4D6',
      yellow: '#EFDDB8', // what is typed: terminal-bashrc
      brightYellow: '#EFDDB8',
    },
  });
  term.loadAddon(new Unicode11Addon.Unicode11Addon());
  term.unicode.activeVersion = '11';
  term.open(document.querySelector('#terminal'));
  term.loadAddon(new WebglAddon.WebglAddon());
  term.onTitleChange((title) => (document.querySelector('.strip span').textContent = title));
  term.focus();
  const screen = document.querySelector('.xterm-screen').getBoundingClientRect();
  const [w, h] = [screen.width / cols, screen.height / rows];
  document.querySelector('.inside').style.marginLeft = `${Math.floor((1520 - screen.width) / 2)}px`;

  const lines = () => Array.from({ length: rows }, (_, y) => term.buffer.active.getLine(term.buffer.active.viewportY + y).translateToString());
  const marks = [[/ctag_[a-z0-9]{26}/g, 'mask'], ...originals.map((o) => [new RegExp(o.replace(/[^\w]/g, '\\$&'), 'g'), 'original'])];

  // The shapes have a hole or a key on their right, where the line has room.
  function outline() {
    let shapes = '';
    lines().forEach((line, y) => {
      for (const [what, kind] of marks) {
        for (const found of line.matchAll(what)) {
          const end = found.index + found[0].length;
          const room = line.slice(end, end + 3).trim() === '' && end + 3 <= cols;
          const [x0, x1, y0, y1] = [found.index * w - 2.5, end * w + (room ? 34 : 2), y * h + 3, (y + 1) * h - 1];
          const middle = (y0 + y1) / 2;
          if (kind === 'mask') {
            const cut = room ? 11 : 0;
            shapes += `<path d="M${x0} ${y0}H${x1 - cut}L${x1} ${y0 + cut}V${y1 - cut}L${x1 - cut} ${y1}H${x0}Z" stroke="#4DAE8A"/>`;
            if (room) shapes += `<circle cx="${x1 - 14}" cy="${middle}" r="4.5" stroke="#4DAE8A"/>`;
          } else {
            shapes += `<path d="M${x0} ${y0}H${x1}V${y1}H${x0}Z" stroke="#E0705A"/>`;
            if (room) shapes += `<path d="M${x1 - 17} ${middle}H${x1 - 5}V${middle + 6}M${x1 - 10} ${middle}V${middle + 5}" stroke="#E0705A"/><circle cx="${x1 - 21.5}" cy="${middle}" r="4.5" stroke="#E0705A"/>`;
          }
        }
      }
    });
    document.querySelector('svg').innerHTML = `<g fill="none" stroke-width="2.5">${shapes}</g>`;
  }

  window.play = async (data) => {
    await new Promise((done) => term.write(data, done));
    return [document.querySelector('.strip span').textContent, ...lines()];
  };
  window.show = async (whole) => {
    outline();
    // A still picture ends where the text ends, without the empty prompt.
    const last = lines().findLastIndex((line) => !/^\$?\s*$/.test(line)) + 1;
    document.querySelector('.inside').style.height = whole ? 'auto' : `${last * h}px`;
    await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
    return Math.ceil(document.querySelector('.picture').getBoundingClientRect().height);
  };
}

// onScreen says which original stands there, in whole or in part, also one that
// goes on in the next line or in a box.
function onScreen(lines, originals) {
  const text = lines.join('').replace(/[\s\u2500-\u257f]+/g, '');
  return originals.filter((o) => Array.from({ length: o.length - PIECE + 1 }, (_, i) => o.slice(i, i + PIECE)).some((piece) => text.includes(piece)));
}

function stop(why) {
  console.error(why);
  process.exit(1);
}

const film = [];
const stills = {};
let [number, seen, checked] = [0, false, 0];

async function play({ title, events, ...story }) {
  const page = await browser.newPage({ viewport: { width: 1600, height: 200 + story.height * 40 } });
  page.on('pageerror', (err) => stop(err.message));
  await page.setContent(`<!doctype html><style>${style}</style><div class=picture><div class=window><div class=strip><i></i><span></span></div><div class=inside><div id=terminal></div><svg></svg></div></div>${image}</div>`);
  for (const content of scripts) await page.addScriptTag({ content });
  await page.evaluate(terminal, story);

  async function picture(whole) {
    const height = await page.evaluate((w) => window.show(w), whole);
    const name = `${String(++number).padStart(4, '0')}.png`;
    // H.264 wants an even number of lines.
    await page.screenshot({ path: join(folder, name), clip: { x: 0, y: 0, width: 1600, height: height + (height % 2) }, animations: 'allow' });
    return name;
  }

  let [clock, since, before, typing, filming, masked] = [0, 0, 0, false, false, false];
  async function output(data, at) {
    const found = onScreen(await page.evaluate((d) => window.play(d), data), story.originals);
    if (!masked) seen ||= found.length > 0;
    else if (++checked && found.length) stop(`${title}: ${found.length} original(s) on the screen after the masks were put in, at second ${at}`);
  }

  for (const [at, kind, what] of events) {
    if (kind === 'o') {
      const next = clock + (typing ? KEY : Math.min((at - before) * 1000, MOST));
      if (filming && next - since >= LEAST) {
        film.push({ file: await picture(true), ms: next - since });
        since = next;
      }
      clock = next;
      await output(what, at);
    } else if (what === 'begin') [filming, clock, since] = [true, 0, 0];
    else if (what === 'typing') typing = true;
    else if (what === 'typed') typing = false;
    else if (what.startsWith('stay ')) clock += Number(what.slice(5)) * 1000;
    else if (what.startsWith('shot ')) stills[what.slice(5)] = await picture(false);
    else if (what === 'masked') {
      masked = true;
      await output('', at);
    }
    before = at;
  }
  if (filming) film.push({ file: await picture(true), ms: Math.max(clock - since, LEAST) });
  await page.close();
}

const browser = await chromium.launch({ args: ['--font-render-hinting=none', '--disable-lcd-text', '--use-angle=swiftshader', '--enable-unsafe-swiftshader'] });
for (const story of stories) await play(story);
await browser.close();

if (!seen) stop('the originals were never seen, so the search for them says nothing');
writeFileSync(join(folder, 'frames.json'), JSON.stringify({ film, stills }));
const seconds = film.reduce((sum, picture) => sum + picture.ms, 0) / 1000;
console.log(`${film.length} pictures, ${seconds.toFixed(1)} seconds; no original in ${checked} states after the masks were put in`);

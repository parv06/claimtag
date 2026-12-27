import { expect, test, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

// The tricks here live from how a browser reads HTML. So these tests run in a
// browser, on an empty page, and without the extension.
const source = readFileSync(fileURLToPath(new URL('../../lib/clean-html.ts', import.meta.url)), 'utf8');
const code = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText;

const LIST = 'p div br b strong i em u s code pre blockquote ul ol li a h1 h2 h3 h4 h5 h6 table thead tbody tr td th'.split(' ');

// look cleans each text and says what is wrong with the result: anything in it
// that is not on the list, when it is read again, and any other text when it
// is cleaned again. Then the page itself takes it in, in two ways: it has to
// read the same in it, and ran says what has run there.
async function look(page: Page, texts: string[], start = '<!doctype html>') {
  await page.goto('about:blank');
  await page.setContent(start);
  await page.evaluate((js) => {
    const exports = {} as { cleanHtml: (html: string) => string };
    new Function('exports', js)(exports);
    Object.assign(window, { clean: exports.cleanHtml, ran: [], run: (what: string) => (window as any).ran.push(what) });
    customElements.define('x-own', class extends HTMLElement { connectedCallback() { (window as any).run('x-own'); } });
    document.body.innerHTML = '<div id="live"></div><div id="edit" contenteditable></div>';
    document.addEventListener('click', (e) => e.preventDefault()); // a link does not lead away
  }, code);
  const out = await page.evaluate(([list, all]) => {
    const live = document.querySelector('#live')!;
    const edit = document.querySelector<HTMLElement>('#edit')!;
    return all.map((text) => {
      const clean: string = (window as any).clean(text);
      const wrong: string[] = [];
      if ((window as any).clean(clean) !== clean) wrong.push('cleaned again, it is another text');
      const nodes = document.createNodeIterator(new DOMParser().parseFromString(clean, 'text/html').body, NodeFilter.SHOW_ALL);
      nodes.nextNode(); // the body itself
      for (let node = nodes.nextNode(); node; node = nodes.nextNode()) {
        if (node.nodeType === Node.TEXT_NODE) continue;
        if (!(node instanceof HTMLElement) || !list.includes(node.localName)) wrong.push(node.nodeName);
        else for (const { name, value } of node.attributes) if (node.localName !== 'a' || name !== 'href' || !/^(https?:\/\/|mailto:)/.test(value)) wrong.push(`${node.localName} ${name}=${value}`);
      }
      live.innerHTML = clean;
      if (live.innerHTML !== clean) wrong.push('the page reads another text in it');
      edit.replaceChildren();
      edit.focus();
      document.execCommand('insertHTML', false, clean);
      for (const el of document.querySelectorAll<HTMLElement>('#live *, #edit *')) el.click();
      return { text, clean, wrong };
    });
  }, [LIST, texts] as const);
  await page.waitForTimeout(300); // for a picture that cannot be loaded
  return { out, ran: await page.evaluate(() => (window as any).ran as string[]) };
}

const IMG = '<img src=x onerror=run(1)>';
const tricks = [
  // event handlers, in every spelling
  IMG, '<IMG SRC=x OnErRoR=run(1)>', '<img/src=x/onerror=run(1)>', "<img src=x onerror='run(1)'", '<img src=x\nonerror\n=\nrun(1)\n>', '<img src=x onerror=&#114;un(1)>', '<img src="x` `<script>run(1)</script>"` `>',
  '<b onclick=run(1)>x</b>', '<p onfocus=run(1) tabindex=0 autofocus>x</p>', '<details open ontoggle=run(1)>x</details>', '<body onload=run(1)>x', '<div style="animation:a 1s" onanimationstart=run(1)>x</div>',
  '<a href="https://example.com/" onclick=run(1)>x</a>', '<input autofocus onfocus=run(1)>', '<marquee onstart=run(1)>x</marquee>', '<video><source onerror=run(1)></video>', '<audio src=x onerror=run(1)>',
  '<td onclick=run(1)>x</td>', '<table onclick=run(1) background=x><tr onclick=run(1)><td onclick=run(1)>x</table>',
  // scripts, whole and in pieces
  '<script>run(1)</script>', '<script src="data:text/javascript,run(1)"></script>', '<scr<script>ipt>run(1)</scr</script>ipt>', '<script>run(1)', '</script><script>run(1)</script>', '<<script>run(1)</script>',
  // drawings and formulas have rules of their own
  '<svg onload=run(1)>', '<svg><script>run(1)</script></svg>', '<svg><animate onbegin=run(1) attributeName=x dur=1s>', '<svg><a xlink:href="javascript:run(1)"><text>x</text></a></svg>',
  `<svg><foreignObject>${IMG}<b>x</b></foreignObject></svg>`, `<svg><style>${IMG}</style></svg>`, `<svg><desc>${IMG}</desc></svg>`, '<svg></p><style><a id="</style><img src=x onerror=run(1)>">',
  '<math><mtext><table><mglyph><style><!--</style><img title="--&gt;&lt;img src=x onerror=run(1)&gt;">', '<form><math><mtext></form><form><mglyph><style></math><img src=x onerror=run(1)>',
  '<math><annotation-xml encoding="text/html"><style><img src=x onerror=run(1)></style></annotation-xml></math>', '<math href="javascript:run(1)">x</math>', '<svg><use href="data:image/svg+xml,<svg id=x onload=run(1)>#x"/></svg>',
  // elements that hold text which is read as elements the second time
  `<noscript><p title="</noscript>${IMG}">`, `<noscript>${IMG}</noscript>`, `<template>${IMG}</template>`, `<div><template shadowrootmode=open>${IMG}</template></div>`, `<xmp>${IMG}</xmp>`, `<plaintext>${IMG}`,
  `<textarea>${IMG}</textarea>`, `<title>${IMG}</title>`, `<style>${IMG}</style>`, `<style></style>${IMG}`, `<iframe>${IMG}</iframe>`, `<noembed>${IMG}</noembed>`, `<noframes>${IMG}</noframes>`, `<select><option>${IMG}</select>`,
  `<select><style></select>${IMG}</style>`, `<listing>&lt;img src=x onerror=run(1)&gt;</listing>`, `&lt;img src=x onerror=run(1)&gt;`, `&amp;lt;img src=x onerror=run(1)&amp;gt;`,
  // frames, forms, and what changes the page around it
  '<iframe srcdoc="<script>parent.run(1)</script>"></iframe>', '<iframe src="javascript:parent.run(1)"></iframe>', '<object data="javascript:run(1)"></object>', '<embed src="javascript:run(1)">', '<frameset onload=run(1)><frame src=x>',
  '<form action="javascript:run(1)"><button>x</button></form>', '<button formaction="javascript:run(1)">x</button>', '<input type=image src=x formaction="javascript:run(1)">', '<isindex action="javascript:run(1)" type=image>',
  '<meta http-equiv=refresh content="0;url=javascript:run(1)">', '<base href="javascript:run(1)//"><a href="x">x</a>', '<base href="https://example.com/"><a href="x">x</a>', '<link rel=stylesheet href="data:text/css,*{display:none}">',
  // addresses
  ...['javascript:run(1)', 'JaVaScRiPt:run(1)', ' javascript:run(1)', '\u0001javascript:run(1)', 'java&#9;script:run(1)', 'java&#10;script:run(1)', 'java&#13;script:run(1)', '&#106;avascript:run(1)', '&#x6a&#x61vascript:run(1)',
    'javascript&colon;run(1)', 'javascript://example.com/%0arun(1)', 'data:text/html,<script>run(1)</script>', 'vbscript:run(1)', 'blob:https://example.com/1', 'file:///etc/passwd', 'view-source:https://example.com', '//example.com', '#x', '',
    'https://example.com/&quot; onclick=&quot;run(1)', 'https://example.com/"onclick="run(1)', 'mailto:a@example.com?subject=<img src=x onerror=run(1)>'].map((to) => `<a href="${to}">x</a>`),
  '<a href=https://example.com/ id=clean name=ran target=_top ping=https://example.com/p download style="position:fixed;inset:0">x</a>', '<a xlink:href="javascript:run(1)">x</a>', '<a>x</a>',
  // comments and other signs
  `<!--><img src=x onerror=run(1)>-->`, `<!-- --!>${IMG}-->`, `<!-${IMG}->`, `<![CDATA[${IMG}]]>`, `<?xml ${IMG}?>`, `<!doctype x [${IMG}]>`, `<!--[if gte IE 4]>${IMG}<![endif]-->`,
  // not closed, closed twice, one in the other
  `<b>${IMG}`, `<b <img src=x onerror=run(1)>>`, `</b>${IMG}`, `<b></b onclick=run(1)>`, `<a href="https://example.com/`, `<a href="https://example.com/">1<table><td><a href="https://example.com/2">2</a></table>3</a>`,
  '<table><b>x</b><tr><td>y', '<td>x</td><li>y</li></ul></p>', '<p><div><p>x</div></p>', '<h1><h2>x', '<ul><ul><li><table><li>x', '<pre>\n\nx</pre>', `<b>${'<i>'.repeat(600)}x`,
  // a form answers to the names of its fields
  `<form><input name=firstChild><input name=nextSibling><input name=parentNode><input name=childNodes><input name=attributes>${IMG}x</form>`, `<form><input name=localName><input name=namespaceURI><input name=nodeType>${IMG}x</form>`,
  `<form style="white-space: pre"><input name=getAttribute><input name=closest>${IMG}x  y</form>`, `<div><input form=f name=firstChild><input form=f name=nextSibling><form id=f>${IMG}</form></div>`, `<img name=body><img name=createTreeWalker><img name=documentElement>${IMG}x`,
  // elements that the page itself has made
  '<x-own>x</x-own>', '<div is=x-own>x</div>',
];

// The second is how a page without a doctype is read: by the rules of old.
for (const start of ['<!doctype html>', '<p>']) {
  test(`nothing in a formatted text gets through but what is on the list, on a page that starts with ${start}`, async ({ page }) => {
    const { out, ran } = await look(page, tricks, start);
    for (const { text, clean, wrong } of out) expect(wrong, `${text}\n  became ${clean}`).toEqual([]);
    expect(ran).toEqual([]);
  });
}

test('these tricks do run where nobody cleans them', async ({ page }) => {
  await page.goto('about:blank');
  const count = await page.evaluate(async (all) => {
    Object.assign(window, { ran: 0, run: () => (window as any).ran++ });
    document.body.innerHTML = '<div id="edit" contenteditable></div>';
    for (const text of all) {
      const edit = document.querySelector<HTMLElement>('#edit')!;
      edit.replaceChildren();
      edit.focus();
      document.execCommand('insertHTML', false, text);
    }
    await new Promise((r) => setTimeout(r, 300));
    return (window as any).ran as number;
  }, tricks.filter((t) => !/frameset|refresh|<base/.test(t)));
  expect(count).toBeGreaterThan(20);
});

test('the format that is on the list stays as it is', async ({ page }) => {
  const same = [
    '<p>One <b>two</b> <strong>three</strong> <i>four</i> <em>five</em> <u>six</u> <s>seven</s> <code>a &lt; b &amp;&amp; c</code></p>',
    '<h1>1</h1><h2>2</h2><h3>3</h3><h4>4</h4><h5>5</h5><h6>6</h6><blockquote>x<br>y</blockquote>',
    '<ul><li>one<ol><li>two</li></ol></li></ul><pre>a\n  b\n</pre>',
    '<a href="https://example.com/a?b=1&amp;c=2#d">x</a> <a href="mailto:a@example.com">y</a>',
    '<table><thead><tr><th>a</th></tr></thead><tbody><tr><td>b</td></tr></tbody></table>',
    'Grüße, 日本語, עברית&nbsp;und mehr',
    ' a space <b>before</b> and after ',
  ];
  const { out } = await look(page, same);
  expect(out.map((o) => o.clean)).toEqual(same);
});

test('what a browser puts around a copied text is gone, and the text is not', async ({ page }) => {
  const { out } = await look(page, [
    '<meta charset="utf-8"><b style="color:red">hello</b> <span style="font-size:20px">you</span>',
    '<html><head><style>p{color:red}</style></head><body><!--StartFragment--><p class=MsoNormal>one<o:p></o:p></p><!--EndFragment--></body></html>',
    '<b style="font-weight:normal" id="docs-internal-guid-1"><p dir=ltr><span>not bold</span></p></b><b>bold</b>',
    '<article>one</article><section>two</section><dl><dt>three<dd>four</dl>',
    '<a href="/way/without/a/site">x</a><font color=red>y</font><custom-one>z</custom-one>',
    '<div style="display:none">hidden before</div>',
    '<img src="https://example.com/a.png" alt="a">', '<p> </p><br>', '',
    // Spaces that count: by an element of their own they stay. By a style they
    // would be lost, and the plain text is taken in place of this one.
    '<pre style="white-space: pre-wrap"><code style="white-space: pre">a:\n  b: 1</code></pre>',
    '<div style="font-family: monospace; white-space: pre;"><div><span>a:</span></div><div><span>  b: 1</span></div></div>',
    '<span style="white-space-collapse: preserve; text-wrap-mode: wrap">  b: 1</span>',
    '<p><span style="white-space:pre;white-space:pre-wrap;">Some </span><b style="white-space: pre-wrap">bold</b><span style="white-space: pre-wrap"> words</span></p>',
    '<div style="white-space: pre-wrap"><p style="white-space: normal">two\n  words</p></div>',
  ]);
  expect(out.map((o) => o.clean)).toEqual([
    '<b>hello</b> you', '<p>one</p>', '<p>not bold</p><b>bold</b>', '<div>one</div><div>two</div><div><div>three</div><div>four</div></div>', 'xyz', '<div>hidden before</div>', '', '', '',
    '<pre><code>a:\n  b: 1</code></pre>', '', '', '<p>Some <b>bold</b> words</p>', '<div><p>two\n  words</p></div>',
  ]);
});

test('no mixture of such pieces gets through', async ({ page }) => {
  const names = [...LIST, ...'span img svg math style script noscript template title textarea select option button form input iframe foreignObject desc mtext mglyph annotation-xml table caption colgroup col body html head frameset x-own details xmp plaintext noembed object section font'.split(' ')];
  const attributes = ['onclick=run(1)', 'onerror=run(1) src=x', 'onload=run(1)', 'href="javascript:run(1)"', 'href="https://example.com/"', 'href=x', 'style="font-weight:400"', 'title="</p><img src=x onerror=run(1)>"', 'title=\'--><img src=x onerror=run(1)>\'', 'name=firstChild', 'id=clean', 'encoding=text/html', 'shadowrootmode=open'];
  const others = ['x', ' ', '\n', '&lt;', '&amp;lt;img src=x onerror=run(1)&gt;', '"', "'", '<', '>', '<!--', '-->', '--!>', '<![CDATA[', ']]>', '</', '/>', '<?', '\u0000', '<img src=x onerror=run(1)>'];
  // The same numbers each time, so that what is found can be found again.
  let seed = 20261227;
  const upTo = (n: number) => {
    seed = (Math.imul(seed ^ (seed >>> 15), seed | 1) + 0x6d2b79f5) | 0;
    return (((seed ^ (seed >>> 14)) >>> 0) % n) as number;
  };
  const any = <T>(list: T[]) => list[upTo(list.length)]!;
  const piece = () => {
    const kind = upTo(10);
    if (kind < 5) return `<${any(names)}${upTo(2) ? ` ${any(attributes)}` : ''}>`;
    return kind < 8 ? `</${any(names)}>` : any(others);
  };
  const texts = Array.from({ length: 6000 }, () => Array.from({ length: 1 + upTo(14) }, piece).join(''));
  const { out, ran } = await look(page, texts);
  expect(out.filter((o) => o.wrong.length > 0).slice(0, 5)).toEqual([]);
  expect(ran).toEqual([]);
  expect(out.filter((o) => o.clean !== '').length).toBeGreaterThan(1000); // it does not just throw everything away
});

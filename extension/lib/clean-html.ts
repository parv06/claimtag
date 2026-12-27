// Formatted text on its way from the clipboard into a page.
//
// What stands there as text/html is up to the page that it was copied from,
// and that page can put a script in it: in an attribute such as onerror, in
// the address of a link, in a drawing. When the browser itself pastes, it
// takes all of that out. insertHTML does not, and what it puts in runs as the
// page that the user pastes into.
//
// So nothing of that text goes on as it is. It is read in a document that runs
// nothing, and what is inserted is made anew: fresh elements from the short
// list below, the text between them, and no attribute but the address of a
// link. Leave it so. It would be shorter to copy what was read and to take out
// what is known to be harmful, and it would be wrong with the next trick.

const KEPT = new Set('p div br b strong i em u s code pre blockquote ul ol li a h1 h2 h3 h4 h5 h6 table thead tbody tr td th'.split(' '));

// These stand on lines of their own. Each becomes a div, or two lines would
// run into one.
const LINES = new Set('address article aside center dd details dl dt fieldset figcaption figure footer form header hgroup main nav section summary'.split(' '));

// These go with everything in them: what they hold is no text of the page. Of
// every other element only the element goes, and what is in it stays.
const GONE = new Set(
  (
    'head title style script noscript template iframe frameset noframes object embed applet noembed xmp plaintext ' +
    'textarea select datalist button output progress meter img picture video audio canvas map'
  ).split(' '),
);

const HTML = 'http://www.w3.org/1999/xhtml';
const SCHEMES = ['http:', 'https:', 'mailto:'];

function addressOf(link: Element): string {
  try {
    const url = new URL(link.getAttribute('href') ?? '');
    return SCHEMES.includes(url.protocol) ? url.href : '';
  } catch {
    return ''; // an address without a site, as in "#top"
  }
}

// Two styles are looked at before they are left behind. A text from Google
// Docs stands as a whole in a <b> that is not bold. And in code out of an
// editor it is a style that makes the spaces at the beginning of a line count.
const NOT_BOLD = /font-weight\s*:\s*(normal|[1-4]00)/i;
const SPACES = /white-space[a-z-]*\s*:\s*(\w+)/i;

function madeAnew(html: string): string {
  // Read as a page reads what is put into it. Both documents come from the
  // parser: a page can have an element that is called "implementation", and
  // then document.implementation is that.
  const read = (text: string) => new DOMParser().parseFromString(`<!doctype html><body>${text}`, 'text/html');
  const made = read('');
  const top = made.createElement('div');
  let spacesLost = false;
  // For the same reason the walker goes from node to node, and an attribute is
  // asked for in this way: a form answers to the names of the fields in it.
  const walker = made.createTreeWalker(read(html), NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
  const styleOf = (el: Element) => Element.prototype.getAttribute.call(el, 'style') ?? '';
  const walk = (into: Element, spacesCount: boolean) => {
    if (!walker.firstChild()) return;
    do {
      const node = walker.currentNode;
      if (node instanceof Text) {
        if (spacesCount && /\s{2}|[\t\n]/.test(node.data) && !into.closest('pre')) spacesLost = true;
        into.append(made.createTextNode(node.data));
        continue;
      }
      const el = node as Element;
      const name = el.localName;
      if (el.namespaceURI !== HTML || GONE.has(name)) continue;
      let tag = KEPT.has(name) ? name : LINES.has(name) ? 'div' : '';
      const address = tag === 'a' ? addressOf(el) : '';
      if ((tag === 'a' && !address) || ((tag === 'b' || tag === 'strong') && NOT_BOLD.test(styleOf(el)))) tag = '';
      let next = into;
      if (tag) {
        next = made.createElement(tag);
        if (address) next.setAttribute('href', address);
        into.append(next);
      }
      const spaces = SPACES.exec(styleOf(el))?.[1];
      walk(next, spaces ? /^(pre|break)/i.test(spaces) : spacesCount);
    } while (walker.nextSibling());
    walker.parentNode();
  };
  walk(top, false);
  return spacesLost || !top.textContent!.trim() ? '' : top.innerHTML;
}

// textAsHtml is a text as HTML that holds nothing else. The sign at its end is
// the one that the browser itself makes for a line break there. Without it,
// what the user types next would stand on the line before.
export function textAsHtml(text: string): string {
  const safe = text.replace(/\r\n?/g, '\n').replace(/&/g, '&amp;').replace(/</g, '&lt;');
  return safe.endsWith('\n') ? `${safe}<br class="Apple-interchange-newline">` : safe;
}

// cleanHtml returns formatted text that holds nothing but what is on the list
// above, or nothing: then the plain text is the one to take. What it returns,
// it has read again and made to the very same text, so that is all that the
// page will read in it, too.
export function cleanHtml(html: string): string {
  let text = html;
  for (let round = 0; round < 6; round++) {
    const next = madeAnew(text);
    if (next === text) return text;
    text = next;
  }
  return '';
}

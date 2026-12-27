# The logo

At a cloakroom you hand over your coat and keep a tag with a number. claimtag does the same with a secret: the vault keeps the original, and your files keep the tag. So the icon is a tag, and where a tag has the hole for its string, this one has a keyhole. In the word, *tag* is green. The pictures of this project use that green for one thing: a mask.

| File | For |
| --- | --- |
| `logo.svg`, `logo-dark.svg` | Icon and word, on a light and on a dark ground. Take these first |
| `wordmark.svg`, `wordmark-dark.svg` | The word alone, where the icon is close by already |
| `logo-mono.svg` | One colour: that of the text around it when it stands inside a page, and black in a file of its own |
| `icon.svg` | The icon alone, on any ground |
| `icon.png` | The same with a margin, 512 by 512, for a place that asks for a square picture |
| `social-preview.png` | 1280 by 640. GitHub shows it for a link to the repository once it is set there: Settings, General, Social preview |

| Colour | On a light ground | On a dark ground | Where the ground is not known |
| --- | --- | --- | --- |
| Ink | `#1E2A2B` | `#F3EEDF` | |
| Green | `#1F7A5C` | `#4EBC97` | `#258F6C`, with a white keyhole |

**Room.** Leave as much free on every side as the small letters are high. The files have no margin of their own, except `icon.png`. With less than 120 pixels of width, take the icon without the word.

**Please do not** set the word in a font, give either part another colour, stretch or turn it, or add a frame or a shadow. And do not use it for another program, or in a way that looks as if this project stood behind something that it has not made.

The letters are outlines drawn for this word, so no font is needed. Every file comes from one script, the small icons of the browser extension and the editor plugins too:

    python3 scripts/media/logo.py

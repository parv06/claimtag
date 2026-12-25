# The clipboard guard

`claimtag clipboard watch` swaps a copied secret for its mask. You copy a key from a terminal or a cloud console; a moment later the clipboard holds the same text with the key replaced by its mask, and that is what the next paste gives.

It is for Linux. macOS and Windows have no guard yet.

## Use

    claimtag clipboard watch              # runs until you stop it
    claimtag clipboard install            # or: start it each time you sign in to the desktop
    claimtag clipboard status             # is it installed, is it running, can the display be watched
    claimtag clipboard copy STRIPE_KEY    # put an original on the clipboard, for one paste

`install` shows the systemd user unit in full and asks before it writes it. `uninstall` takes it away again.

`--primary` (for `watch` and `install`) also guards what you mark with the mouse and paste with the middle button. It is off unless asked for, because taking that selection over clears the marking in the program you marked it in.

The vault has to be unlocked: a locked vault cannot recognise a secret. The guard says so once, keeps running, and checks again after `claimtag unlock`.

## What happens to a copy

1. The display tells the guard that the clipboard has a new owner. Nothing is polled.
2. The guard asks the owner which forms it offers. A picture, a file or anything else that is not text is left alone and never read.
3. It reads the text and sends it to the vault over the vault's local socket, which masks it the same way `claimtag filter` does: known originals, also in the usual encodings (base64, hex, URL-escaped and so on).
4. If nothing was found, that is the end: the clipboard still belongs to the program you copied from, with every form it offered.
5. If a secret was found, the guard takes the clipboard over and offers the masked text as plain text. Other forms of the same copy, such as HTML from a web page, are gone with the old owner.

What you copy is held in memory only, wiped after use, and never written to a file or a log. The audit log gets one line per copy: the time, and which secrets were found, by id. A copy larger than 8 MiB is not checked, and the guard says so.

## Putting an original on the clipboard on purpose

With the guard running, a copied original never stays. When you do want to paste one, for example into a provider's web console:

    claimtag clipboard copy NAME [--seconds 30]

It asks for the passphrase again, as `reveal` does, and is refused to a program that an AI tool started. The original is then on the clipboard for one paste. After that paste, or after the time is up (30 seconds unless you say otherwise, 300 at most), the clipboard is cleared. If you copy something else first, that copy is left alone.

The guard recognises a clipboard that `clipboard copy` filled, by a form it offers (`_CLAIMTAG_RELEASED`), and does not read it. This marker is not a secret and needs none: a program that could fake it already holds the original. The clipboard also carries the hint `x-kde-passwordManagerHint = secret`, which asks clipboard history tools not to keep it.

## What it cannot do

- **The swap comes after the copy.** For a moment the clipboard holds the original. A program that reads the clipboard in that moment gets it. A clipboard history tool does exactly that, so it will record the original before the guard has swapped it. In the container test the moment was 0.5 to 1.0 ms for an ordinary copy and 30 ms for a copy of 1.3 MB, counted from when the guard learned of the copy until it owned the clipboard. The guard prints this figure for every swap.
- **A secret the vault does not know is not recognised.** The guard matches the secrets in your vault. It does not guess from the shape of a text.
- **Disguises.** A secret that was changed on purpose, for example with every character doubled, is not found. This is the same limit `claimtag filter` has.
- **A program that puts the original back.** If another program takes the clipboard back with the same text each time it is swapped, the guard stops after five swaps in three seconds, says so, and leaves that clipboard alone for ten seconds. Otherwise the two would take it from each other without end.
- **One paste is counted per program.** `clipboard copy` serves the first program that asks for the text. A clipboard history tool that ignores the hint is such a program: it uses up the paste and keeps the original.

## How it works

The guard is an X11 program. On X11 the clipboard is not a store: the program you copied from owns it and answers each paste. The guard asks the display to be told when the owner changes (the XFIXES extension), reads the text as any pasting program would, and when it has to, becomes the owner itself and answers with the masked text.

The X11 protocol is spoken directly over the display's local socket, in Go, with no C library: `internal/x11` holds the few requests this needs. A display on another machine is refused, since the clipboard would cross the network in clear.

**Wayland.** A Wayland desktop gives ordinary programs no way to watch the clipboard in the background, on purpose. The guard therefore runs through XWayland, the X11 server that Wayland desktops keep for older programs. This works where the desktop keeps the X11 clipboard and the Wayland clipboard in step for a program that has no window in front. GNOME does. Sway, Hyprland and KDE Plasma are not known to: there an X11 program may only change the clipboard while one of its windows has the focus, so the guard would see a copy and be unable to swap it. For those desktops the right tool is a guard that speaks Wayland's own clipboard-control protocol, which claimtag does not have yet.

## What was tested

| Where | What | Result |
| --- | --- | --- |
| X.Org server without a screen (Xvfb), in a container, with `xclip` as the other program | Everything in the list below. `packaging/test-clipboard.sh` repeats it | Passes |
| Ubuntu 24.04, GNOME Shell 46, Wayland session, XWayland 23.2.6, 26 December 2026 | One made-up text put on the primary selection, once by an X11 program (`xclip`) and once by a Wayland program (`wl-copy`), and read back by the same kind (`wl-paste`) | Swapped for the mask both times |

The list for the first row: text without a secret is left alone; a secret alone, inside a line, in base64, two different ones, and the same one twice are each swapped for exactly what `claimtag filter` gives; all text forms the guard offers hold the mask; a copy of 1.3 MB, which arrives in pieces, is swapped; the next copy belongs to its own program again; a copy that is not text is not touched; the primary selection is left alone unless asked for, and guarded when asked for; a secret copied before the guard started is swapped when it starts; a locked vault is reported, and checking resumes after the unlock; `clipboard copy` serves one paste, clears the clipboard after it, after the time limit, and not at all when something else was copied meanwhile; a wrong passphrase puts nothing on the clipboard; the loop stop engages; the guard ends with an error when the display goes away; the authorisation cookie is used, and a wrong one is reported; nothing the guard prints or logs holds an original.

**Not tested:**

- The clipboard selection itself on a real desktop session. On the real GNOME session only the primary selection was used, so that nothing the owner had copied was touched. Both selections take the same path through GNOME's window manager.
- GNOME 50 (Ubuntu 26.04), KDE Plasma, Sway, Hyprland, and any X11 desktop session other than Xvfb.
- `claimtag clipboard install` to the end. The unit's text is checked by `systemd-analyze verify`; enabling it was not run.
- How clipboard history tools treat the hint.

To try it on your own desktop, with a made-up text on the primary selection and nothing of yours read or shown:

    CLAIMTAG_LIVE=1 go test -run TestLive -v ./internal/clip/

On GNOME, `wl-copy` and `wl-paste` take the keyboard focus for a moment, so run it when you are not typing.

## Why a security tool may flag it

A program that watches the clipboard and replaces what is on it looks, from outside, like the malware that swaps a copied wallet address for the thief's. The differences are in the source, which is here to read: the guard only ever replaces text with a masked copy of the same text, it sends what it reads to nothing but the vault's local socket, and it has no network code.

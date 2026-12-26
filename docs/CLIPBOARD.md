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

The guard takes the clipboard as of the display's time before it read the copy. If you copy something else while the first copy is still being read and checked, the display passes the guard's request over: your newer copy stays, and is checked in its turn.

One copy is read at a time. A program has 2 seconds to answer, 5 seconds for each piece of a large copy, and 30 seconds for the whole of it. A program that is slower is given up on, and the guard says that this copy was not checked. What such a program still sends afterwards is thrown away and is not mixed into the next copy.

What you copy is held in memory only, wiped after use, and never written to a file or a log. The audit log gets one line per copy: the time, and which secrets were found, by id. A copy larger than 8 MiB is not checked, and the guard says so.

## Putting an original on the clipboard on purpose

With the guard running, a copied original never stays. When you do want to paste one, for example into a provider's web console:

    claimtag clipboard copy NAME [--seconds 30]

It asks for the passphrase again, as `reveal` does, and is refused to a program that an AI tool started. The original is then on the clipboard for one paste. After that paste, or after the time is up (30 seconds unless you say otherwise, 300 at most), the clipboard is cleared. If you copy something else first, that copy is left alone.

The guard recognises a clipboard that `clipboard copy` filled, by a form it offers (`_CLAIMTAG_RELEASED`), and does not read it. This marker is not a secret and needs none: a program that could fake it already holds the original. The clipboard also carries the hint `x-kde-passwordManagerHint = secret`, which asks clipboard history tools not to keep it.

**The desktop's own keeper of the clipboard.** GNOME's window manager keeps every clipboard: it asks for the text the moment something is copied (1 to 2 ms later, in the test), and offers that text again when the program that copied it has gone. It takes no notice of the hint. Given the original, it would use up the one paste before you could paste, and would put the original back on the clipboard if the command were killed. So for the first quarter of a second `clipboard copy` lists the text among its forms and refuses to give it. The keeper's question is refused, and it has nothing to keep. The line that tells you the original is on the clipboard appears after that quarter second. GNOME writes one line to the journal for each refused question (`Failed to store clipboard`).

Whatever ends the command, it gives the clipboard up first: after the paste, when the time is up, and when you stop it with Ctrl-C or close its terminal. Stopped that way it says `Stopped. The clipboard no longer holds it.` and ends with the exit status of an interrupted program (130 for Ctrl-C). A keeper offers again what it holds of a program that went away, and not what a program gave up itself.

## What it cannot do

- **The swap comes after the copy.** For a moment the clipboard holds the original. A program that reads the clipboard in that moment gets it. A clipboard history tool does exactly that, so it will record the original before the guard has swapped it. GNOME's window manager reads every copy too, and holds it in its memory. Once the guard has swapped the copy, what the window manager holds, and offers when the guard has gone, is the mask (tested). In the container test the moment was 0.5 to 1.0 ms for an ordinary copy and 30 ms for a copy of 1.3 MB, counted from when the guard learned of the copy until it owned the clipboard. The guard prints this figure for every swap.
- **No choice of which program may paste.** `clipboard copy` hands the original to the first program that asks, whichever it is. A desktop extension that lets only a chosen program paste was considered and not built. On GNOME the window manager's own clipboard interface (Mutter 14, as GNOME 46 ships it: `Meta.Selection.transfer_async` and `Meta.SelectionSource.read_async`) says what kind of content is asked for and nothing about who asks, so an extension could not tell one program from another either. What an extension could do, swap a copied secret, the guard does without one.
- **A secret the vault does not know is not recognised.** The guard matches the secrets in your vault. It does not guess from the shape of a text.
- **Disguises.** A secret that was changed on purpose, for example with every character doubled, is not found. This is the same limit `claimtag filter` has.
- **A program that puts the original back.** If another program takes the clipboard back with the same text each time it is swapped, the guard stops after five swaps in three seconds, says so, and leaves that clipboard alone for ten seconds. Otherwise the two would take it from each other without end.
- **One paste is counted per program, for 0.4 seconds.** `clipboard copy` serves the first program that asks for the text once the first quarter second is over, and that program again for 0.4 seconds, because some ask twice for one paste, in two forms. On GNOME under Wayland the window manager fetches a paste for every Wayland program, so there "that program" means any Wayland program. A clipboard history tool that asks after the first quarter second and ignores the hint is such a program as well: it uses up the paste and keeps the original.
- **A keeper that asks late.** On a desktop so busy that its keeper asks only after the first quarter second, the keeper's question is the one paste. Your own paste then gives nothing, and you run the command again. The keeper holds the original in its memory until the next copy and does not offer it, because the command gives the clipboard up itself. Only if the command is killed outright in the 0.4 seconds after such a late question does GNOME put the original back on the clipboard. Copying anything else clears it.

## How it works

The guard is an X11 program. On X11 the clipboard is not a store: the program you copied from owns it and answers each paste. The guard asks the display to be told when the owner changes (the XFIXES extension), reads the text as any pasting program would, and when it has to, becomes the owner itself and answers with the masked text.

The X11 protocol is spoken directly over the display's local socket, in Go, with no C library: `internal/x11` holds the few requests this needs. A display on another machine is refused, since the clipboard would cross the network in clear.

On Linux a display is used only when its socket is held by you or by root, which the kernel is asked before anything is sent. The folder of the display sockets can be written by every user of the machine: where no X server holds a display number, for example one left over in a terminal from an earlier session, another user could listen in its place and would be handed what you copy. Such a display is refused with a message that names the user id. Root may use any display.

**Wayland.** A Wayland desktop gives ordinary programs no way to watch the clipboard in the background, on purpose. The guard therefore runs through XWayland, the X11 server that Wayland desktops keep for older programs. This works where the desktop keeps the X11 clipboard and the Wayland clipboard in step for a program that has no window in front. GNOME does. Sway, Hyprland and KDE Plasma are not known to: there an X11 program may only change the clipboard while one of its windows has the focus, so the guard would see a copy and be unable to swap it. For those desktops the right tool is a guard that speaks Wayland's own clipboard-control protocol, which claimtag does not have yet.

## What was tested

| Where | What | Result |
| --- | --- | --- |
| X.Org server without a screen (Xvfb), in a container, with `xclip` as the other program | Everything in the list below. `packaging/test-clipboard.sh` repeats it | Passes |
| Ubuntu 24.04, GNOME Shell 46, Wayland session, XWayland 23.2.6, 26 December 2026 | One made-up text put on the primary selection, once by an X11 program (`xclip`) and once by a Wayland program (`wl-copy`), and read back by the same kind (`wl-paste`) | Swapped for the mask both times |
| The same GNOME Shell 46, started a second time without a screen, with a home folder and message buses of its own, 26 December 2026. `packaging/test-clipboard-gnome.sh` repeats it | The clipboard selection itself, with the window manager's keeper at work. `clipboard copy`: the keeper's question at the copy is refused and is not the paste; a paste by an X11 program, and a paste that the window manager fetches as it does for a Wayland program, each give the original once; nothing is left after the paste, after the time limit, after Ctrl-C and after the command was killed. `clipboard watch`: a copy made by an X11 program and a copy made on the Wayland side are both swapped for the mask, for X11 and for Wayland programs; after the guard has gone the keeper offers the mask | 21 checks pass. Against the version before the keeper was known, the same test fails in four places: there the keeper's question used up the paste, and your own paste gave nothing |

The list for the first row: text without a secret is left alone; a secret alone, inside a line, in base64, two different ones, and the same one twice are each swapped for exactly what `claimtag filter` gives; all text forms the guard offers hold the mask; a copy of 1.3 MB, which arrives in pieces, is swapped; the next copy belongs to its own program again; a copy that is not text is not touched; the primary selection is left alone unless asked for, and guarded when asked for; a secret copied before the guard started is swapped when it starts; a locked vault is reported, and checking resumes after the unlock; `clipboard copy` serves one paste, clears the clipboard after it, after the time limit, and not at all when something else was copied meanwhile; with a stand-in for a desktop's keeper, which asks at once and offers again what it was given when its owner goes away, the keeper is given nothing, also when the command is killed, and offers nothing again when the command ends or is stopped after a late question; two questions from two windows of one program are one paste, and a second program gets nothing; a wrong passphrase puts nothing on the clipboard; the loop stop engages; the guard ends with an error when the display goes away; the authorisation cookie is used, and a wrong one is reported; nothing the guard prints or logs holds an original.

Also tested with Xvfb, with stand-in programs: a copy made while the guard checks the one before it stays, and a program that sends its copy in pieces without end is given up on after the time allowed, with the next five copies swapped as they should be.

**Not tested:**

- A real program on the Wayland side, such as a browser or a terminal. In the test with the second GNOME Shell the Wayland side is played through the window manager's remote-desktop interface, which reads and offers the clipboard as the window manager does for a Wayland program.
- The clipboard selection on the desktop session a person is signed in to. There only the primary selection was used, so that nothing the owner had copied was touched. The window manager's keeper looks after the clipboard selection only, which is why the second shell was needed.
- GNOME 50 (Ubuntu 26.04), KDE Plasma, Sway, Hyprland, and any X11 desktop session other than Xvfb.
- `claimtag clipboard install` to the end. The unit's text is checked by `systemd-analyze verify`; enabling it was not run.
- How clipboard history tools treat the hint. GNOME Shell 46 does not follow it.
- A display whose socket belongs to another user. The rule is tested, and so is the reading of a socket's user from the kernel for a socket of the test's own. A second user was not set up.
- That a late piece from a program that was given up on is kept out of the next copy. The guard moves to another property for it, and the test with the endless copy passes with and without that step.

To try it on your own desktop, with a made-up text on the primary selection and nothing of yours read or shown:

    CLAIMTAG_LIVE=1 go test -run TestLive -v ./internal/clip/

On GNOME, `wl-copy` and `wl-paste` take the keyboard focus for a moment, so run it when you are not typing.

## Why a security tool may flag it

A program that watches the clipboard and replaces what is on it looks, from outside, like the malware that swaps a copied wallet address for the thief's. The differences are in the source, which is here to read: the guard only ever replaces text with a masked copy of the same text, it sends what it reads to nothing but the vault's local socket, and it has no network code.

#!/bin/sh
# Runs the clipboard commands against a real GNOME Shell: a second one, without
# a screen, with a home folder, a runtime folder and message buses of its own.
# The desktop you are signed in to, and what you have copied there, are not
# touched. Needs gnome-shell, dbus-run-session, dbus-daemon, python3 with gi,
# and xclip. The secret is a made-up value and is never printed.
#   go build -o bin/ ./cmd/... && packaging/test-clipboard-gnome.sh
#
# What it is for: GNOME's window manager keeps every clipboard. It asks for the
# text the moment something is copied, and offers it again when the program
# that copied it has gone. 'claimtag clipboard copy' must not hand it the
# original, and must leave nothing behind when it ends, is stopped or is killed.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
BIN=$here/../bin
for tool in gnome-shell dbus-run-session dbus-daemon python3 xclip; do
    command -v "$tool" >/dev/null || { echo "$tool is not installed"; exit 1; }
done
python3 -c 'from gi.repository import Gio, GLib' 2>/dev/null || { echo "python3 has no gi module (python3-gi)"; exit 1; }
[ -x "$BIN/claimtag" ] && [ -x "$BIN/claimtagd" ] || { echo "build first: go build -o bin/ ./cmd/..."; exit 1; }

T=$(mktemp -d)
mkdir -p "$T/home" "$T/run" "$T/vault"
chmod 700 "$T/run"
pass=0; fail=0
ok()  { pass=$((pass+1)); echo "ok    $*"; }
bad() { fail=$((fail+1)); echo "FAIL  $*"; }
cleanup() {
    for f in guard service shell sysbus; do
        [ -s "$T/$f.pid" ] && kill "$(cat "$T/$f.pid")" 2>/dev/null || true
    done
    # The shell takes its helpers with it. Give them a moment, then make
    # sure nothing is mounted below the folder before it is removed.
    i=0; while [ -s "$T/shell.pid" ] && kill -0 "$(cat "$T/shell.pid")" 2>/dev/null && [ $i -lt 100 ]; do sleep 0.1; i=$((i+1)); done
    sleep 1
    if grep -q " $T/" /proc/mounts; then
        echo "something is still mounted below $T; the folder is left as it is"
    else
        rm -r "$T"
    fi
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP

# GNOME Shell asks systemd to start its X11 helper services and gives up on
# X11 programs when that fails. On the private bus there is no systemd, so a
# stand-in says yes and starts nothing.
cat > "$T/systemd-standin.py" <<'EOF'
from gi.repository import Gio, GLib
XML = """<node><interface name="org.freedesktop.systemd1.Manager">
  <method name="GetUnit"><arg type="s" direction="in"/><arg type="o" direction="out"/></method>
  <method name="StartUnit"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="o" direction="out"/></method>
  <method name="StopUnit"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="o" direction="out"/></method>
  <method name="Subscribe"/>
  <signal name="JobRemoved"><arg type="u"/><arg type="o"/><arg type="s"/><arg type="s"/></signal>
</interface></node>"""
PATH, jobs = "/org/freedesktop/systemd1", [0]
def call(conn, sender, path, iface, method, params, inv):
    if method == "GetUnit":
        inv.return_value(GLib.Variant("(o)", (PATH + "/unit/x",)))
    elif method in ("StartUnit", "StopUnit"):
        jobs[0] += 1
        n, unit, job = jobs[0], params.unpack()[0], "%s/job/%d" % (PATH, jobs[0])
        inv.return_value(GLib.Variant("(o)", (job,)))
        GLib.timeout_add(50, lambda: conn.emit_signal(None, PATH, "org.freedesktop.systemd1.Manager", "JobRemoved",
                                                    GLib.Variant("(uoss)", (n, job, unit, "done"))) and False)
    else:
        inv.return_value(None)
def got_bus(conn, name):
    conn.register_object(PATH, Gio.DBusNodeInfo.new_for_xml(XML).interfaces[0], call, None, None)
Gio.bus_own_name(Gio.BusType.SESSION, "org.freedesktop.systemd1", Gio.BusNameOwnerFlags.NONE, got_bus, None, None)
GLib.MainLoop().run()
EOF

# The window manager's side of the clipboard, as a Wayland program meets it:
# a paste that the window manager fetches, and a copy that it is offered.
# Says what kind of thing a paste gave, never the text.
cat > "$T/wm.py" <<'EOF'
import os, sys, time
from gi.repository import Gio, GLib
addr, what, valuefile = sys.argv[1], sys.argv[2], sys.argv[3]
want = open(valuefile, "rb").read()
bus = Gio.DBusConnection.new_for_address_sync(
    addr, Gio.DBusConnectionFlags.AUTHENTICATION_CLIENT | Gio.DBusConnectionFlags.MESSAGE_BUS_CONNECTION, None, None)
NAME = "org.gnome.Mutter.RemoteDesktop"
path = bus.call_sync(NAME, "/org/gnome/Mutter/RemoteDesktop", NAME, "CreateSession", None, None, 0, 5000, None).unpack()[0]
S, TEXT = NAME + ".Session", "text/plain;charset=utf-8"
def call(method, args=None):
    return bus.call_sync(NAME, path, S, method, args, None, 0, 5000, None)
def fd_call(method, args):
    res, fds = bus.call_with_unix_fd_list_sync(NAME, path, S, method, args, None, 0, 5000, None, None)
    fd = fds.get(res.unpack()[0])
    os.set_blocking(fd, True)
    return fd
call("Start")
if what == "paste":                      # paste TIMES
    call("EnableClipboard", GLib.Variant("(a{sv})", ({},)))
    for _ in range(int(sys.argv[4])):
        try:
            fd, got = fd_call("SelectionRead", GLib.Variant("(s)", (TEXT,))), b""
            while True:
                piece = os.read(fd, 65536)
                if not piece:
                    break
                got += piece
            os.close(fd)
        except GLib.Error:
            got = b""
        print("original" if got == want else "nothing" if not got else "mask" if got.startswith(b"ctag_") else "other", flush=True)
elif what == "copy":                     # copy SECONDS: offer the value, as a program that copied it
    def transfer(conn, sender, obj, iface, signal, params):
        mime, serial = params.unpack()
        fd = fd_call("SelectionWrite", GLib.Variant("(u)", (serial,)))
        os.write(fd, want)
        os.close(fd)
        call("SelectionWriteDone", GLib.Variant("(ub)", (serial, True)))
    bus.signal_subscribe(NAME, S, "SelectionTransfer", path, None, 0, transfer)
    call("EnableClipboard", GLib.Variant("(a{sv})", ({"mime-types": GLib.Variant("as", [TEXT])},)))
    loop = GLib.MainLoop()
    GLib.timeout_add(int(float(sys.argv[4]) * 1000), loop.quit)
    loop.run()
call("Stop")
EOF

# A message bus that stands where the system's would: empty, so that the test
# shell tells the login manager, the network service and the like nothing.
dbus-daemon --session --nofork --address="unix:path=$T/sysbus" >"$T/sysbus.log" 2>&1 &
echo $! > "$T/sysbus.pid"

env -i HOME="$T/home" XDG_RUNTIME_DIR="$T/run" PATH=/usr/bin:/bin LANG=C.UTF-8 XDG_SESSION_TYPE=wayland \
    DBUS_SYSTEM_BUS_ADDRESS="unix:path=$T/sysbus" T="$T" \
    dbus-run-session -- sh -c 'python3 "$T/systemd-standin.py" & echo "$DBUS_SESSION_BUS_ADDRESS" > "$T/bus"; sleep 0.7
        echo $$ > "$T/shell.pid"; exec gnome-shell --headless --wayland --virtual-monitor 1024x768 --wayland-display claimtag-test' \
    >"$T/shell.log" 2>&1 &

i=0
until grep -q "Using public X11 display" "$T/shell.log" 2>/dev/null; do
    i=$((i+1)); [ $i -gt 150 ] && { echo "GNOME Shell did not start:"; tail -15 "$T/shell.log"; exit 1; }
    sleep 0.2
done
export DISPLAY="$(sed -n 's/.*Using public X11 display \(:[0-9]*\).*/\1/p' "$T/shell.log" | head -1)"
export HOME="$T/home" XDG_RUNTIME_DIR="$T/run" CLAIMTAG_HOME="$T/vault" PATH="$BIN:$PATH"
unset WAYLAND_DISPLAY DBUS_SESSION_BUS_ADDRESS || true
i=0
until XAUTHORITY=$(ls "$T"/run/.mutter-Xwaylandauth.* 2>/dev/null | head -1) && [ -n "$XAUTHORITY" ]; do
    i=$((i+1)); [ $i -gt 100 ] && { echo "the test shell wrote no X authority file"; exit 1; }
    sleep 0.1
done
export XAUTHORITY
# The first X11 program makes the shell start its X server. Wait for it.
i=0
until timeout 3 xclip -o -selection clipboard -t TARGETS >/dev/null 2>"$T/x.err" || grep -q "not available\|target" "$T/x.err"; do
    i=$((i+1)); [ $i -gt 20 ] && { echo "X11 programs cannot reach the test shell:"; tail -5 "$T/shell.log"; exit 1; }
    sleep 0.5
done
ADDR=$(cat "$T/bus")
version=$(gnome-shell --version)

# A throwaway vault with one made-up secret.
printf 'FAKE-EXAMPLE-clipboard-secret-%s-%s' "$$" "$(date +%s)" > "$T/value"
printf 'FAKE test passphrase, not a real one\n' > "$T/pass"
# --agent-callers allow: this script may be started by an AI tool, and the
# vault would then refuse to hand out an original. The passphrase is asked
# for either way.
claimtagd --agent-callers allow --broker off --pg-broker off >"$T/service.log" 2>&1 &
echo $! > "$T/service.pid"
i=0; while [ ! -S "$CLAIMTAG_HOME/claimtagd.sock" ] && [ $i -lt 100 ]; do sleep 0.05; i=$((i+1)); done
claimtag init --passphrase-fd 3 3<"$T/pass" >/dev/null
claimtag add CLIP_TEST < "$T/value" >/dev/null
claimtag filter < "$T/value" > "$T/mask"

kind() {  # what a paste gave: original, mask, nothing or other
    python3 -c '
import sys
got, want, mask = sys.stdin.buffer.read(), open(sys.argv[1], "rb").read(), open(sys.argv[2], "rb").read()
print("original" if got == want else "mask" if got == mask else "nothing" if not got else "other")' "$T/value" "$T/mask"
}
xpaste()  { timeout 5 xclip -o -selection clipboard 2>/dev/null | kind; }
wmpaste() { timeout 20 python3 "$T/wm.py" "$ADDR" paste "$T/value" "${1:-1}" | tr '\n' ' ' | sed 's/ $//'; }
copycmd() { claimtag clipboard copy CLIP_TEST --seconds "$1" --passphrase-fd 3 3<"$T/pass" 2>"$T/copy.err"; }
is()      { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1: got '$2', want '$3'"; fi; }
said()    { if grep -q "$2" "$T/copy.err"; then ok "$1"; else bad "$1: the command said: $(tr '\n' '|' < "$T/copy.err")"; fi; }
refused() { grep -c "Failed to store clipboard" "$T/shell.log" || true; }

echo "$version, as a second shell without a screen, X11 programs on $DISPLAY"

# Is the keeper there at all? An ordinary copy has to outlive its program.
printf 'FAKE-EXAMPLE-ordinary-text' | xclip -i -selection clipboard -loops 0
sleep 0.5
pkill -n -x xclip -u "$(id -u)" || true
sleep 0.7
if [ "$(timeout 5 xclip -o -selection clipboard 2>/dev/null)" = "FAKE-EXAMPLE-ordinary-text" ]; then
    ok "this shell keeps an ordinary copy alive after its program has gone: the checks below mean something"
else
    echo "note  this shell did not keep an ordinary copy alive. The checks below then prove less."
fi
: | xclip -i -selection clipboard -loops 1; sleep 0.3; timeout 3 xclip -o -selection clipboard >/dev/null 2>&1 || true

echo "--- clipboard copy: nobody pastes"
before=$(refused)
copycmd 2
said "the keeper's question is not taken for the paste" "Not pasted"
sleep 0.6
is "nothing is left afterwards" "$(xpaste)" nothing
is "the keeper asked for the text and was refused" "$(( $(refused) - before ))" 1

echo "--- clipboard copy: an X11 program pastes"
copycmd 8 & P=$!
sleep 1.5
is "the paste gives the original" "$(xpaste)" original
wait $P || true
said "the command saw one paste" "Pasted once"
sleep 0.6
is "nothing is left afterwards" "$(xpaste)" nothing

echo "--- clipboard copy: a paste that the window manager fetches, as for a Wayland program"
copycmd 8 & P=$!
sleep 1.5
is "the paste gives the original, and so does a second question right after it" "$(wmpaste 2)" "original original"
wait $P || true
said "the command saw one paste" "Pasted once"
sleep 0.6
is "nothing is left afterwards, for a Wayland program" "$(wmpaste 1)" nothing
is "nothing is left afterwards, for an X11 program" "$(xpaste)" nothing

echo "--- clipboard copy: killed while it offers the original"
copycmd 20 & P=$!
sleep 1.5
pkill -KILL -x claimtag -P $P 2>/dev/null || kill -KILL $P 2>/dev/null || true
wait $P 2>/dev/null || true
sleep 0.8
is "nothing is left afterwards, for an X11 program" "$(xpaste)" nothing
is "nothing is left afterwards, for a Wayland program" "$(wmpaste 1)" nothing

echo "--- clipboard copy: stopped with Ctrl-C"
( exec claimtag clipboard copy CLIP_TEST --seconds 20 --passphrase-fd 3 3<"$T/pass" 2>"$T/copy.err" ) & P=$!
sleep 1.5
kill -INT $P 2>/dev/null || true
code=0; wait $P || code=$?
is "the exit status is that of an interrupted program" "$code" 130
said "the command says that the clipboard is clear" "Stopped. The clipboard no longer holds it."
sleep 0.6
is "nothing is left afterwards" "$(xpaste)" nothing

echo "--- clipboard watch: a copy made by an X11 program"
claimtag clipboard watch >"$T/guard.log" 2>&1 &
echo $! > "$T/guard.pid"
i=0; until grep -q "watching the clipboard" "$T/guard.log" || [ $i -gt 100 ]; do sleep 0.05; i=$((i+1)); done
xclip -i -selection clipboard -loops 0 < "$T/value"
sleep 1
is "an X11 program then pastes the mask" "$(xpaste)" mask
is "and so does a Wayland program" "$(wmpaste 1)" mask

echo "--- clipboard watch: a copy made on the Wayland side"
: | xclip -i -selection clipboard -loops 1; sleep 0.3
python3 "$T/wm.py" "$ADDR" copy "$T/value" 3 &
W=$!
sleep 1.5
is "an X11 program then pastes the mask" "$(xpaste)" mask
is "and so does a Wayland program" "$(wmpaste 1)" mask
wait $W || true

echo "--- clipboard watch: the guard goes away"
kill "$(cat "$T/guard.pid")"; : > "$T/guard.pid"
sleep 1
got=$(xpaste)
case "$got" in
    mask|nothing) ok "what the keeper offers after the guard has gone is not the original (it is: $got)" ;;
    *) bad "after the guard has gone a paste gives: $got" ;;
esac

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]

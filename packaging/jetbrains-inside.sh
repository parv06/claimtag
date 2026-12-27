# The part of test-jetbrains.sh that runs in the container.
set -eu
export HOME=/tmp/home PROJECT=/tmp/project REPORT=/tmp/report.txt CLAIMTAG_HOME=/tmp/vault XDG_RUNTIME_DIR=/tmp/run
# Fake values. None of them opens anything.
FIRST=sk_test
FIRST=${FIRST}_FAKEinsideTheIDE4f8Kq2ZxW7pLm9Tn3
SECOND=FAKE-database-Pw-81kfZq0Lx
mkdir -p "$HOME/.local/bin" "$PROJECT" "$CLAIMTAG_HOME" "$XDG_RUNTIME_DIR" /tmp/ide/config /tmp/ide/plugins
chmod 700 "$CLAIMTAG_HOME" "$XDG_RUNTIME_DIR"
cp /ctbin/claimtag /ctbin/claimtagd "$HOME/.local/bin/" # where the install script puts them; not on the PATH here
export CLAIMTAG=$HOME/.local/bin/claimtag

"$HOME/.local/bin/claimtagd" --broker off >/tmp/claimtagd.log 2>&1 &
i=0
while [ ! -S "$CLAIMTAG_HOME/claimtagd.sock" ]; do
    i=$((i + 1))
    [ $i -lt 100 ] || { cat /tmp/claimtagd.log; exit 1; }
    sleep 0.1
done
echo FAKE-test-passphrase-not-real >/tmp/pass
"$CLAIMTAG" init --passphrase-fd 3 3</tmp/pass >/dev/null
echo "$FIRST" | "$CLAIMTAG" add STRIPE_KEY >/dev/null
echo "$SECOND" | "$CLAIMTAG" add DB_PASSWORD >/dev/null
export FIRST SECOND # for the test in the IDE, which types them

log=/tmp/ide/log
[ ! -d /log ] || log=/log
cat >/tmp/idea.properties <<PROPERTIES
idea.config.path=/tmp/ide/config
idea.system.path=/tmp/ide/system
idea.plugins.path=/plugins
idea.log.path=$log
PROPERTIES
cp /ide/bin/idea64.vmoptions /tmp/idea.vmoptions
cat >>/tmp/idea.vmoptions <<'OPTIONS'
-Djava.awt.headless=true
-Dsplash=false
OPTIONS
# Only these plugins of the IDE's, when they are named.
[ -z "${PLUGINS:-}" ] || echo "-Didea.load.plugins.id=io.claimtag.jetbrains,io.claimtag.inside,$PLUGINS" >>/tmp/idea.vmoptions
export IDEA_PROPERTIES=/tmp/idea.properties IDEA_VM_OPTIONS=/tmp/idea.vmoptions LD_LIBRARY_PATH=/hostlibs
status=0
timeout 420 /ide/bin/idea claimtag-inside >/tmp/idea.out 2>&1 || status=$?
[ -s "$REPORT" ] || {
    echo "the IDE ended with $status and wrote no report:"
    tail -40 /tmp/idea.out
    tail -60 "$log/idea.log" 2>/dev/null
    exit 1
}
cat "$REPORT"
# What the IDE has to say about the plugin.
grep -n "io.claimtag\|claimtag" "$log/idea.log" | grep "WARN\|ERROR\|SEVERE" | grep -v "claimtag-inside" | head -20 || true
exit $status

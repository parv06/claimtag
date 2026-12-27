# The part of test-vscode.sh that runs in the container.
set -eu
export HOME=/tmp/home PROJECT=/tmp/project REPORT=/tmp/report.txt FIXTURES=/fixtures/secrets.json CLAIMTAG_HOME=/tmp/vault
export XDG_RUNTIME_DIR=/tmp/run
mkdir -p "$HOME/.local/bin" "$PROJECT" "$CLAIMTAG_HOME" "$XDG_RUNTIME_DIR" /tmp/profile/User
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
# VS Code brings a Node along. It puts the fake secrets into the vault.
cat >/tmp/fill.js <<'FILL'
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const f = JSON.parse(fs.readFileSync(process.env.FIXTURES, 'utf8'));
const run = (args, input, pass) => {
  if (pass) fs.writeFileSync('/tmp/pass', pass + '\n', { mode: 0o600 });
  const fd = pass ? fs.openSync('/tmp/pass', 'r') : 'ignore';
  const r = spawnSync(process.env.CLAIMTAG, args, { input, stdio: ['pipe', 'ignore', 'inherit', fd] });
  if (pass) fs.rmSync('/tmp/pass');
  if (r.status !== 0) process.exit(1);
};
run(['init', '--passphrase-fd', '3'], '', f.passphrase);
for (const s of f.secrets) run(['add', s.name], s.value + '\n');
FILL
export LD_LIBRARY_PATH="$LIBS"
ELECTRON_RUN_AS_NODE=1 "$VSCODE/code" /tmp/fill.js

cat >/tmp/profile/User/settings.json <<'SETTINGS'
{
  "telemetry.telemetryLevel": "off",
  "update.mode": "none",
  "extensions.autoUpdate": false,
  "workbench.startupEditor": "none",
  "claimtag.maskOnSave": true
}
SETTINGS

LD_LIBRARY_PATH= Xvfb :99 -screen 0 1280x800x24 >/dev/null 2>&1 &
export DISPLAY=:99
sleep 1
status=0
timeout 180 "$VSCODE/code" --no-sandbox --disable-gpu --user-data-dir /tmp/profile \
    --extensions-dir /tmp/extensions --disable-workspace-trust --skip-welcome --skip-release-notes --disable-telemetry --disable-updates \
    --extensionDevelopmentPath=/ext --extensionTestsPath=/ext/tests/inside.js "$PROJECT" >/tmp/code.log 2>&1 || status=$?
cat "$REPORT" 2>/dev/null || { echo "VS Code ended with $status and wrote no report:"; tail -30 /tmp/code.log; exit 1; }
exit $status

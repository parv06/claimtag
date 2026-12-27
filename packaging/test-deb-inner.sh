#!/bin/sh
# Runs as root INSIDE a throwaway container. Installs the package, uses the
# vault as its owner, checks that everyone else is refused, then removes and
# purges it. Every value here is fake. Started by packaging/test-deb.sh.
fails=0
ok()   { echo "ok    $1"; }
bad()  { echo "FAIL  $1"; fails=$((fails+1)); }
check(){ desc=$1; shift; if "$@" >/dev/null 2>&1; then ok "$desc"; else bad "$desc"; fi; }
deny() { desc=$1; shift; if "$@" >/dev/null 2>&1; then bad "$desc"; else ok "$desc"; fi; }
as()   { u=$1; shift; runuser -u "$u" -- sh -c "$*"; }

FAKE='sk_''test_FAKEdebpackagetest0000000000000000'
umask 077
mkdir -p /t && chmod 755 /t
printf '%s\n' 'FAKE-deb-test-passphrase-not-real' > /t/pass
printf '%s' "$FAKE" > /t/value
useradd -m dev; useradd -m other
chown dev /t/pass /t/value

start_service() {
    # What the unit's RuntimeDirectory= and StateDirectory= lines do.
    install -d -o claimtag -g claimtag -m 0755 /run/claimtag
    install -d -o claimtag -g claimtag -m 0700 /var/lib/claimtag
    runuser -u claimtag -- sh -c 'umask 077; exec /usr/bin/claimtagd --socket /run/claimtag/claimtagd.sock --vault /var/lib/claimtag/vault.json --audit /var/lib/claimtag/audit.jsonl --owner-file /etc/claimtag/owner' >/t/daemon.log 2>&1 &
    i=0; while [ ! -S /run/claimtag/claimtagd.sock ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i+1)); done
}
stop_service() { pkill -u claimtag claimtagd; sleep 0.5; rm -f /run/claimtag/claimtagd.sock; }

echo "== install"
SUDO_USER=dev dpkg -i /pkg/claimtag.deb > /t/install.log 2>&1 && ok "dpkg -i" || { bad "dpkg -i"; cat /t/install.log; }
grep claimtag: /t/install.log
check "system user claimtag exists" getent passwd claimtag
check "its shell is nologin" sh -c 'getent passwd claimtag | grep -q nologin'
check "owner file names dev" grep -qx dev /etc/claimtag/owner
check "owner file is root 0644" sh -c '[ "$(stat -c "%U %a" /etc/claimtag/owner)" = "root 644" ]'
check "three programs installed" sh -c 'command -v claimtag && command -v claimtagd && command -v claimtag-host'
check "unit file installed" test -f /usr/lib/systemd/system/claimtagd.service
check "the drop-in for the security chip is there, and not in force" sh -c 'test -r /usr/share/claimtag/systemd/claimtagd-tpm.conf && ! test -e /etc/systemd/system/claimtagd.service.d'
check "the completion scripts are installed, and are what the program prints" sh -c 'claimtag completion bash | cmp -s - /usr/share/bash-completion/completions/claimtag && claimtag completion zsh | cmp -s - /usr/share/zsh/vendor-completions/_claimtag'
check "the guard is installed" sh -c 'command -v claimtag-guard && test -f /usr/lib/systemd/system/claimtag-guard.service'
check "the guard's settings are root 0644" sh -c '[ "$(stat -c "%U %a" /etc/claimtag/guard.conf)" = "root 644" ]'
check "the service's options are root 0644" sh -c '[ "$(stat -c "%U %a" /etc/claimtag/service.conf)" = "root 644" ]'
check "and none is set" grep -qx 'OPTIONS=""' /etc/claimtag/service.conf
deny  "the guard is not turned on by the install" sh -c 'ls /etc/systemd/system/*.wants/claimtag-guard.service'
check "the install says how to turn the guard on" grep -q "systemctl enable --now claimtag-guard" /t/install.log
check "the guard's settings are valid, with ~ as the owner's home" sh -c 'claimtag-guard check | grep -q "/home/dev/.ssh/id_\*"'
deny  "the guard refuses to run without root" runuser -u dev -- claimtag-guard run
check "the guard says it is not running" sh -c 'claimtag-guard status | grep -q "not running"'

deny  "claimtagd refuses to run as root" /usr/bin/claimtagd --socket /t/root.sock --vault /t/v.json --audit /t/a.jsonl --owner-file /etc/claimtag/owner
# A second name in the owner file is refused, not passed over.
cp /etc/claimtag/owner /t/owner.keep && printf 'other\n' >> /etc/claimtag/owner
runuser -u claimtag -- /usr/bin/claimtagd --socket /t/two.sock --vault /t/two.json --audit /t/two.jsonl --owner-file /etc/claimtag/owner >/t/two.log 2>&1 &
two=$!; sleep 1
if kill -0 $two 2>/dev/null; then bad "claimtagd refuses an owner file with two names"; kill $two; else ok "claimtagd refuses an owner file with two names"; fi
check "and says what to do" grep -q "names 2 owners" /t/two.log
deny  "the guard's settings are refused with it too" claimtag-guard check
cp /t/owner.keep /etc/claimtag/owner

echo "== service, used by the owner"
start_service
check "socket appears" test -S /run/claimtag/claimtagd.sock
check "daemon runs as claimtag" pgrep -u claimtag claimtagd
check "owner: status" as dev claimtag status
check "owner: init" as dev 'claimtag init --passphrase-fd 3 3</t/pass'
check "owner: add a secret from standard input" as dev 'claimtag add DEB_TEST_KEY </t/value'
out=$(as dev 'claimtag filter </t/value')
case "$out" in *ctag_*) ok "owner: filter returns a mask";; *) bad "owner: filter returns a mask";; esac
case "$out" in *"$FAKE"*) bad "filter output is free of the original";; *) ok "filter output is free of the original";; esac
check "owner: list shows the name" sh -c "runuser -u dev -- claimtag list | grep -q DEB_TEST_KEY"
deny  "list never shows the value" sh -c "runuser -u dev -- claimtag list | grep -qF '$FAKE'"

echo "== everyone else"
deny  "other user: list refused" as other claimtag list
deny  "other user: filter refused" as other 'claimtag filter </t/value 2>/dev/null | grep -q ctag_'
deny  "root: list refused" claimtag list
deny  "owner cannot read the vault folder" as dev 'ls /var/lib/claimtag'
check "vault file is claimtag 0600" sh -c '[ "$(stat -c "%U %a" /var/lib/claimtag/vault.json)" = "claimtag 600" ]'
check "refusals are in the log" sh -c "runuser -u dev -- claimtag log -n 50 | grep -qi 'refus\|denied\|not the owner'"
deny  "the original is nowhere in the vault folder" grep -rqF "$FAKE" /var/lib/claimtag
deny  "the original is not in the daemon's output" grep -qF "$FAKE" /t/daemon.log

echo "== hooks for every user"
# An administrator has fixed something for Codex before.
install -d -m 755 /etc/codex
echo 'allowed_approval_policies = ["on-request"]' > /etc/codex/requirements.toml
chmod 644 /etc/codex/requirements.toml # claimtag leaves the rights of a file that is there as they are
as dev 'claimtag agents install claude-code --system --yes' >/t/hooks.log 2>&1 || true
check "a user without root's rights is told what to run" grep -q "^ *sudo .*/usr/bin/claimtag agents install claude-code --system" /t/hooks.log
deny  "and nothing is written" test -e /etc/claude-code
check "root: the hooks of Claude Code" claimtag agents install claude-code --system --yes
check "root: the hooks of Codex" claimtag agents install codex --system --yes
hooks=/etc/claude-code/managed-settings.d/50-claimtag.json
check "every user can read them, and root alone can change them" sh -c "[ \"\$(stat -c '%U %a' $hooks /etc/codex/hooks.json /etc/codex/requirements.toml | sort -u)\" = 'root 644' ]"
check "the switches of Codex that the hooks need are fixed" sh -c 'grep -q "^hooks = true" /etc/codex/requirements.toml && grep -q "^unified_exec = false" /etc/codex/requirements.toml && grep -q "^memories = false" /etc/codex/requirements.toml'
check "they name the program with its full path" grep -q '"/usr/bin/claimtag"' $hooks
module=/etc/claude-code/claimtag
check "the module for every user is where the settings say" sh -c "grep -qF '\"path\": \"$module\"' $hooks && grep -q '^const PROGRAM = \"/usr/bin/claimtag\"' $module/requests/hooks/register.js"
check "every user can read the module, and root alone can change it" sh -c "[ \"\$(find $module -type d -exec stat -c '%F %U %a' {} + | sort -u)\" = 'directory root 755' ] && [ \"\$(find $module ! -type d -exec stat -c '%F %U %a' {} + | sort -u)\" = 'regular file root 644' ]"
echo '{}' > /etc/claude-code/managed-settings.d/60-other.json
# Somebody else's hook stands in the file that Codex has for everybody.
sed -i '0,/"PreToolUse": \[/s||"PreToolUse": [ { "matcher": "^Bash$", "hooks": [ { "type": "command", "command": "/opt/audit" } ] },|' /etc/codex/hooks.json
check "the hook of somebody else is in the file" sh -c 'grep -q /opt/audit /etc/codex/hooks.json && grep -q "/usr/bin/claimtag hook" /etc/codex/hooks.json'

echo "== remove keeps the vault"
stop_service
dpkg -r claimtag >/t/remove.log 2>&1 && ok "dpkg -r" || { bad "dpkg -r"; cat /t/remove.log; }
deny  "programs are gone" sh -c 'command -v claimtag || command -v claimtagd'
check "vault is kept" test -f /var/lib/claimtag/vault.json
deny  "the hooks of Claude Code are gone with the program they name" test -e $hooks
deny  "and so is the module" test -e $module
check "a settings file of somebody else stays" test -f /etc/claude-code/managed-settings.d/60-other.json
deny  "claimtag's hooks for Codex are gone too" grep -q claimtag /etc/codex/hooks.json
check "a hook of somebody else for Codex stays" grep -q /opt/audit /etc/codex/hooks.json
check "and what an administrator has fixed for Codex, alone" sh -c '[ "$(cat /etc/codex/requirements.toml)" = "allowed_approval_policies = [\"on-request\"]" ]'
check "hooks in the users' own settings are named" grep -q "claimtag agents remove all --user" /t/remove.log
check "owner setting is kept" grep -qx dev /etc/claimtag/owner

echo "== install again finds the secret"
dpkg -i /pkg/claimtag.deb >/t/install2.log 2>&1 && ok "dpkg -i (second time)" || { bad "dpkg -i (second time)"; cat /t/install2.log; }
check "owner file still names dev, once" sh -c '[ "$(grep -cx dev /etc/claimtag/owner)" = 1 ]'
start_service
check "owner: unlock" as dev 'claimtag unlock --passphrase-fd 3 3</t/pass'
check "the secret is still there" sh -c "runuser -u dev -- claimtag list | grep -q DEB_TEST_KEY"
out=$(as dev 'claimtag filter </t/value')
case "$out" in *ctag_*) ok "and still masks";; *) bad "and still masks";; esac

echo "== purge removes everything"
stop_service
dpkg -P claimtag >/t/purge.log 2>&1 && ok "dpkg -P" || { bad "dpkg -P"; cat /t/purge.log; }
deny  "vault folder is gone" test -e /var/lib/claimtag
deny  "settings folder is gone" test -e /etc/claimtag
deny  "the guard's log folder is gone" test -e /var/log/claimtag
deny  "system user is gone" getent passwd claimtag
deny  "system group is gone" getent group claimtag
deny  "no file of the package is left" sh -c 'ls /usr/bin/claimtag* /usr/share/claimtag /usr/share/doc/claimtag /usr/lib/systemd/system/claimtagd.service /usr/lib/systemd/system/claimtag-guard.service /usr/share/bash-completion/completions/claimtag /usr/share/zsh/vendor-completions/_claimtag'

echo "== $fails failed"
[ "$fails" = 0 ] || { echo "--- daemon output"; cat /t/daemon.log; }
exit $fails

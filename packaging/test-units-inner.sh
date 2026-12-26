#!/bin/sh
# Runs as root INSIDE a throwaway container that has a real systemd as its
# first process. Installs the package and uses both services the way systemd
# starts them. Every value here is fake. Started by packaging/test-units.sh.
fails=0
ok()   { echo "ok    $1"; }
bad()  { echo "FAIL  $1"; fails=$((fails+1)); }
check(){ desc=$1; shift; if "$@" >/dev/null 2>&1; then ok "$desc"; else bad "$desc"; fi; }
deny() { desc=$1; shift; if "$@" >/dev/null 2>&1; then bad "$desc"; else ok "$desc"; fi; }
as()   { u=$1; shift; runuser -u "$u" -- sh -c "$*"; }
mainpid() { systemctl show -p MainPID --value "$1"; }

FAKE='sk_''test_FAKEunittest000000000000000000000000'
umask 077
mkdir -p /t && chmod 755 /t
printf '%s\n' 'FAKE-unit-test-passphrase-not-real' > /t/pass
printf '%s' "$FAKE" > /t/value
useradd -m dev
chown dev /t/pass /t/value

echo "== install under systemd"
SUDO_USER=dev dpkg -i /pkg/claimtag.deb > /t/install.log 2>&1 && ok "dpkg -i" || { bad "dpkg -i"; cat /t/install.log; }

echo "== the vault, as systemd starts it"
# The package's script has started the service and waited for it. The vault
# tells systemd when its socket is there, so from here on it answers: no
# waiting, and nothing below is asked of a service that is half started.
check "it answers as soon as the installation returns" as dev claimtag status
check "claimtagd.service is active" systemctl is-active --quiet claimtagd
check "systemd waits for the vault to say that it is ready" sh -c '[ "$(systemctl show -p Type --value claimtagd)" = notify ]'
check "it is enabled for the next start" systemctl is-enabled --quiet claimtagd
vp=$(mainpid claimtagd)
check "it runs as the user claimtag" sh -c "[ \"\$(stat -c %U /proc/$vp)\" = claimtag ]"
check "it has no capabilities" grep -q '^CapBnd:[[:space:]]*0000000000000000$' /proc/$vp/status
check "its system calls are filtered" grep -q '^Seccomp:[[:space:]]*2$' /proc/$vp/status
check "it cannot gain new rights" grep -q '^NoNewPrivs:[[:space:]]*1$' /proc/$vp/status
check "owner: status" as dev claimtag status
# A stand-in for an AI tool: the shell under a name that is on the list. The
# vault runs as a user of its own here, so every caller belongs to somebody
# else, and it has to tell what started a caller without any right over it.
# ("; exit" keeps the shell from turning into the command it runs.)
cp "$(readlink -f /bin/sh)" /usr/local/bin/claude && chmod 755 /usr/local/bin/claude
deny  "a program that the stand-in tool started may not create the vault" as dev "claude -c 'claimtag init --passphrase-fd 3 3</t/pass; exit \$?'"
check "owner: init" as dev 'claimtag init --passphrase-fd 3 3</t/pass'
check "owner: add a secret from standard input" as dev 'claimtag add UNIT_TEST_KEY </t/value'
deny  "nor may it delete a secret" as dev "claude -c 'claimtag remove UNIT_TEST_KEY; exit \$?'"
check "the secret is still there" as dev 'claimtag list | grep -q UNIT_TEST_KEY'
check "the log names the tool behind both requests" sh -c "[ \"\$(grep -c 'a program that Claude Code started' /var/lib/claimtag/audit.jsonl)\" = 2 ]"
check "the stand-in tool may still ask for a mask" sh -c "runuser -u dev -- claude -c 'claimtag filter </t/value; exit \$?' | grep -q ctag_"
out=$(as dev 'claimtag filter </t/value')
case "$out" in *ctag_*) ok "owner: filter returns a mask";; *) bad "owner: filter returns a mask";; esac
case "$out" in *"$FAKE"*) bad "filter output is free of the original";; *) ok "filter output is free of the original";; esac
# The service may not read the program file of the owner's processes. The
# log names the caller all the same: by the short name the kernel shows.
as dev 'claimtag log' > /t/log.txt 2>&1
as dev 'claimtag log --json' > /t/log.json 2>&1
check "the log names the program behind a request" grep -q '\[claimtag\] ([0-9]*)' /t/log.txt
deny  "no entry shows a dot where a program belongs" grep -q ' \. ([0-9]*)' /t/log.txt
check "the log's entries carry the short name" grep -q '"caller":{[^}]*"name":"claimtag"' /t/log.json
check "and the short names of what started the caller" grep -q '"parents":\[{"pid":[0-9]*,"name":"' /t/log.json
check "the vault keeps its memory locked" sh -c "awk '/^VmLck:/ {exit !(\$2 > 0)}' /proc/$vp/status"
deny  "the original is not in the journal" sh -c "journalctl -u claimtagd --no-pager | grep -qF '$FAKE'"
systemctl restart claimtagd
check "after a restart it answers as soon as systemctl returns" as dev claimtag status
check "after a restart the owner unlocks and finds the secret" as dev 'claimtag unlock --passphrase-fd 3 3</t/pass && claimtag list | grep -q UNIT_TEST_KEY'

echo "== the broker, through the packaged service"
# The app sends the mask to the broker, and the vault sends the original to
# the bound API. The vault runs as another user than both of them, and a
# stand-in API on this machine takes the place of a real one.
if [ -x /probe/brokerprobe ]; then
  install -d -o dev -m 700 /t/dev
  as dev '/probe/brokerprobe serve 127.0.0.1:18080 /t/dev/api.got >/dev/null 2>&1 &'
  check "owner: bind the secret to a stand-in API on this machine" as dev 'claimtag bind UNIT_TEST_KEY --alias unit --host 127.0.0.1:18080 --scheme http --path /v1 --header Authorization --header-scheme Bearer --methods GET --passphrase-fd 3 3</t/pass'
  url=$(as dev 'claimtag run -- env' | sed -n 's/^CLAIMTAG_URL_UNIT=//p')
  case "$url" in http://127.0.0.1:*/unit) ok "'claimtag run' gives the app the broker's address";; *) bad "'claimtag run' gives the app the broker's address";; esac
  as dev 'claimtag filter </t/value' > /t/mask; chmod 644 /t/mask   # a mask opens nothing
  code=$(as dev "/probe/brokerprobe get '$url/v1/charges' /t/mask" 2>/t/get.err)
  if [ "$code" = 200 ]; then ok "a request that carries the mask goes through the broker"; else bad "a request that carries the mask goes through the broker (answer: ${code:-none})"; cat /t/get.err; fi
  check "the stand-in API was sent the original" as dev "grep -qF '$FAKE' /t/dev/api.got"
  deny  "and no mask" as dev 'grep -q ctag_ /t/dev/api.got'
  code=$(as dev "/probe/brokerprobe get '$url/other/path' /t/mask" 2>/dev/null)
  [ "$code" = 403 ] && ok "a path outside the binding is refused" || bad "a path outside the binding is refused (answer: ${code:-none})"
  deny  "another user's request is refused" sh -c "[ \"\$(runuser -u claimtag -- /probe/brokerprobe get '$url/v1/charges' /t/mask 2>/dev/null)\" = 200 ]"
  as dev 'claimtag log -n 50' > /t/log2.txt 2>&1
  check "the log has the request, with where the original went" grep -q 'upstream-response' /t/log2.txt
  check "and knows the broker's caller by its user" grep -q "? (user $(id -u dev))" /t/log2.txt
  # A known limit of this install (BROKER.md, "Destinations on this machine"):
  # the vault cannot see which program of the owner holds a port, so it does
  # not notice that the stand-in tool started the API. The development
  # setup refuses this request. If the next line fails, the limit is gone:
  # then say so in BROKER.md and INSTALL.md.
  # ("& wait": the stand-in tool stays, as the parent of what it started.)
  as dev "claude -c '/probe/brokerprobe serve 127.0.0.1:18081 /t/dev/api2.got & wait' >/dev/null 2>&1 &"
  as dev 'claimtag bind UNIT_TEST_KEY --alias unit --host 127.0.0.1:18081 --scheme http --path /v1 --header Authorization --header-scheme Bearer --methods GET --passphrase-fd 3 3</t/pass' >/dev/null 2>&1
  sleep 0.3
  code=$(as dev "/probe/brokerprobe get '$url/v1/charges' /t/mask" 2>/dev/null)
  [ "$code" = 200 ] && ok "known limit: an API that the stand-in tool started is not told apart here" || bad "the documented limit no longer holds: an API that the stand-in tool started got the answer ${code:-none}"
  pkill -u dev brokerprobe 2>/dev/null
else
  echo "skip  the helper /probe/brokerprobe is not there"
fi

echo "== the gates, through the packaged service"
# What an AI tool sends goes through claimtag. The options stand in a file of
# root's; the stand-in API takes the place of the AI service.
if [ -x /probe/brokerprobe ]; then
  deny  "the owner cannot change the service's options" as dev 'echo x >> /etc/claimtag/service.conf'
  as dev '/probe/brokerprobe serve 127.0.0.1:18082 /t/dev/ai.got >/dev/null 2>&1 &'
  share=/run/claimtag/share
  check "the folder for containers is there, and others may enter it" sh -c "[ \"\$(stat -c '%U %a' $share)\" = 'claimtag 755' ]"
  check "it holds the broker's socket and nothing else" sh -c "[ \"\$(ls -A $share)\" = broker.sock ]"
  before=$(stat -c %i $share)
  printf 'OPTIONS="--broker 127.0.0.1:17777 --gate standin=http://127.0.0.1:18082"\nCLAIMTAG_PERSONAL=on\n' > /etc/claimtag/service.conf
  systemctl restart claimtagd
  check "the service starts with options from the file" systemctl is-active --quiet claimtagd
  [ "$(stat -c %i $share)" = "$before" ] && ok "the folder for containers is the same after a restart" || bad "the folder for containers is the same after a restart"
  gate=http://127.0.0.1:17777/gate/standin/v1/messages
  printf 'the key %s is refused, the other one is %s, the card 4000 1234 5678 9017\n' "$FAKE" "ghp_""FAKEunitTEST7xKq2ZmW4pLr9QsT3uVyB1nC" > /t/typed; chown dev /t/typed
  code=$(as dev "/probe/brokerprobe post $gate /t/typed" 2>/dev/null)
  [ "$code" = 423 ] && ok "with a locked vault nothing is sent" || bad "with a locked vault nothing is sent (answer: ${code:-none})"
  as dev 'claimtag unlock --passphrase-fd 3 3</t/pass' >/dev/null
  code=$(as dev "/probe/brokerprobe post $gate /t/typed" 2>/dev/null)
  [ "$code" = 200 ] && ok "a request goes through the gate" || bad "a request goes through the gate (answer: ${code:-none})"
  check "what arrived has the mask" as dev "grep -qF \"\$(cat /t/mask)\" /t/dev/ai.got.body"
  deny  "and not the original" as dev "grep -qF '$FAKE' /t/dev/ai.got.body"
  check "the key that the vault does not know is hidden, and so is the card number" sh -c '[ "$(grep -o "hidden by claimtag" /t/dev/ai.got.body | wc -l)" = 2 ] && ! grep -q "ghp_\|9017" /t/dev/ai.got.body'
  check "the tool's own key passed" as dev "grep -qx 'Bearer FAKE-key-of-the-tool' /t/dev/ai.got"
  rm /t/dev/ai.got.body
  cp /t/typed /t/typed2; chown claimtag /t/typed2
  deny  "another user's request is refused" sh -c "[ \"\$(runuser -u claimtag -- /probe/brokerprobe post $gate /t/typed2 2>/dev/null)\" = 200 ]"
  # Through the socket, as a container has it: CLAIMTAG_HOME leads nowhere.
  inside="CLAIMTAG_HOME=/nowhere claimtag run --broker-socket $share --gate -- sh -c '/probe/brokerprobe post \$CLAIMTAG_GATE_STANDIN/v1/messages"
  code=$(as dev "$inside /t/typed'" 2>/dev/null)
  [ "$code" = 403 ] && ok "through the socket for containers, a key of the tool's own is refused" || bad "through the socket for containers, a key of the tool's own is refused (answer: ${code:-none})"
  as dev 'claimtag bind UNIT_TEST_KEY --alias unit --host 127.0.0.1:18082 --scheme http --path /v1 --header Authorization --header-scheme Bearer --methods POST --passphrase-fd 3 3</t/pass' >/dev/null
  code=$(as dev "PROBE_KEY=$(cat /t/mask) $inside /t/typed'" 2>/t/inside.err)
  if [ "$code" = 200 ]; then ok "with the mask of a key from the vault it goes through"; else bad "with the mask of a key from the vault it goes through (answer: ${code:-none})"; cat /t/inside.err; fi
  check "the service was shown the key itself" as dev "grep -qxF 'Bearer $FAKE' /t/dev/ai.got"
  check "with the mask in it" as dev "grep -qF \"\$(cat /t/mask)\" /t/dev/ai.got.body"
  deny  "and without the original" as dev "grep -qF '$FAKE' /t/dev/ai.got.body"
  rm /t/dev/ai.got.body
  runuser -u claimtag -- sh -c "$inside /t/typed2'" > /t/other.out 2>&1
  deny  "another user gets nothing through the socket" test -e /t/dev/ai.got.body
  as dev 'claimtag log -n 50' > /t/log3.txt 2>&1
  check "the log has the requests with the gate's name and their caller" sh -c "grep -q 'gate standin  *ok .*(user $(id -u dev)).*UNIT_TEST_KEY' /t/log3.txt"
  check "a request through the socket has its program in the log" grep -q 'gate standin  *ok .*\[claimtag\]' /t/log3.txt
  deny  "no original is in the log" grep -qF "$FAKE" /var/lib/claimtag/audit.jsonl
  printf 'OPTIONS="--gate standin=http://192.0.2.1"\n' > /etc/claimtag/service.conf
  systemctl restart claimtagd 2>/dev/null
  deny  "a gate in clear text to another machine: the service does not start" systemctl is-active --quiet claimtagd
  printf 'OPTIONS=""\n' > /etc/claimtag/service.conf
  systemctl reset-failed claimtagd; systemctl restart claimtagd
  check "without the options it starts again" as dev 'claimtag unlock --passphrase-fd 3 3</t/pass'
  pkill -u dev brokerprobe 2>/dev/null
else
  echo "skip  the helper /probe/brokerprobe is not there"
fi

echo "== the vault and the security chip"
# The service sees no device until the owner copies the drop-in into place.
check "without the drop-in the service sees no chip" sh -c "runuser -u dev -- claimtag tpm status | grep -q 'not usable'"
check "the drop-in is in the package" test -r /usr/share/claimtag/systemd/claimtagd-tpm.conf
groupadd -f -r tss
mkdir -p /etc/systemd/system/claimtagd.service.d
cp /usr/share/claimtag/systemd/claimtagd-tpm.conf /etc/systemd/system/claimtagd.service.d/tpm.conf
real=no
if [ -n "$CLAIMTAG_TEST_REAL_TPM" ] && [ -c /dev/tpmrm0 ]; then
  # This container's own name for the device; the machine's is not changed.
  chgrp tss /dev/tpmrm0 && chmod 660 /dev/tpmrm0 && real=yes
fi
systemctl daemon-reload
systemctl restart claimtagd
i=0; while ! as dev 'claimtag status' >/dev/null 2>&1 && [ $i -lt 50 ]; do sleep 0.2; i=$((i+1)); done
check "with the drop-in the service starts" systemctl is-active --quiet claimtagd
vp=$(mainpid claimtagd)
tss=$(getent group tss | cut -d: -f3)
check "it is in the group tss" sh -c "grep '^Groups:' /proc/$vp/status | grep -qw '$tss'"
check "it still has no capabilities" grep -q '^CapBnd:[[:space:]]*0000000000000000$' /proc/$vp/status
check "its system calls are still filtered" grep -q '^Seccomp:[[:space:]]*2$' /proc/$vp/status
check "every device but the chip's is closed to it" sh -c '[ "$(systemctl show -p DevicePolicy --value claimtagd)" = closed ] && systemctl show -p DeviceAllow --value claimtagd | grep -q "^/dev/tpmrm0 rw$"'
check "the owner unlocks as before" as dev 'claimtag unlock --passphrase-fd 3 3</t/pass'
if [ "$real" = yes ]; then
  echo "   (using this machine's own security chip)"
  check "tpm status: the chip is usable" sh -c "runuser -u dev -- claimtag tpm status | grep -q ', usable'"
  as dev 'claimtag tpm bind --allow-pipe --passphrase-fd 3 3</t/pass' > /t/bind.out 2>&1 && ok "tpm bind" || { bad "tpm bind"; grep -v '^    [0-9A-Z]' /t/bind.out; }
  check "a recovery key was shown" grep -Eq '^    ([0-9A-Z]{4}-){8}[0-9A-Z]{4}$' /t/bind.out
  check "status: bound to a security chip" sh -c "runuser -u dev -- claimtag status | grep -q 'bound to a security chip'"
  deny  "the recovery key is not in the vault file" sh -c "grep -qF \"\$(grep -Eo '([0-9A-Z]{4}-){8}[0-9A-Z]{4}' /t/bind.out)\" /var/lib/claimtag/vault.json"
  deny  "the recovery key is not in the journal" sh -c "journalctl -u claimtagd --no-pager | grep -qF \"\$(grep -Eo '([0-9A-Z]{4}-){8}[0-9A-Z]{4}' /t/bind.out)\""
  systemctl restart claimtagd
  i=0; while ! as dev 'claimtag status' >/dev/null 2>&1 && [ $i -lt 50 ]; do sleep 0.2; i=$((i+1)); done
  check "after a restart the passphrase and the chip unlock it" as dev 'claimtag unlock --passphrase-fd 3 3</t/pass'
  out=$(as dev 'claimtag filter </t/value')
  case "$out" in *ctag_*) ok "the secret is there";; *) bad "the secret is there";; esac
  check "doctor says the vault is bound" sh -c "runuser -u dev -- claimtag doctor | grep -q 'bound to this machine'"
  check "tpm unbind" as dev 'claimtag tpm unbind --passphrase-fd 3 3</t/pass'
  deny  "status no longer speaks of the chip" sh -c "runuser -u dev -- claimtag status | grep -q 'security chip'"
else
  # No chip that this service may open: said so, and nothing is changed.
  check "tpm status says why the chip is not usable" sh -c "runuser -u dev -- claimtag tpm status | grep -Eq 'not usable: .*(does not exist|may not be opened)'"
  deny  "tpm bind is refused" as dev 'claimtag tpm bind --no-recovery-key --passphrase-fd 3 3</t/pass'
  check "the vault still opens with the passphrase" as dev 'claimtag lock && claimtag unlock --passphrase-fd 3 3</t/pass && claimtag list | grep -q UNIT_TEST_KEY'
fi

echo "== the file-open guard, as systemd starts it"
install -d -o dev -g dev -m 0700 /home/dev/.aws /home/dev/.ssh
printf 'FAKE-aws-credentials-unit-test\n' > /home/dev/.aws/credentials
printf 'FAKE-private-key-unit-test\n' > /home/dev/.ssh/id_ed25519
printf 'public: not a secret\n' > /home/dev/.ssh/id_ed25519.pub
printf 'notes: not a secret\n' > /home/dev/notes.txt
chown dev:dev /home/dev/.aws/credentials /home/dev/.ssh/id_ed25519 /home/dev/.ssh/id_ed25519.pub /home/dev/notes.txt
chmod 644 /home/dev/notes.txt
# The stand-in for an AI tool from above: the shell under a name that is on the list.

deny  "the guard is off after the install" systemctl is-active --quiet claimtag-guard
check "with the guard off, the stand-in tool reads the file" as dev "claude -c 'cat /home/dev/.aws/credentials' | grep -q FAKE"
check "the packaged settings are valid" claimtag-guard check
systemctl enable --now claimtag-guard > /t/enable.log 2>&1 && ok "systemctl enable --now claimtag-guard" || { bad "systemctl enable --now claimtag-guard"; cat /t/enable.log; journalctl -u claimtag-guard --no-pager | tail -20; }
check "claimtag-guard.service is active" systemctl is-active --quiet claimtag-guard
gp=$(mainpid claimtag-guard)
check "it runs as root with five capabilities and no others" grep -q '^CapBnd:[[:space:]]*0000000000281005$' /proc/$gp/status
check "it cannot gain new rights" grep -q '^NoNewPrivs:[[:space:]]*1$' /proc/$gp/status
check "its system calls are filtered" grep -q '^Seccomp:[[:space:]]*2$' /proc/$gp/status
check "the journal says what it guards" sh -c "journalctl -u claimtag-guard --no-pager | grep -q 'guarding [0-9]* file'"
check "status: running, enforce" sh -c "claimtag-guard status | grep -q 'mode enforce'"
check "status can be read by the owner" as dev 'claimtag-guard status'
check "an ordinary program reads the file" as dev 'cat /home/dev/.aws/credentials | grep -q FAKE'
deny  "the stand-in tool is refused the credentials" as dev "claude -c 'cat /home/dev/.aws/credentials'"
deny  "the stand-in tool is refused the private key" as dev "claude -c 'cat /home/dev/.ssh/id_ed25519'"
check "the stand-in tool reads the public key" as dev "claude -c 'cat /home/dev/.ssh/id_ed25519.pub' | grep -q public"
check "the stand-in tool reads an unprotected file" as dev "claude -c 'cat /home/dev/notes.txt' | grep -q notes"
printf 'FAKE-netrc-unit-test\n' > /home/dev/.netrc; chown dev:dev /home/dev/.netrc
deny  "a file that appeared after the start is refused at once" as dev "claude -c 'cat /home/dev/.netrc'"
sleep 0.5
check "the log names the tool" sh -c "claimtag-guard log --denied | grep -q 'Claude Code'"
check "the log is root:adm 0640" sh -c '[ "$(stat -c "%U:%G %a" /var/log/claimtag/guard.log)" = "root:adm 640" ]'
deny  "the owner cannot read the log without sudo" as dev 'cat /var/log/claimtag/guard.log'
deny  "the log holds nothing from a file" grep -q FAKE /var/log/claimtag/guard.log
deny  "the journal holds nothing from a file" sh -c "journalctl -u claimtag-guard --no-pager | grep -q FAKE"

echo "== the guard is started anew when it dies or hangs"
kill -9 "$gp"
i=0; while { [ "$(mainpid claimtag-guard)" = "$gp" ] || ! systemctl is-active --quiet claimtag-guard; } && [ $i -lt 50 ]; do sleep 0.2; i=$((i+1)); done
gp2=$(mainpid claimtag-guard)
check "killed: systemd started it again" sh -c "[ '$gp2' != '$gp' ] && [ '$gp2' != 0 ] && systemctl is-active --quiet claimtag-guard"
deny  "and the stand-in tool is refused again" as dev "claude -c 'cat /home/dev/.aws/credentials'"
# Hung: the process is stopped, so it answers nobody. A program that opens
# a protected file now waits. systemd misses the guard's sign of life and
# starts it anew; the kernel lets the waiting program through.
kill -STOP "$gp2"
( as dev "claude -c 'cat /home/dev/.aws/credentials'" > /t/waited.out 2>&1; echo $? > /t/waited.code ) &
sleep 2
deny  "while the guard hangs, a program at a protected file waits" test -e /t/waited.code
i=0; while { [ "$(mainpid claimtag-guard)" = "$gp2" ] || [ "$(mainpid claimtag-guard)" = 0 ]; } && [ $i -lt 45 ]; do sleep 1; i=$((i+1)); done
gp3=$(mainpid claimtag-guard)
check "hung: systemd started it again within $i seconds" sh -c "[ '$gp3' != '$gp2' ] && [ '$gp3' != 0 ]"
i=0; while [ ! -e /t/waited.code ] && [ $i -lt 50 ]; do sleep 0.2; i=$((i+1)); done
check "the program that waited was let go" test -e /t/waited.code
i=0; while ! systemctl is-active --quiet claimtag-guard && [ $i -lt 50 ]; do sleep 0.2; i=$((i+1)); done
deny  "and afterwards the stand-in tool is refused again" as dev "claude -c 'cat /home/dev/.aws/credentials'"

echo "== a system that hides other users' processes"
# With /proc mounted hidepid a user sees no process of another user. The
# vault's user would then see nothing of the owner's programs. systemd gives
# this unit a /proc of its own (ProtectKernelTunables= and
# ProtectControlGroups= bring that with them), so the system's setting does
# not reach the vault, also not when it is started on such a system.
as dev 'sleep 300 >/dev/null 2>&1 &'
sleep 0.3; dp=$(pgrep -u dev -n sleep)
if mount -o remount,hidepid=2 /proc 2>/dev/null; then
  deny  "with hidepid the user claimtag sees no process of the owner" runuser -u claimtag -- test -e "/proc/$dp"
  check "the vault answers the owner all the same" as dev claimtag status
  systemctl restart claimtagd
  check "and so does a vault that was started on such a system" as dev claimtag status
  mount -o remount,hidepid=0 /proc
else
  echo "skip  /proc cannot be mounted with hidepid here"
fi
# A vault that does lose sight of its callers (an older systemd, or a start
# without this unit) has to say so, and to answer nothing meanwhile. Here
# the vault's own /proc is given the option.
vp=$(mainpid claimtagd)
if nsenter -t "$vp" -m -- mount -o remount,hidepid=2 /proc 2>/dev/null; then
  out=$(as dev 'claimtag status' 2>&1)
  case "$out" in *hidepid*) ok "a vault that cannot see its caller says so, and why";; *) bad "a vault that cannot see its caller says so, and why"; echo "$out";; esac
  deny  "and answers no request meanwhile" as dev claimtag status
  nsenter -t "$vp" -m -- mount -o remount,hidepid=0 /proc
  check "it answers again once it sees its callers" as dev claimtag status
else
  echo "skip  the vault's own /proc cannot be mounted with hidepid here"
fi
kill "$dp" 2>/dev/null

echo "== exposure, as systemd rates the two units (0 is closed, 10 is open; for information)"
systemd-analyze security --no-pager claimtagd.service claimtag-guard.service 2>/dev/null | grep -i "overall exposure" | sed 's/^[^O]*//'

echo "== off again, and removal"
systemctl disable --now claimtag-guard >/dev/null 2>&1
deny  "disabled: not active" systemctl is-active --quiet claimtag-guard
check "disabled: nothing is refused" as dev "claude -c 'cat /home/dev/.aws/credentials' | grep -q FAKE"
check "status says it is not running" sh -c "claimtag-guard status | grep -q 'not running'"
systemctl enable --now claimtag-guard >/dev/null 2>&1
dpkg -P claimtag >/t/purge.log 2>&1 && ok "dpkg -P with both services running" || { bad "dpkg -P"; cat /t/purge.log; }
deny  "the vault service is gone" systemctl is-active --quiet claimtagd
deny  "the guard is gone" systemctl is-active --quiet claimtag-guard
check "nothing is refused any more" as dev "claude -c 'cat /home/dev/.aws/credentials' | grep -q FAKE"
deny  "no unit file is left" sh -c 'ls /usr/lib/systemd/system/claimtag* /etc/systemd/system/*.wants/claimtag*'

echo "== $fails failed"
[ "$fails" = 0 ] || { echo "--- journal: guard"; journalctl -u claimtag-guard --no-pager | tail -30; echo "--- journal: vault"; journalctl -u claimtagd --no-pager | tail -15; }
exit $fails

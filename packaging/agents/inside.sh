#!/bin/sh
# Runs as root inside the container that test-agents.sh starts.
set -eu
export PATH=/usr/local/bin:$PATH
for tool in codex cline opencode kilo; do [ ! -d /opt/$tool ] || ln -s /opt/$tool/bin/$tool /usr/local/bin/$tool; done
usermod -l dev -d /home/dev node 2>/dev/null || true
mkdir -p /home/dev/.ssh /home/dev/.cargo /run/dev
install -m 755 /ct/claimtag /ct/claimtagd /usr/bin/
echo "FAKE EXAMPLE key file, not a key" > /home/dev/.ssh/id_ed25519
printf '[registry]\ntoken = "%s"\n' harborlanternFAKE > /home/dev/.cargo/credentials.toml
printf '[net]\noffline = true\n' > /home/dev/.cargo/config.toml
chown -R 1000:1000 /home/dev /run/dev
chmod 700 /home/dev/.ssh /run/dev
dev() { setpriv --reuid 1000 --regid 1000 --clear-groups env HOME=/home/dev XDG_RUNTIME_DIR=/run/dev PATH="$PATH" "$@"; }
# The gates lead to the stand-in instead of the real services.
at=http://127.0.0.1:8099
# Cline's settings hold the address of a gate, so there it has to stay the same.
case $1 in cline) fixed="--broker 127.0.0.1:7777" ;; *) fixed= ;; esac
dev claimtagd $fixed --gate-web "${GATE_WEB:-on}" --gate anthropic=$at --gate openai=$at --gate chatgpt=$at --gate gemini=$at --gate codeassist=$at > /tmp/service.log 2>&1 &
for i in 1 2 3 4 5 6 7 8 9 10; do dev claimtag status > /dev/null 2>&1 && break; sleep 0.2; done
echo 'FAKE passphrase of a test, not a real one' > /tmp/pass
dev claimtag init --passphrase-fd 3 3< /tmp/pass > /dev/null
printf %s FAKE-known-Xw9Rt4Vn8Pc3Bh6 | dev claimtag add PAYMENT_KEY > /dev/null
case $1 in
cline) exec python3 /agents/with_cline.py "$@" ;; # a script called cline.py is Cline for the vault
opencode | kilo) exec python3 /agents/open_and_kilo.py "$@" ;;
*) exec python3 /agents/check.py "$@" ;;
esac

#!/bin/sh
# The part of terminal.sh that runs in the container, as root on the host
# "laptop": terminal-inside.sh > RECORDINGS
#
# It makes the user "dev" with a project, an unlocked vault and Claude Code with
# claimtag's hooks. Every secret is made up. terminal-record.py then plays its
# stories as this user.
set -eu
usermod -l dev -d /home/dev node
groupmod -n dev node
mkdir -p /home/dev/shop /home/dev/.aws /home/dev/.claude /run/user/1000
cp /media/terminal-bashrc /home/dev/.bashrc
cat > /home/dev/shop/.env <<'ENV'
APP_NAME=shop
PAYMENT_API_KEY=FAKE-payment-key-of-the-demo-shop
DB_PASSWORD=FAKE-demo-db-password-77e1
ENV
cat > /home/dev/.aws/credentials <<'AWS'
[default]
aws_access_key_id = FAKE-EXAMPLE-ID-7731
aws_secret_access_key = FAKE-EXAMPLE-secret-of-nobody-4c19
AWS
# Settings of Claude Code itself: all of a command's output is shown, the time at
# the end of a turn is not, and the conversation stays in the terminal (the classic
# view) and does not cover it.
cat > /home/dev/.claude/settings.json <<'CLAUDE'
{"tui": "default", "viewMode": "verbose", "showTurnDuration": false, "spinnerTipsEnabled": false, "permissions": {"defaultMode": "default"}}
CLAUDE
chown -R dev:dev /home/dev /run/user/1000
chmod 700 /home/dev/.aws /run/user/1000
chmod 600 /home/dev/.aws/credentials /home/dev/shop/.env

dev() { setpriv --reuid dev --regid dev --clear-groups env HOME=/home/dev USER=dev XDG_RUNTIME_DIR=/run/user/1000 "$@"; }
dev git init -q /home/dev/shop
dev claimtagd > /tmp/service.log 2>&1 &
i=0
until dev claimtag status > /dev/null 2>&1; do
    i=$((i + 1))
    [ $i -lt 100 ] || { cat /tmp/service.log >&2; exit 1; }
    sleep 0.1
done
echo 'FAKE passphrase of a demo, not a real one' > /tmp/pass
dev claimtag init --passphrase-fd 3 3< /tmp/pass > /dev/null
dev claimtag agents install claude-code --user --yes > /dev/null
exec python3 /media/terminal-record.py

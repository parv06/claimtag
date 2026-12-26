#!/bin/sh
# A two-minute demo with fake secrets, in a throwaway folder.
# It touches nothing of yours: its vault, its files and its service all live
# in a temporary folder and are gone when it ends.
#
#   go build -o bin/ ./cmd/... && scripts/demo.sh
set -eu
BIN=$(cd "$(dirname "$0")/.." && pwd)/bin
[ -x "$BIN/claimtag" ] || { echo "build first: go build -o bin/ ./cmd/..." >&2; exit 1; }
DEMO=$(mktemp -d)
export CLAIMTAG_HOME="$DEMO/vault" HOME="$DEMO" PATH="$BIN:$PATH"
mkdir -p "$CLAIMTAG_HOME" "$DEMO/shop"
# --agent-callers allow: the demo makes a vault of its own, with a passphrase
# that is written in this file. A real vault is made by its owner, and the
# service refuses to make one for a program that an AI tool started; with
# this switch the demo also runs when such a tool is what starts it.
"$BIN/claimtagd" --agent-callers allow >"$DEMO/service.log" 2>&1 &
SERVICE=$!
trap 'kill "$SERVICE" 2>/dev/null; wait "$SERVICE" 2>/dev/null; rm -r "$DEMO"' EXIT
i=0; while [ ! -S "$CLAIMTAG_HOME/claimtagd.sock" ] && [ $i -lt 100 ]; do sleep 0.05; i=$((i+1)); done

say() { printf '\n\033[1m# %s\033[0m\n' "$*"; }
show() { printf '$ %s\n' "$*"; }

cd "$DEMO/shop"
cat > .env <<ENV
APP_NAME=shop
PORT=8080
PAYMENT_API_KEY=FAKE-demo-payment-key-4f9a2c71d0b8
DB_PASSWORD=FAKE-demo-db-password-77e1
ENV

say "A project with secrets in its .env file (these are fake)"
show "cat .env"; cat .env

say "Create a vault. The passphrase is asked for; here the demo supplies one"
show "claimtag init"
printf 'FAKE demo passphrase, not a real one\n' > "$DEMO/pass"
claimtag init --passphrase-fd 3 3<"$DEMO/pass"

say "Move the secrets into the vault and leave masks in the file"
show "claimtag import .env --yes"; claimtag import .env --yes

say "The file now holds masks. An AI tool that reads it learns nothing"
show "cat .env"; cat .env

say "The vault lists names and masks, never values"
show "claimtag list"; claimtag list

say "Text that carries an original is masked on the way through, also in base64"
show "echo \"key: <the original>, encoded: <its base64>\" | claimtag filter"
printf 'key: FAKE-demo-payment-key-4f9a2c71d0b8, encoded: %s\n' "$(printf 'FAKE-demo-payment-key-4f9a2c71d0b8' | base64)" | claimtag filter

say "Every request is in the log, with the program that asked"
show "claimtag log --last 4"; claimtag log --last 4 2>/dev/null || claimtag log | tail -4
echo

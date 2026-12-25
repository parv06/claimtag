#!/bin/sh
# Runs the PostgreSQL broker against a real PostgreSQL server in a throwaway
# container, with psql as the app. Needs Docker, psql and openssl.
# Everything it creates (vault, certificates, container) is temporary, and the
# password is a made-up test value.
#   go build -o bin/ ./cmd/... && packaging/test-postgres.sh [IMAGE]
set -eu
here=$(cd "$(dirname "$0")" && pwd)
BIN=$here/../bin
image=${1:-postgres:16}
T=$(mktemp -d)
name=claimtag-pgtest-$$
PORT=$((20000 + $$ % 20000))
export CLAIMTAG_HOME="$T/vault" HOME="$T" PATH="$BIN:$PATH"
mkdir -p "$CLAIMTAG_HOME" "$T/certs"
pass=0; fail=0
ok()  { pass=$((pass+1)); echo "ok    $*"; }
bad() { fail=$((fail+1)); echo "FAIL  $*"; }
cleanup() {
    [ -n "${SERVICE:-}" ] && kill "$SERVICE" 2>/dev/null && wait "$SERVICE" 2>/dev/null
    docker stop "$name" >/dev/null 2>&1 || true
    rm -r "$T"
}
trap cleanup EXIT

# A made-up password, and a certificate for "localhost" signed by a test authority.
printf 'FAKE-pg-test-password-%s' "$$" > "$T/dbpass"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=claimtag test authority" \
    -keyout "$T/ca.key" -out "$T/ca.pem" 2>/dev/null
openssl req -newkey rsa:2048 -nodes -subj "/CN=localhost" -keyout "$T/certs/server.key" -out "$T/server.csr" 2>/dev/null
printf 'subjectAltName=DNS:localhost\n' > "$T/ext"
openssl x509 -req -in "$T/server.csr" -CA "$T/ca.pem" -CAkey "$T/ca.key" -CAcreateserial -days 2 \
    -extfile "$T/ext" -out "$T/certs/server.crt" 2>/dev/null
chmod 644 "$T/certs/server.key" "$T/dbpass"

# The server keeps its own copy of the key, owned by its own user, as it requires.
docker run -d --rm --name "$name" -p "127.0.0.1:$PORT:5432" \
    -v "$T/certs":/certs:ro -v "$T/dbpass":/dbpass:ro -e POSTGRES_PASSWORD_FILE=/dbpass \
    --entrypoint sh "$image" -c '
        mkdir -p /tls && cp /certs/server.crt /certs/server.key /tls/ && chown -R postgres /tls && chmod 600 /tls/server.key
        exec docker-entrypoint.sh postgres -c ssl=on -c ssl_cert_file=/tls/server.crt -c ssl_key_file=/tls/server.key' >/dev/null
i=0
until docker exec "$name" pg_isready -q -h 127.0.0.1 2>/dev/null && docker logs "$name" 2>&1 | grep -q "PostgreSQL init process complete"; do
    i=$((i+1)); [ $i -gt 120 ] && { echo "the server did not start"; docker logs "$name" 2>&1 | tail -20; exit 1; }
    sleep 0.5
done
sleep 1

# The vault trusts the test authority through the usual variable for extra roots.
# --agent-callers allow: this script may be started by an AI tool, and the
# vault would then refuse its binds. The passphrase is asked for either way.
SSL_CERT_FILE="$T/ca.pem" "$BIN/claimtagd" --agent-callers allow >"$T/service.log" 2>&1 &
SERVICE=$!
i=0; while [ ! -S "$CLAIMTAG_HOME/claimtagd.sock" ] && [ $i -lt 100 ]; do sleep 0.05; i=$((i+1)); done
printf 'FAKE test passphrase, not a real one\n' > "$T/pass"
claimtag init --passphrase-fd 3 3<"$T/pass" >/dev/null
claimtag add DB_PASSWORD < "$T/dbpass" >/dev/null
claimtag add OTHER <<X >/dev/null
FAKE-unbound-secret-$$
X
MASK=$(claimtag list --json | python3 -c 'import json,sys; print([s["mask"] for s in json.load(sys.stdin) if s["name"]=="DB_PASSWORD"][0])')
OTHERMASK=$(claimtag list --json | python3 -c 'import json,sys; print([s["mask"] for s in json.load(sys.stdin) if s["name"]=="OTHER"][0])')

# q PASSWORD USER DATABASE SQL: run one statement through the broker.
q() { claimtag run -- sh -c 'PGPASSWORD="$1" PGCONNECT_TIMEOUT=10 psql -X -h "$CLAIMTAG_PGHOST" -p "$CLAIMTAG_PGPORT" -U "$2" -d "$3" -Atc "$4" 2>&1' sh "$@"; }

echo "== over TLS, certificate checked"
claimtag bind DB_PASSWORD --alias db --scheme postgres --host "localhost:$PORT" --database postgres --user postgres --passphrase-fd 3 3<"$T/pass" >/dev/null
out=$(q "$MASK" postgres postgres "select 6*7") && [ "$out" = 42 ] && ok "a query through the broker with the mask as password" || bad "query: $out"
out=$(q "$MASK" postgres postgres "select ssl from pg_stat_ssl where pid = pg_backend_pid()") && [ "$out" = t ] && ok "the server sees an encrypted connection" || bad "ssl: $out"
out=$(q "$MASK" postgres postgres "create temp table t(x int); insert into t select generate_series(1,50000); select sum(x) from t") \
    && echo "$out" | grep -q 1250025000 && ok "a larger exchange passes through intact" || bad "large: $out"
out=$(q "$MASK" postgres postgres "select rolpassword like 'SCRAM-SHA-256%' from pg_authid where rolname='postgres'") && [ "$out" = t ] && ok "the server checked the login with SCRAM-SHA-256" || bad "scram: $out"

echo "== connection strings as apps write them"
for mode in disable prefer require; do
    out=$(claimtag run -- sh -c 'psql -X -Atc "select 1" "postgresql://postgres:$1@$CLAIMTAG_PGHOST:$CLAIMTAG_PGPORT/postgres?sslmode=$2&connect_timeout=10" 2>&1' sh "$MASK" "$mode") \
        && [ "$out" = 1 ] && ok "sslmode=$mode" || bad "sslmode=$mode: $out"
done

echo "== cancelling a query, and the guard on password statements"
start=$(date +%s)
out=$(claimtag run -- sh -c 'PGPASSWORD="$1" timeout -s INT 3 psql -X -h "$CLAIMTAG_PGHOST" -p "$CLAIMTAG_PGPORT" -U postgres -d postgres -Atc "select pg_sleep(25)" 2>&1' sh "$MASK") || true
took=$(( $(date +%s) - start ))
echo "$out" | grep -q "canceling statement due to user request" && [ "$took" -lt 15 ] \
    && ok "Ctrl-C in psql cancels the query on the server (${took}s, not 25)" || bad "cancel after ${took}s: $out"
out=$(q "$MASK" postgres postgres "ALTER ROLE postgres PASSWORD 'FAKE-changed-by-a-tool'") && bad "a password change went through" \
    || { echo "$out" | grep -q "sets a role's password is not passed on" && ok "ALTER ROLE ... PASSWORD is not passed on" || bad "alter role: $out"; }
out=$(q "$MASK" postgres postgres "select 6*7") && [ "$out" = 42 ] && ok "and the password at the server is unchanged" || bad "after alter role: $out"

echo "== refusals"
out=$(q "wrong-guess" postgres postgres "select 1") && bad "a guess was accepted" || { echo "$out" | grep -q "not a mask of this vault" && ok "a password that is no mask" || bad "guess: $out"; }
out=$(q "$(cat "$T/dbpass")" postgres postgres "select 1") && bad "the original was accepted" || { echo "$out" | grep -q "not a mask" && ok "the original itself is not accepted by the broker" || bad "original: $out"; }
out=$(q "$OTHERMASK" postgres postgres "select 1") && bad "an unbound secret was accepted" || { echo "$out" | grep -q "not bound to a PostgreSQL server" && ok "the mask of a secret without a postgres binding" || bad "unbound: $out"; }
out=$(q "$MASK" postgres template1 "select 1") && bad "another database was opened" || { echo "$out" | grep -q "allows only the database postgres" && ok "another database" || bad "database: $out"; }
out=$(q "$MASK" someone postgres "select 1") && bad "another user was accepted" || { echo "$out" | grep -q "allows only the user postgres" && ok "another user" || bad "user: $out"; }

echo "== the server's certificate must match the bound name"
claimtag bind DB_PASSWORD --alias db --scheme postgres --host "127.0.0.1:$PORT" --passphrase-fd 3 3<"$T/pass" >/dev/null
out=$(q "$MASK" postgres postgres "select 1") && bad "a certificate for another name was accepted" || { echo "$out" | grep -q "certificate was not accepted" && ok "a certificate that does not name the host stops the login" || bad "cert: $out"; }

echo "== a wrong password in the vault: the server's own answer reaches the app"
claimtag bind DB_PASSWORD --clear --passphrase-fd 3 3<"$T/pass" >/dev/null
claimtag bind OTHER --alias db --scheme postgres --host "localhost:$PORT" --passphrase-fd 3 3<"$T/pass" >/dev/null
out=$(q "$OTHERMASK" postgres postgres "select 1") && bad "a wrong password logged in" || { echo "$out" | grep -q "password authentication failed" && ok "the server refuses, and says so" || bad "wrong password: $out"; }

echo "== a locked vault"
claimtag lock >/dev/null
out=$(q "$MASK" postgres postgres "select 1") && bad "a locked vault logged in" || { echo "$out" | grep -q "locked" && ok "refused while locked" || bad "locked: $out"; }

echo "== nothing leaked"
orig=$(cat "$T/dbpass")
if grep -rqF "$orig" "$CLAIMTAG_HOME" "$T/service.log"; then bad "the original is in the vault folder or the service's output"; else ok "no original in the vault file, the audit log or the service's output"; fi
n=$(grep -c '"op":"pg-broker"' "$CLAIMTAG_HOME"/audit.jsonl 2>/dev/null || grep -rc 'pg-broker' "$CLAIMTAG_HOME" | awk -F: '{s+=$2} END {print s}')
[ "$n" -ge 18 ] && ok "every connection is in the audit log ($n lines)" || bad "audit log has $n pg-broker lines"

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]

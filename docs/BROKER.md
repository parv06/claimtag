# Broker: use a key without holding it

There are two brokers: one for HTTP APIs, described first, and one for [PostgreSQL](#postgresql).

The HTTP broker runs inside `claimtagd`, on `127.0.0.1` at a port picked at start (`claimtag status` shows it; `claimtagd --broker 127.0.0.1:7777` fixes it, `--broker off` disables it).

## Use

    claimtag add STRIPE_KEY
    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1 \
        --header Authorization --header-scheme Bearer --methods GET,POST
    claimtag run -- python app.py

`bind` asks for the passphrase again and names the secret and the host in its prompt. A binding is your approval of a destination; with only an unlocked vault to pass, any program that runs as you could approve a listener of its own (leak route R18 in the bench). The vault also refuses `bind` from a program that a known AI tool started, so type it in a terminal of your own. A script passes the passphrase with `--passphrase-fd N`.

`run` gives the command two kinds of variables, both addresses and never a secret:

    CLAIMTAG_BROKER=http://127.0.0.1:PORT
    CLAIMTAG_URL_STRIPE=http://127.0.0.1:PORT/stripe

The app sends its requests to `$CLAIMTAG_URL_STRIPE/v1/...` with the mask from its `.env` in the `Authorization` header. The broker puts the original in and sends the request to `https://api.stripe.com/v1/...`.

## Checks, in order

A request is refused, and logged, unless all of these hold:

1. The caller's socket belongs to the vault's user (read from the kernel's socket table).
2. It is not a proxy-style request (`CONNECT`, or a full URL in the request line).
3. The `Host` header is exactly the broker's own `127.0.0.1:PORT`. This stops a web page that points a host name at the loopback address.
4. There is no `Origin` and no `Sec-Fetch-Site` header: requests from a web page are refused.
5. The path has no `.` or `..` segment and no encoded dot, slash, backslash or NUL.
6. The vault is unlocked, and the first path segment is an alias with a binding.
7. The method is in the binding.
8. The rest of the path lies under the binding's prefix, counted in whole segments (`/v1` covers `/v1/x`, not `/v10`).
9. The bound header is present exactly once and holds the mask of that secret (standard or same-shape), after the header scheme if the binding has one.

Then the broker connects to the bound host itself:

- TLS 1.2 or later, with the system's certificate store and the normal checks. No option turns them off.
- Never through a proxy, whatever `HTTPS_PROXY` says.
- The address is checked when the connection is made, after name resolution. A public host name that resolves to a loopback, private or link-local address is refused, unless the binding says `--allow-private` or names such an address in so many words.
- `http` is accepted only when the bound host is a loopback address.
- A redirect is never followed. The redirect answer goes back to the caller as it is.

The answer is streamed back. If the host repeats the original in a header or in the body, in clear or in an ordinary encoding, it is replaced by the mask.

## What the log holds

One entry per request, allowed or refused: time, the caller (user id certain; process and program best effort), the secret's id, the alias, host, method, the binding's path prefix, the upstream status, and the reason for a refusal. Not the path, not the query, not a header, not a body.

## Limits

- **The mask is the permission.** Any program of the same user that can read the project's `.env` can make requests through the broker, to the bound host, method and path only. It can use the key there; it cannot see it or take it elsewhere. Bind narrowly.
- **A key in a header only.** A key in the query string, in the body, in a signed request (AWS SigV4) or as HTTP Basic (`base64(user:key)`) is not supported yet.
- **No WebSocket and no `Upgrade`.**
- **A streamed answer passes line by line, with two exceptions.** Text that ends with a line break is passed on at once: server-sent events and JSON lines are not delayed. What could still become part of a secret waits for the next line: the last word of a line that ends in a letter or a digit (it could be base64 wrapped over lines), and the beginning of a secret that has line breaks in it. An answer without line breaks, or with control characters or bytes that are not UTF-8, is passed on in steps of 64 KiB and at its end.
- **A compressed answer cannot be examined.** The broker asks the host for an uncompressed answer. If the host compresses anyway, the body is passed on with the header `X-Claimtag-Unscanned: 1`, and the log says so.
- **The caller's process is best effort.** Several processes can share a socket, and a process that marked itself non-dumpable cannot be looked into.
- **The original is copied to ordinary memory** for the time of the request, because Go's HTTP client takes headers as strings.
- **The request body is passed on as it is.** A mask in the body is not replaced.

## PostgreSQL

The second broker does the same for a database password. It listens on `127.0.0.1` at a port picked at start (`claimtag status` shows it; `claimtagd --pg-broker 127.0.0.1:6543` fixes it, `--pg-broker off` disables it).

### Use

    claimtag add DB_PASSWORD
    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start

`run` gives the command the address, which is the same for every PostgreSQL binding:

    CLAIMTAG_PGHOST=127.0.0.1
    CLAIMTAG_PGPORT=PORT

The app connects there in place of `db.example.com`, with the mask from its `.env` as the password:

    postgresql://app:ctag_...@127.0.0.1:PORT/shop

The mask tells the broker which secret is meant. The broker connects to `db.example.com` itself, logs in with the original, and from then on passes the connection through. The app never holds the password.

### Checks, in order

A connection is refused, and logged, unless all of these hold:

1. The caller's socket belongs to the vault's user.
2. The startup message is version 3 of the protocol, names a user, and does not ask for replication.
3. The vault is unlocked, and the password is a mask of this vault.
4. The secret behind the mask has a `postgres` binding.
5. If the binding names a database or a user, the connection asks for exactly that one.

Then the broker connects to the bound server:

- **TLS first, with the system's certificate store and the normal checks**, and the certificate must name the bound host. A server that does not offer TLS is refused. `--tls off` turns this off, and is accepted only when the bound host is a loopback address.
- **The address is checked when the connection is made**, as for HTTP: a public host name that resolves to a private address is refused unless the binding says `--allow-private` or names such an address.
- **Login methods:** SCRAM-SHA-256 (the default of PostgreSQL 14 and later), MD5 (older servers), and a clear-text password only inside TLS. With SCRAM the password itself is never sent, and the broker checks the server's proof that it knows the password too.
- **The server's own refusal** ("password authentication failed", "database does not exist") goes back to the app as it is.

### What the broker does after the login

It passes messages both ways without changing them, with two exceptions:

- **A request to cancel a query** (Ctrl-C in `psql`, a driver's timeout) is passed on to the right server. The request must carry the key the server gave that connection.
- **A statement that sets a role's password in plain SQL** (`ALTER ROLE … PASSWORD`, `CREATE USER … PASSWORD`) is not passed on. The connection is closed with an error, and the log has a line. Without this, an app could give its own database user a new password and would then hold a password that works.

That second check is a guard against accidents. It is not a boundary: SQL can be assembled at run time inside the database, and no filter in front of it will see that. See the limits below.

A running connection is closed when the vault locks, and when its secret is removed or bound differently. A connection in use keeps the vault from locking for idleness.

### The hop between the app and the broker

Both ends are on this machine, and the password on that hop is a mask. The broker still offers TLS there, with a certificate it makes at start and nobody signed, so that a connection string with `sslmode=require` keeps working. `sslmode=verify-ca` and `verify-full` will not work against the broker: use `require`, `prefer` or `disable` for this hop. The connection to the real server is always verified by the broker, whatever the app asks for.

### Limits

- **The mask is the permission, and a database connection is a wide one.** A program that can read the mask can do everything the bound database user may do: read, change and delete data. Bind a user with only the rights that program should have, and name the database and the user in the binding.
- **A database user can usually change its own password.** The guard above stops the plain statement. A tool that wants to get around it can. If that matters, limit at the server where the user may connect from (`pg_hba.conf`, or the provider's network rules), so that a password is of no use from elsewhere.
- **Queries and results are not examined.** An original that a query returns (a secret stored in a table) reaches the app unmasked.
- **Only the first 64 KiB of a statement are looked at** by the guard.
- **Passwords with non-ASCII characters are refused** for SCRAM, because the broker does not yet normalise them the way the standard requires.
- **No channel binding** (`SCRAM-SHA-256-PLUS`), no GSSAPI, no client certificates, no replication connections.
- **Tested with** PostgreSQL 16 and `psql` (libpq) by `packaging/test-postgres.sh`. Other drivers use the same messages, but have not been run here.

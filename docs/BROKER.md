# Broker: use a key without holding it

There are two brokers: one for HTTP APIs, described first, and one for [PostgreSQL](#postgresql). What an AI tool sends to the service of its model goes through a [gate](GATE.md), at the same address.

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

1. The caller's socket belongs to the vault's user (read from the kernel's socket table). A connection of another user, or of a caller that cannot be identified, is answered with `403` and closed before a byte of it is read.
2. It is not a proxy-style request (`CONNECT`, or a full URL in the request line).
3. The `Host` header is exactly the broker's own `127.0.0.1:PORT`. This stops a web page that points a host name at the loopback address.
4. There is no `Origin` and no `Sec-Fetch-Site` header: requests from a web page are refused.
5. The path has no `.` or `..` segment and no encoded dot, slash, backslash or NUL. A segment such as `..;x` counts as `..`: some servers drop what follows the `;` before they resolve the path.
6. The vault is unlocked, and the first path segment is an alias with a binding.
7. The method is in the binding. So is any method the request asks the host to use in its place, in the header `X-HTTP-Method-Override`, `X-HTTP-Method` or `X-Method-Override` or in the query as `_method`.
8. The rest of the path lies under the binding's prefix, counted in whole segments (`/v1` covers `/v1/x`, not `/v10`).
9. The bound header is present exactly once and holds the mask of that secret (standard or same-shape), after the header scheme if the binding has one.
10. No other original of the vault is on its way to this host: see [What else is in the request](#what-else-is-in-the-request).

Then the broker connects to the bound host itself:

- TLS 1.2 or later, with the system's certificate store and the normal checks. No option turns them off.
- Never through a proxy, whatever `HTTPS_PROXY` says.
- The address is checked when the connection is made, after name resolution. A public host name that resolves to a loopback, private or link-local address is refused, unless the binding says `--allow-private` or names such an address in so many words.
- `http` is accepted only when the bound host is a loopback address.
- A host name never leads to `::1`, and on Linux the program that listens on this machine must not have been started by an AI tool. Both are explained in the next section.
- A redirect is never followed. The redirect answer goes back to the caller as it is.
- `Range` and `If-Range` are not passed on, so the host sends its whole answer. A host that repeats the original could otherwise be asked for it in two halves, and half an original is not recognised.
- A status from the host that is no HTTP status (below 200 or above 999) is not passed on: the caller gets `502`, and the log says that the original went out.

The answer is streamed back. If the host repeats the original in a header or in the body, in clear or in an ordinary encoding, it is replaced by the mask.

## What else is in the request

The broker puts in the one original that the request has the mask of. A program can have another one from somewhere else and send it along: a crash report with the whole environment in it, or a tool that was tricked into posting a key as a comment. So the address, the headers and the body of every request are searched for the originals of the vault, in clear and in the [encodings the matcher knows](PERFORMANCE.md). One that is not bound to this host stops the request with `422`, and the log names the secret. One that is bound to this host may pass, since the host has it anyway.

The first megabyte of a body is read before the host is called. If an original stands in there, nothing is sent. A longer body is passed on while it is searched, and the connection is broken off before the original has gone out whole. Nothing in a request is changed.

This finds what the vault knows. A secret that it does not know passes, unlike at a gate.

## From a container

A container without a network can use the broker too, through a socket: `share/broker.sock` beside the vault's own socket (`claimtag status` shows it). Only programs of the vault's user are answered there, as at the port. Mount the folder `share`, and start the program inside with

    claimtag run --broker-socket /path/in/the/container -- python app.py

`claimtag run` then listens on an address of the container's own and passes on what comes there, so the variables above hold as before. The vault itself cannot be reached that way, and neither can the PostgreSQL broker. A host that has a gate is reached through the gate only. `claimtag run --isolated` does all of this for an AI tool: [ISOLATION.md](ISOLATION.md).

## Destinations on this machine

A binding to `http://127.0.0.1:8080`, or to a database on `localhost`, sends the original to whichever program holds that port. Nothing like a certificate says who that is. Two rules follow, for both brokers.

**A host name never leads to the IPv6 loopback address.** `localhost` stands for `127.0.0.1` and for `::1`, and which of them is tried first differs from one system to the next. A program that listens on the one your service does not use would be handed the request. So a name is only ever followed to `127.0.0.1`. If your service listens on `::1` alone, name that address in the binding:

    claimtag bind LOCAL_KEY --alias local --scheme http --host '[::1]:8080' ...

`[::1]` is the only IPv6 address a binding may name so far.

**The program that listens must not have been started by an AI tool** (Linux). On this machine a port belongs to whoever listens on it first: an AI tool would only have to listen on the port of a service that is not running, and then ask the broker for a request. Before the broker connects to an address of this machine, it looks up the processes that listen there. If one of them, or a program above it, is a known AI tool, the request is refused with `502` and logged with the tool's name. The same holds when you let an AI tool start your development server and then send a real key to it: start that server yourself, in a terminal that no AI tool controls.

`claimtagd --agent-listeners allow` switches the second rule off, for a machine where every terminal belongs to an AI tool. The tests of this project use it, because their stand-in servers run inside the test.

What the lookup cannot see, so that it stays a second line and not a boundary:

- **A listener of another user.** A container's published port is held by a program of root. Only the user id of such a listener can be read, and the request goes through.
- **Every listener, in the packaged install.** There the service runs as a user of its own, so each program of yours is "a listener of another user" to it: it can read whose socket holds the port, and not which process. In that install this rule finds nothing, and a binding to `127.0.0.1` reaches whichever program holds the port. The first rule holds there as everywhere.
- **A program that detached from the tool that started it.** Only the chain of parents gives a tool away.
- **A listener that appears in the instant between the lookup and the connection.**
- **macOS and Windows**: the lookup is not written for them yet. See `PLATFORMS.md`.

The first line is yours: bind a destination on this machine only for a secret that is of no use anywhere else, such as the password of a development database.

## What the log holds

One entry per request, allowed or refused: time, the caller (user id certain; process and program best effort), the secret's id, the alias, host, method, the binding's path prefix, the upstream status, and the reason for a refusal. Not the path, not the query, not a header, not a body.

The entry is written when the answer is complete. An answer that is still on its way after 5 seconds, as a stream of events is, gets a first entry at that point (`sent; the answer is still being passed on`) and its ordinary entry at the end. If the service is stopped by force in the first 5 seconds of an answer, that request has no entry.

## Limits

- **The mask is the permission.** Any program of the same user that can read the project's `.env` can make requests through the broker, to the bound host, method and path only. It can use the key there; it cannot see it or take it elsewhere. Bind narrowly.
- **A key in a header only.** A key in the query string, in the body, in a signed request (AWS SigV4) or as HTTP Basic (`base64(user:key)`) is not supported yet.
- **No WebSocket and no `Upgrade`.**
- **A streamed answer passes line by line, with two exceptions.** Text that ends with a line break is passed on at once: server-sent events and JSON lines are not delayed. What could still become part of a secret waits for the next line: the last word of a line that ends in a letter or a digit (it could be base64 wrapped over lines), and the beginning of a secret that has line breaks in it. An answer without line breaks, or with control characters or bytes that are not UTF-8, is passed on in steps of 64 KiB and at its end.
- **A compressed answer cannot be examined.** The broker asks the host for an uncompressed answer. If the host compresses anyway, the body is passed on with the header `X-Claimtag-Unscanned: 1`, and the log says so.
- **The caller's process is best effort.** Several processes can share a socket, and a process that marked itself non-dumpable cannot be looked into.
- **The original is copied to ordinary memory** for the time of the request, because Go's HTTP client takes headers as strings.
- **The request body is searched and not changed.** A mask in the body is not replaced by its original. A method named inside a form body (`_method=DELETE` in a POST, as some web frameworks read it) is not seen either: bind such a host for the methods you mean to allow, and keep the path prefix narrow.
- **512 connections at one time.** One more is answered with `503` and closed. The same number holds for the PostgreSQL broker. The service needs the remaining file descriptors for its own work.
- **No time limit on a request's body or on an answer.** Uploads and streamed answers may take long. The headers of a request must arrive within 10 seconds.
- **What callers that are not the owner write to the log is limited**: five entries at once, then one every 30 seconds, with a count of those left out. Another user of this machine cannot push the owner's history out of the log.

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

1. The caller's socket belongs to the vault's user. A connection of another user is answered with an error and closed before a byte of it is read.
2. The startup message is version 3 of the protocol, names a user, and does not ask for replication.
3. The vault is unlocked, and the password is a mask of this vault.
4. The secret behind the mask has a `postgres` binding.
5. If the binding names a database or a user, the connection asks for exactly that one.

Then the broker connects to the bound server:

- **TLS first, with the system's certificate store and the normal checks**, and the certificate must name the bound host. A server that does not offer TLS is refused. `--tls off` turns this off, and is accepted only when the bound host is a loopback address.
- **The address is checked when the connection is made**, as for HTTP: a public host name that resolves to a private address is refused unless the binding says `--allow-private` or names such an address. The two rules for destinations on this machine hold here too.
- **Login methods:** SCRAM-SHA-256 (the default of PostgreSQL 14 and later). MD5 and a clear-text password only inside TLS. With SCRAM the password itself is never sent, and the broker checks the server's proof that it knows the password too.
- **The login follows the standard's order, and the original is used once.** A server is refused when it skips its own proof, sends its messages out of order, asks for the password a second time (another salt, or another method on top), or asks for fewer than 4096 rounds of hashing.
- **The original is used only while the secret is bound as it was** when the connection began. If the vault locks, or the secret is removed or bound differently, while a login is under way, the login is refused at its end and the app gets an error.
- **The server's own refusal** ("password authentication failed", "database does not exist") goes back to the app as it is.

### What the broker does after the login

It passes messages both ways without changing them, with two exceptions:

- **A request to cancel a query** (Ctrl-C in `psql`, a driver's timeout) is passed on to the right server. The request must carry the key the server gave that connection.
- **A statement that sets a role's password in plain SQL** (`ALTER ROLE … PASSWORD`, `CREATE USER … PASSWORD`) is not passed on. The connection is closed with an error, and the log has a line. Without this, an app could give its own database user a new password and would then hold a password that works. The broker reads the statement's words as the server does: a quoted name, a comment inside a comment, or a missing space (`ALTER ROLE"app"PASSWORD'x'`) do not hide it, and a row that is inserted with such a sentence in a string is not taken for it. A session can change how a backslash in a string is read, and with it where a string ends, so both readings are tried.

That second check is a guard against accidents. It is not a boundary: SQL can be assembled at run time inside the database, and no filter in front of it will see that. See the limits below.

A running connection is closed when the vault locks, and when its secret is removed or bound differently. A connection in use keeps the vault from locking for idleness.

### The hop between the app and the broker

Both ends are on this machine, and the password on that hop is a mask. The broker still offers TLS there, with a certificate it makes at start and nobody signed, so that a connection string with `sslmode=require` keeps working. `sslmode=verify-ca` and `verify-full` will not work against the broker: use `require`, `prefer` or `disable` for this hop. The connection to the real server is always verified by the broker, whatever the app asks for.

### Limits

- **The mask is the permission, and a database connection is a wide one.** A program that can read the mask can do everything the bound database user may do: read, change and delete data. Bind a user with only the rights that program should have, and name the database and the user in the binding.
- **A database user can usually change its own password.** The guard above stops the plain statement. A tool that wants to get around it can: the statement can be built inside a `DO` block or a function, or put together from pieces and run with `EXECUTE`, and the broker does not look into those. A statement that changes a role and uses the bare word `password` for something else is refused as well. If that matters, limit at the server where the user may connect from (`pg_hba.conf`, or the provider's network rules), so that a password is of no use from elsewhere.
- **Queries and results are not examined.** An original that a query returns (a secret stored in a table) reaches the app unmasked.
- **Only the first 64 KiB of a statement are looked at** by the guard.
- **Passwords with non-ASCII characters are refused** for SCRAM, because the broker does not yet normalise them the way the standard requires.
- **A server with `scram_iterations` below 4096 is refused.** PostgreSQL 16 and later let a server lower the number. With fewer rounds the proof that the broker sends would make the password cheap to guess for whoever receives it.
- **Without TLS, whoever holds the port takes part in the login.** `--tls off` is accepted for a loopback address only, and there the broker answers SCRAM alone. The program on the port still receives a proof from which a weak password can be guessed (4096 rounds a guess), and it can pass the login on to the real server. Use `--tls off` only for a database whose password is of no use anywhere else.
- **No channel binding** (`SCRAM-SHA-256-PLUS`), no GSSAPI, no client certificates, no replication connections.
- **Tested with** PostgreSQL 16 and `psql` (libpq) by `packaging/test-postgres.sh`. Other drivers use the same messages, but have not been run here.

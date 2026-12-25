# Broker: use a key without holding it

The broker runs inside `claimtagd`, on `127.0.0.1` at a port picked at start (`claimtag status` shows it; `claimtagd --broker 127.0.0.1:7777` fixes it, `--broker off` disables it).

## Use

    claimtag add STRIPE_KEY
    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1 \
        --header Authorization --header-scheme Bearer --methods GET,POST
    claimtag run -- python app.py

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
- **Streaming answers are delayed** by the matcher's tail of a few kilobytes: a server-sent event stream arrives in steps.
- **A compressed answer cannot be examined.** The broker asks the host for an uncompressed answer. If the host compresses anyway, the body is passed on with the header `X-Claimtag-Unscanned: 1`, and the log says so.
- **The caller's process is best effort.** Several processes can share a socket, and a process that marked itself non-dumpable cannot be looked into.
- **The original is copied to ordinary memory** for the time of the request, because Go's HTTP client takes headers as strings.
- **The request body is passed on as it is.** A mask in the body is not replaced.

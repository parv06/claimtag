# Matcher: what it finds, how fast, and its limits

Measured on 25 December 2026 on the development machine: AMD Ryzen 5 7530U, Go 1.27.5, Linux 7.0. Repeat with:

    go test -bench=. -benchmem ./internal/match/
    go test -run TestNoFalseAlarmOnGoSource -v ./internal/match/
    go test -fuzz=FuzzMask -fuzztime=30s ./internal/match/

## What is found

A known secret is found by exact comparison in the text as it is, and in what the text decodes to, up to three encodings deep.

| Form | Notes |
| --- | --- |
| plain | |
| base64, standard and URL-safe | with or without padding, at every alignment, wrapped over lines |
| hex | both cases; unbroken, or pairs separated by space, comma, colon or dash, or written as `0x..` |
| URL-encoding | `%XX` in either case, `+` as space |
| backslash escapes | `\uXXXX` with surrogate pairs, `\xXX`, and the one-letter escapes of JSON, JavaScript, C and Python |
| HTML character references | decimal, hex, and the five named ones |
| base32 | standard alphabet |
| gzip and zlib | inside another encoding, such as base64; up to 1 MiB after inflating |
| UTF-16 | as produced by PowerShell's encoded commands |
| zero-width characters and full-width letters | the only two deliberate disguises that are undone |

The leak bench reports 15 of 15 ordinary encodings masked and 2 of 13 deliberate tricks (`leak-bench/results/`).

An encoded secret is replaced by the mask in clear. The replacement covers exactly the characters that carried the secret; a compressed stream is replaced as a whole.

## How the secrets are held

Originals should not sit in ordinary Go strings, which the runtime may copy and never wipes. Two options were considered:

- **A, chosen.** Each original is copied once into memory that is locked, kept out of dumps, and outside the Go heap. The matcher compares against those bytes in place, one secret after another. Nothing is derived from the secrets.
- **B, rejected.** A search automaton over all secrets and all their encoded forms. One pass over the text, so faster with many secrets, but the automaton is a copy of every secret on the ordinary heap, in a form that is hard to wipe.

The cost of A shows in the table below: time grows with the number of secrets.

## No minimum length

`SPEC.md` planned a minimum length below which encoded forms are not matched. It turned out not to be needed: matching is exact in every form, so a short secret gives no more false alarms encoded than plain. The vault's own minimum of 8 bytes for a value is the only limit.

## False alarms

The matcher was run with four fixture secrets over the whole source of the Go standard library: 8,098 files, 92.8 MB. **0 false alarms**, every file returned byte for byte.

An exact matcher gives a false alarm only when a secret's bytes really occur in the text. That can happen with a weak secret such as a dictionary word; the vault does not judge the strength of a value.

## Speed

| Input | Secrets | Throughput | Memory allocated per MB of input |
| --- | --- | --- | --- |
| Go source, 8 MB in 700 files | 1 | 53 MB/s | 21 MB |
| Go source | 10 | 47 MB/s | 21 MB |
| Go source | 100 | 8 to 25 MB/s (two runs) | 21 MB |
| Plain log text, 4 MB | 10 | 80 MB/s | 3.4 MB |

A typical tool output of 100 kB takes about 2 ms with ten secrets.

The allocation figure is high: every decoded view records where each of its bytes came from. It is short-lived garbage, not held memory.

## Streaming

`Matcher.NewWriter` masks a stream and holds back a tail of `12 x longest secret + 1024` bytes, at least 4096. The longest ordinary encoding of a secret is `\uXXXX` for every byte, six times its length. A test feeds every encoding through the stream in chunks of 1 byte and up, and requires the same result as the one-shot call.

Limits of the stream:

- A secret inside compressed data is found only when the whole compressed run lies within the tail.
- A secret wrapped in more layers than the tail can hold (for example `\u` escapes of base64 of base64 of a long secret) can be missed at a chunk boundary. The one-shot call has no such limit.

`claimtag filter` and `mask-file` use the one-shot call, on at most 8 MiB.

## Not measured, not handled

- **Worst-case input.** Text built to be slow (very long runs of base64 characters nested three deep) was not studied. Fuzzing for 30 seconds found no crash and no hang; that is not a bound. The service handles one request per connection, so a slow request delays only its own caller's answer, but it does use a processor.
- **More than three layers.** Four encodings deep is not found.
- **Other encodings.** base85, base58, quoted-printable, uuencode, and any cipher or transformation are not decoded.
- **Secrets of other character sets.** Full-width folding assumes an ASCII secret.

## Format rules

`rules/formats.json` holds the shapes of 15 kinds of well-known keys. A match gives a warning from `claimtag scan` and `claimtag mask-file` ("looks like a GitHub token that the vault does not know"), with the file and line and without the text. Nothing is masked or refused because of a rule.

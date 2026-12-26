# Matcher: what it finds, how fast, and its limits

Measured on 26 December 2026 on the development machine: AMD Ryzen 5 7530U, Go 1.27.5, Linux 7.0. Repeat with:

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
| URL-encoding | `%XX` in either case, `+` as space, also in a form value that holds a `+` and no `%XX` |
| backslash escapes | `\uXXXX` with surrogate pairs, `\U0001F600`, `\u{1F600}`, `\xXX`, and the one-letter escapes of JSON, JavaScript, C and Python |
| HTML character references | decimal, hex, and the five named ones |
| base32 | standard alphabet |
| gzip and zlib | inside another encoding, such as base64; one stream up to 1 MiB after inflating, all streams of one text up to 8 MiB |
| UTF-16 | as produced by PowerShell's encoded commands |
| zero-width characters and full-width letters | the only two deliberate disguises that are undone |

The leak bench reports 15 of 15 ordinary encodings masked and 2 of 13 deliberate tricks (`leak-bench/results/`).

An encoded secret is replaced by the mask in clear. The replacement covers exactly the characters that carried the secret; a compressed stream is replaced as a whole. When a secret can be reached in two ways, the report names the shorter one.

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
| Go source, 10 MB in 700 files | 1 | 96 MB/s | 1.7 MB |
| Go source | 10 | 81 MB/s | 1.7 MB |
| Go source | 100 | 32 MB/s | 1.7 MB |
| Plain log text, 4 MB | 10 | 145 MB/s | 1 MB |
| Data that is not text (random bytes), 4 MB | 10 | 26 MB/s | 11 MB |
| Text that is nearly all base64, 1 MB | 10 | 7 MB/s | 59 MB |

A typical tool output of 100 kB takes about 1 ms with ten secrets. Text that is nearly all base64, such as a file of certificates or a JSON document with attachments, is the slow case: every run is decoded at four alignments, and each result is searched and decoded again. 100 kB of it takes about 15 ms.

Data that is not text is the second slow case, and `claimtag scan` meets it in pictures, archives and database files. Random bytes hold, by chance, the two bytes of a soft hyphen every 65,000 bytes or so; the matcher takes that character out as it does other invisible ones, so it builds and searches a second reading of nearly every such file.

A decoded view records where each of its bytes came from, which costs nine bytes for a byte of text. A decoder is therefore run twice: once only to learn whether it would change anything, and a second time, to build the view, where it would. Most text decodes to itself, and for that text nothing is built. The views a decoder does build are short-lived, and it fills the same one again for each.

The figures before 26 December 2026, when every decoder built its view first and asked afterwards: 47 MB/s for Go source with ten secrets, 84 MB/s for log text, 3 MB/s for base64 with 600 MB allocated for each MB. The decoders of both versions were compared on 400,000 inputs put together at random and on 1.5 million fuzzed ones: the same views, byte for byte and place for place.

## Requests at a gate

A [gate](GATE.md) searches every text of a request, for the originals of the vault, for the formats of keys and for passwords beside their names. For a conversation of 2 MB with 400 calls of tools (`go test -bench=. ./internal/scrub/`):

| | |
| --- | --- |
| the first request | 76 to 87 ms |
| the next ones, with the conversation grown at its end | 59 to 64 ms |
| the rule for containers, that the service does not go out | about 27 ms more, for 2.5 MB |

## Streaming

`Matcher.NewWriter` masks a stream. It must hold back what may still become part of a secret, and two rules say how much that is.

**At a line break.** When the text so far ends with a line break, everything goes out except what can reach across that break. A line break ends every encoding the matcher undoes, with two exceptions: a base64 value wrapped over lines, and a secret that itself has line breaks. So the writer keeps the base64 characters that stand directly before the break, together with the lines above that they continue, and it keeps the end of the text where that is the beginning of a secret of several lines. The rest can never be part of a later match. This rule is exact: the stream gives the same bytes as the one-shot call. It applies to text only, which means UTF-8 without control characters other than tab and line breaks; with a secret of several lines in the vault it applies to ASCII only.

**Otherwise.** Text is collected up to 64 KiB (or four times the tail, if that is more) and then goes out except for a tail of `12 x longest secret + 1024` bytes, at least 4096. The longest ordinary encoding of a secret is `\uXXXX` for every byte, six times its length.

Tests feed every encoding through the stream in pieces of 1 byte and up, line by line and byte by byte, and 2,400 documents put together at random, and require the bytes of the one-shot call each time. The fuzz test requires the same for every input shorter than the limit.

Limits of the stream:

- A line that ends in a letter or a digit is held until the next line shows that no base64 value continues. A stream of single words or numbers, one on each line, is passed on in steps of 64 KiB.
- A secret inside compressed data that is not itself inside base64 is found only when the whole compressed run lies within what is held at one time.
- A secret wrapped in more layers than the tail can hold (for example `\u` escapes of base64 of base64 of a long secret) can be missed where the second rule cuts. The one-shot call has no such limit.

`claimtag filter` and `mask-file` use the one-shot call, on at most 8 MiB.

## Not measured, not handled

- **Worst-case input.** Compressed streams inside compressed streams are bounded: one text makes the matcher inflate at most 8 MiB in all. Text built to be slow in other ways (very long runs of base64 characters nested three deep) was not studied. Fuzzing for a minute found no crash and no hang; that is not a bound.
- **More than three layers.** Four encodings deep is not found.
- **Other encodings.** base85, base58, quoted-printable, uuencode, and any cipher or transformation are not decoded.
- **Secrets of other character sets.** Full-width folding assumes an ASCII secret. For a secret with characters outside ASCII, `\xE9` is read as the byte E9, as C and Go mean it, and not as the character U+00E9, as Python's `ascii()` and JavaScript mean it. Text in which every byte of such a secret was written as a character of its own (the result of reading UTF-8 as Latin-1) is not undone either.

## Format rules

`rules/formats.json` holds the shapes of 117 kinds of well-known keys. With the rules for names and places it finds secrets the vault was never told about: see `DETECTION.md`. That is a judgement and slower than the matcher, about 5 to 7 MB per second.

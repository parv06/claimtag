# Finding secrets the vault does not know

An original that is in your vault is found for certain: the text is compared with it, in clear and in the usual encodings (`PERFORMANCE.md`). This page is about the other kind: a secret nobody has told the vault about yet. For that there is no comparison, only a judgement by what a text looks like. It is made on your machine. No key is ever tried out at its provider, because that would send it there.

Used by the hook of an AI tool, by `claimtag scan` and with it by every hook of a version control system, by `claimtag import`, by `claimtag mask-file` for its warning, and by the browser extension, which carries it and needs no vault for it. The extension asks about what is certain or likely.

## How sure a find is

| Grade | Meaning | What `claimtag scan` does with it | What the hook of an AI tool does with it |
| --- | --- | --- | --- |
| certain | Nothing else looks like this: a private key block with the key in it | Reported | Taken out of tool output; stops a prompt |
| likely | The shape of a well-known key, or a value in a place made for secrets that looks as if a program had made it, or like a password a person made up | Reported | The same |
| possible | The place is one for secrets, and the value could be one. More often it is a test value, a label or a setting | Counted. `--possible` lists it. It never stops a commit | Nothing |

Reports name the file, the line, the rule and the name the value stands under. They never hold the value.

## The rules

| Rule | What it finds |
| --- | --- |
| `format/…` | The shapes of 66 kinds of keys, from `rules/formats.json`: cloud, source hosting, payment, mail, chat and AI providers, and private keys in PEM form. A private key counts from its first line to its last, also on one line, in quotes, joined from pieces, or behind the signs of a comment |
| `secret-name` | A value under a name that says secret: `DB_PASSWORD=`, `"apiKey":`, `client_secret =`, `password: …`, `<secretKey>`, `setToken("…")`, `-e API_KEY=`, `os.environ["…"]`, a name in one field and the value in the next (`name:` and `value:`), a note such as "the password is …" |
| `table-column` | A value in a column headed by such a name: CSV, a Markdown table, a list of cells |
| `url-password`, `url-token` | The password in `scheme://user:password@host`, and a token that stands there alone |
| `auth-header`, `cookie` | What follows `Authorization: Bearer`, `Basic` and the like, and the cookie of a session |
| `command-login` | The password option of about 40 commands, such as `curl -u`, `mysql -p`, `docker login -p`, `sshpass -p` |
| `sql-login` | `IDENTIFIED BY '…'` of MySQL and Oracle. `WITH PASSWORD '…'` of PostgreSQL is found by its name |
| `kube-secret` | The data of a Kubernetes Secret, plain or in base64 |
| `packed-login`, `netrc`, `pgpass` | Logins in Docker's `config.json`, in `.netrc` and in `.pgpass` |
| `aws-secret` | A secret access key next to its access key id |
| `web-key`, `putty-key` | The private part of a JSON Web Key, and of a key file of PuTTY |
| `password-hash` | The hash of a password (bcrypt, Argon2, crypt). Always only possible |

Names are read word by word, so `awsSecretAccessKey`, `AWS_SECRET_ACCESS_KEY` and `aws-secret-access-key` are the same. The words for password, key and secret are known in more than 40 languages. Names that only sound alike are left alone: `PASSWORD_MIN_LENGTH`, `TOKEN_URL`, `PUBLIC_KEY`, `RECAPTCHA_SITE_KEY`, `NEXT_PUBLIC_…`, `cache_key`, `monkey`.

Everything is looked for in the text as it is and inside base64, hexadecimal, base32, percent-encoding, backslash escapes, HTML entities, UTF-16, gzip and zlib, two layers deep.

## How a value is judged

- **Passed over:** a variable or a way to one (`$DB_PASS`, `process.env.X`, `config.password`), a reference into a secret manager, a mask, a stand-in (`changeme`, `<your key>`, `xxxx`, `1234567890`), and what is plainly something else: a number, a date, a version, a host, a path, an address without a login.
- **Made by a program:** the mix of letters and digits, and for letters alone the order of the letters: `qzxkjvbp` follows no language. This is measured letter pair by letter pair, not by entropy alone, which takes long words for keys.
- **Made by a person:** words with capitals, digits or signs in them, such as `Word84!`.
- **In a real `.env` file, and in others made for logins** (`.npmrc`, `.netrc`, `credentials`, `terraform.tfvars` …) nearly any value under a secret name is likely. A bad password opens the door as well as a good one, so `supersecret` and `password123` are reported there. Only what was plainly never filled in is passed over. An example (`.env.example`) is judged like any other file.
- **In tests, examples and templates** a value under a name is at most possible, unless it has the shape of a well-known key.

## Measured

On 27 December 2026, with the tests in `internal/detect` (`go test -v -run 'HowMuch|FalseAlarms|Settings' ./internal/detect/`) and `go run ./internal/detect/measure DIR…`.

**What is found.** Secrets made up by the test, of 16 kinds, were written in 74 ways: `.env`, YAML, JSON, XML, 14 programming languages, headers, commands, notes, tables.

| Kind of value | Found as likely |
| --- | --- |
| Hexadecimal, UUID, letters and digits (32 or more), base64 | 99.7 to 100 % |
| Letters and digits, 20 to 24 characters | 98.7 to 99.5 % |
| Passwords of a word with digits, capitals or signs | 98.7 to 100 % |
| 20 small letters in random order | 87 % |
| A password of two plain words, `wordword` | 5.5 %, and 42 % more as possible |

Without the last kind that is 22,671 of 22,920, or 98.9 %. In a `.env` file it was all of them. The names of 405 secret settings and 119 other settings of widely used programs are a test of their own: all of the first are found in a `.env` file, and none of the others is taken for one.

**These numbers are no promise for your files.** The same person wrote the rules and the texts of the test. They show what kind of thing is missed, and they keep a later change from making it worse.

**False alarms.** In 65,652 different files (875 MiB) of published Go modules, 90 values were likely by their name or place, in 53 files: one file in 1,200. 252 private keys and 156 keys of known shape came on top. Nearly all were what they looked like, keys in tests and in examples of documentation. In 12,978 files (105 MiB) of npm packages there were 16 likely finds in all.

**Speed.** 5 to 7 MB per second on one core of a Ryzen 5 7530U. The time grows with the length of the text and not faster, also for texts made to be slow; a test holds it to that.

## What is not found

- **A secret that looks like nothing.** Random text with no telling name beside it is left alone, because hashes, ids and pieces of data look the same. A password that is a plain word is at most possible outside files made for logins.
- **A key put together by a program** from pieces under names that say nothing, or turned around, or shifted.
- **A picture, a scan of a page, sound.** Nothing is read in them.
- **What is encrypted or in a format that is not opened:** archives, office documents, databases. An original the vault knows is still looked for in the bytes of such a file as they are.
- **Values longer than 4,096 characters** under a name. What is in them is still searched for known shapes.

Put a secret into the vault and none of this matters for it any more: then it is compared, and not judged.

## In the output of an AI tool's commands

The hook puts a note in the place of what it takes out:

    db:
      user: app
      password: [hidden by claimtag: a value (1)]

The AI tool is told once what the note means. Three things follow from it:

- **The same value has the same number, and all of it goes.** Once a value has given itself away in one place (`API_KEY=...`), every copy in the same output is taken out: under a name that says nothing, inside a longer text, in base64 or hexadecimal. A single ordinary word is the exception (`DB_PASSWORD=supersecret`): it is hidden where it stands as a password and left alone elsewhere, because hiding every `supersecret` would say more than it hides.
- **A note is never written back.** A command, or a file about to be written, that holds a note is refused: it would replace the real value with the note. The AI tool can change the lines around it.
- **A note cannot be used.** It has no original behind it. To let the AI tool work with the value, store it: `claimtag import .env` or `claimtag add NAME`. From then on a mask stands in its place, and a mask works through the broker.

Whoever does not want this sets `CLAIMTAG_HIDE_UNKNOWN=off` in the environment the AI tool is started from. The secrets of the vault are masked all the same.

## When a find is wrong

- One line: write `claimtag:allow` on it, in a comment.
- A file or a folder: a line in `.claimtagignore` at the top of the project, one glob per line, a name ending in `/` for a folder. The report names what was set aside.
- Both speak only for guesses. An original the vault knows is reported all the same.

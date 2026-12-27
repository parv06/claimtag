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
| `format/…` | The shapes of 117 kinds of keys, listed in [FORMATS.md](FORMATS.md): cloud, source hosting, payment, mail, chat and AI providers, and private keys in PEM form. A private key counts from its first line to its last, also on one line, in quotes, joined from pieces, or behind the signs of a comment |
| `secret-name` | A value under a name that says secret: `DB_PASSWORD=`, `"apiKey":`, `client_secret =`, `password: …`, `<secretKey>`, `setToken("…")`, `-e API_KEY=`, `os.environ["…"]`, a name in one field and the value in the next (`name:` and `value:`), a note such as "the password is …" |
| `table-column` | A value in a column headed by such a name: CSV, a Markdown table, a list of cells |
| `url-password`, `url-token` | The password in `scheme://user:password@host`, and a token that stands there alone |
| `auth-header`, `cookie` | What follows `Authorization: Bearer`, `Basic` and the like, and the cookie of a session |
| `command-login` | The password option of about 40 commands, such as `curl -u`, `mysql -p`, `docker login -p`, `sshpass -p` |
| `sql-login` | `IDENTIFIED BY '…'` of MySQL and Oracle. `WITH PASSWORD '…'` of PostgreSQL is found by its name |
| `kube-secret` | The data of a Kubernetes Secret, plain or in base64 |
| `packed-login`, `netrc`, `pgpass` | Logins in Docker's `config.json`, in `.netrc` and in `.pgpass`, also where each word of a `.netrc` stands on a line of its own |
| `host-token` | A token beside the name of a host in a file made for logins, as in Composer's `auth.json`: `"github.com": "…"` |
| `aws-secret` | A secret access key next to its access key id |
| `web-key`, `putty-key` | The private part of a JSON Web Key, and of a key file of PuTTY |
| `password-hash` | The hash of a password (bcrypt, Argon2, crypt). Always only possible |
| `bare-value` | A value with no name beside it, where the place says enough: see below |

Names are read word by word, so `awsSecretAccessKey`, `AWS_SECRET_ACCESS_KEY` and `aws-secret-access-key` are the same. The words for password, key and secret are known in more than 40 languages. Names that only sound alike are left alone: `PASSWORD_MIN_LENGTH`, `TOKEN_URL`, `PUBLIC_KEY`, `RECAPTCHA_SITE_KEY`, `NEXT_PUBLIC_…`, `cache_key`, `monkey`.

Everything is looked for in the text as it is and inside base64, hexadecimal, base32, percent-encoding, backslash escapes, HTML entities, UTF-16, gzip and zlib, two layers deep.

## Numbers of people

Payment cards, bank accounts and identity numbers are not secrets of a program, and many projects are full of them. They are looked for only when you ask for it: with `claimtag scan --personal`, with `CLAIMTAG_PERSONAL=on` in the environment (which reaches the hooks of git and of the AI tools), or with the switch in the popup of the browser extension.

| Rule | What it finds | How it is told from another number |
| --- | --- | --- |
| `card-number` | The number of a payment card, 13 to 19 digits | It begins like the numbers of a card company, has the right length, and its last digit is the right check digit (Luhn). Written in the groups of a card, or after a word such as "card", it is likely; else possible. The numbers that payment services give out for tests are passed over |
| `iban` | An international bank account number | The country, the length that this country uses, and the two check digits |
| `identity-number` | Aadhaar and PAN (India), Social Security number (US) | The form, for Aadhaar also the check digit, and the word for it in front. Without the word it is possible at most |

Other identity numbers, names, addresses and telephone numbers are not looked for. In 81,286 public source files (1.4 GiB) no number was called likely, and 98 were called possible.

## Files that are not plain text

`claimtag scan`, and with it every hook of a version control system, looks at what is in them. Nothing is unpacked to the disk.

| File | What is looked at |
| --- | --- |
| zip and what is built on it (jar, apk, wheel, vsix …), tar, gzip, bzip2 | Every file in it, by the name it has there: `backup.zip!/config/.env:3`. Archives in archives, four deep |
| Word, PowerPoint, OpenDocument | The text, put together: a program cuts a word in pieces where a part of it was typed later. Also comments, links, and what was deleted while changes were tracked |
| Excel, OpenDocument spreadsheets | Each sheet as a table, so that a column called "Password" is read as one. Also formulas, comments, database connections, and texts that no cell shows any more |
| Programs, databases, pictures | The runs of readable characters in them, for the shapes of well-known keys, private keys and addresses with a login. A name beside a value says little there and is not used |
| Text in UTF-16, as PowerShell writes it | Like any other text |

One archive may cost at most 256 MiB unpacked and 20,000 files, because a small file can be made to unpack to a very large one. What was not looked through is named in the report: a limit that was reached, a file with a password, one that is damaged, 7z, rar, xz, zstd, PDF, and Office files of the kind before 2007.

## How a value is judged

- **Passed over:** a variable or a way to one (`$DB_PASS`, `process.env.X`, `config.password`), a reference into a secret manager, a mask, a stand-in (`changeme`, `<your key>`, `xxxx`, `1234567890`, a key of a known format that ends in a row of x), and what is plainly something else: a number, a date, a version, a host, a path, an address without a login, a fingerprint, a picture in base64, the label of a field.
- **Made by a program:** the mix of letters and digits, and for letters alone the order of the letters: `qzxkjvbp` follows no language. This is measured letter pair by letter pair, not by entropy alone, which takes long words for keys.
- **Made by a person:** words with capitals, digits or signs in them, such as `Word84!`.
- **In a real `.env` file, and in others made for logins** (`.npmrc`, `.netrc`, `credentials`, `terraform.tfvars` …) nearly any value under a secret name is likely. A bad password opens the door as well as a good one, so `supersecret` and `password123` are reported there. Only what was plainly never filled in is passed over. An example (`.env.example`) is judged like any other file. The login files of about 40 programs are known by their names, some only together with their folder (`gh/hosts.yml`, `.docker/config.json`).
- **Numbers before the lines** change nothing. AI tools, `cat -n` and `grep -n` put them there, and the lines are judged without them: `     1→DB_PASSWORD=harbor` like the line of the `.env` itself, and a file with a token and nothing else as such a file.
- **What was typed into a shell** (`.bash_history`, `.zsh_history`, the histories of fish and PowerShell) is judged as strictly, command by command: `mysql -pharbor84` holds a password there, whatever it looks like.
- **In a text that shows lines of several files,** such as the output of `grep -r`, `rg` or `tail`, or a diff, each line is judged under the name of the file it is from. `~/.netrc:3:password harbor` in the middle of a search is a password, and the same word from a README is none. A line from a test or an example counts as little as in that file, and so does what `cat`, `head`, `sed -n` or `git show REVISION:FILE` prints when it shows such files only.
- **What was copied out of such a file** is judged as it would be there: two or more lines together that read `NAME=value` with the name in capitals, in a message also one of them in the middle of a sentence, and a file that a tool put into a request with its name (`<file path="secrets.yml">`, a fence with a name above it or in it). In a text that is itself a file with another name, such as a README, that rule does not count: what stands there is mostly an example.
- **With no name beside it** a value is likely when it is all there is and looks made by a program: large and small letters and digits in no order. That is a key pasted by itself, or printed by a command. In a message of up to 1,500 characters it is likely in the middle of a sentence too, unless the word before it says something else ("commit", "id", "public key"). Some values that a program makes are known by their form and left alone: the ids of GitHub, Stripe and Airtable, the address of a coin, a public key of SSH, a folder, words with a hash behind them (`Linux-node-9f86…`). Nothing but hexadecimal digits is at most possible, because commits, digests and ids look like that. Two things settle it for any value: a file named for it (`master.key`, `db_password.txt`, `/run/secrets/…`), and a command that is made to print a secret (`pass show`, `op read`, `kubectl get secret`, `aws secretsmanager get-secret-value`, `openssl rand` and about 30 others). The first line is the secret there, whatever it looks like.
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
| A password of two plain words, `wordword` | 8.2 %, and 40 % more as possible |

Without the last kind of the table that is 22,671 of 22,920, or 98.9 %. In a `.env` file it was all of them. The names of 405 secret settings and 119 other settings of widely used programs are a test of their own: all of the first are found in a `.env` file, and none of the others is taken for one.

Values of letters and digits with no name beside them:

| Length | Alone | In a sentence |
| --- | --- | --- |
| 16 | 93 % | 85 % |
| 24 | 98 % | 95 % |
| 32 | 99.6 % | 97 % |

**These numbers are no promise for your files.** The same person wrote the rules and the texts of the test. They show what kind of thing is missed, and they keep a later change from making it worse.

**False alarms.** In 65,652 different files (875 MiB) of published Go modules, 90 values were likely by their name or place, in 53 files: one file in 1,200. 252 private keys and 156 keys of known shape came on top. Nearly all were what they looked like, keys in tests and in examples of documentation. In 12,978 files (105 MiB) of npm packages there were 16 likely finds in all.

In 74,553 files that are not plain text, or came out of an archive (507 MiB: programs, jars, a browser, a compiler), there were 6 likely finds. Each was a real key or token that somebody had left there or made for a test.

A value with no name beside it was likely in none of these files. To see what a person's message would do, 113,019 paragraphs of documentation (29 MiB) were judged as if each were one: 28 finds, most of them signatures and hashes in examples.

**Speed.** 5 to 7 MB per second on one core of a Ryzen 5 7530U. The time grows with the length of the text and not faster, also for texts made to be slow; a test holds it to that.

## What is not found

- **A secret that looks like nothing.** In a program, a log, a long text or a field of an answer, random text with no telling name beside it is left alone, because hashes, ids and pieces of data look the same. A password that is a plain word is at most possible outside files made for logins and the lines copied from them.
- **A key put together by a program** from pieces under names that say nothing, or turned around, or shifted.
- **A picture, a scan of a page, sound.** Nothing is read in them.
- **What is encrypted or in a format that is not opened,** as named above. An original the vault knows is still looked for in the bytes of such a file as they are. In the packed pages of a PDF that finds nothing.
- **In a program or a database: a password without a shape of its own.** `DB_PASSWORD` and its value are two scraps there like any others.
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
- A file or a folder: a line in `.claimtagignore` at the top of the project, one glob per line, a name ending in `/` for a folder. The report names what was set aside. For AI tools the list does not count in a file made for logins, such as `.env`: it may have come with a project that you cloned, and what you write into your `.env` afterwards is yours. An AI tool cannot add names to the list. `claimtag doctor` shows what is on it.
- Both speak only for guesses. An original the vault knows is reported all the same.

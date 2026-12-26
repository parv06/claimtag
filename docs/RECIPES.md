# Bringing secrets in from another secret store

claimtag does not replace a password manager or a team's secret store. If your secrets live in one already, leave them there and let it hand each value to claimtag once. After that your project files hold masks, and the other store stays the place where the originals are kept and changed.

Two commands take a value from another program:

- `claimtag add NAME` reads one value from standard input when that is not a terminal. One line end at the end of the value is dropped.
- `claimtag import -` reads `NAME=value` lines, the format of a `.env` file. It shows what it would store and stores nothing until it is run with `--yes`. It then prints each name with its mask, never a value.

In both, the value travels through a pipe. It is in no file, no environment variable and no command line.

Run the lines below yourself, in your own terminal, with the vault unlocked (`claimtag unlock`). The left half of each line prints an original, so these are not lines to let an AI tool run for you.

## 1Password

One value, by its reference:

    op read "op://app-prod/db/password" | claimtag add DB_PASSWORD

Several at once, from a template. The template holds only references, which are not secrets, so it can live in the repository:

    # secrets.tpl
    STRIPE_KEY={{ op://app-prod/stripe/secret-key }}
    DB_PASSWORD={{ op://app-prod/db/password }}

    op inject -i secrets.tpl | claimtag import - --yes

## Doppler

    doppler secrets get STRIPE_KEY --plain | claimtag add STRIPE_KEY
    doppler secrets download --no-file --format env | claimtag import - --yes

## Infisical

    infisical secrets-manager secrets export --format=dotenv | claimtag import - --yes

Infisical renamed this command; versions before the change call it `infisical export`. Use the form that `--help` of your version shows.

## SOPS

A whole encrypted `.env` file, and one value out of an encrypted YAML file:

    sops decrypt secrets.enc.env | claimtag import - --yes
    sops decrypt --extract '["stripe"]["key"]' secrets.enc.yaml | claimtag add STRIPE_KEY

## pass

    pass show stripe/secret-key | head -n 1 | claimtag add STRIPE_KEY

`pass show` prints the whole entry. Its own commands treat the first line as the password, and `head -n 1` takes that line.

## Any other tool

Anything that prints one value, or `NAME=value` lines, to standard output works the same way. If it can only write a file, write the file, run `claimtag import FILE`, which puts masks into it, and check that no copy of the file is left elsewhere.

## Afterwards

- `claimtag list` shows the names and their masks.
- Put each mask where its value stood, for example in `.env`. `claimtag import -` prints them for that.
- `claimtag import -` leaves out values that do not look like secrets (a region, a port). `--all` stores those too, and `--name A,B` picks by name.
- A value that two programs would read in two ways (a `#` outside of quotes, for example) is refused with the reason. Add that one alone with `claimtag add NAME`.
- When a value changes in the other store: `claimtag remove NAME`, then add it again. It gets a new mask, which goes into your files in place of the old one.

## What was checked

The command forms of the other tools were read on each tool's own page on 26 December 2026; for Infisical from a summary of a long page. None of these tools was installed during the build, so no line above was run as a whole. claimtag's side is covered by its own tests: `add` reading a value from a pipe, and `import -` with and without `--yes`.

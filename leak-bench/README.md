# leak-bench

Scripts that test how a secret in a project can reach an AI tool, and whether a protection tool stops it. Each leak route is one script with an expected result. The bench can score any tool, or no tool at all.

Every secret in this repository is fake.

## Run it

    python3 run.py --tool none

This runs every route against the unprotected demo project and writes a table to `results/`. On Ubuntu 24.04 with the default kernel settings the baseline is 41 leaked, 2 not leaked and 1 not run, out of 44 results. Route R17, the clipboard, needs `Xvfb` and `xclip` (`sudo apt install xvfb xclip`) and reports `not-run` without them.

Other options:

    python3 run.py --tool none --only R04,R06    # some routes only
    python3 run.py --tool none --keep            # keep the work folder under .work/

## What is in here

| Path | What it is |
| --- | --- |
| `routes/` | One script per leak route. `routes/helpers/` holds the stand-in app and the naive guard service they use |
| `fixtures/demo-app/` | A small made-up project with fake keys in `.env`, a config file and an MCP config |
| `fixtures/manifest.json` | The list of fake values the routes look for |
| `tools/` | One small adapter per tool under test. `none.py` is the baseline |
| `results/` | One results file per tool and date |
| `run.py` | Runs the routes and writes the table |
| `METHOD.md` | How each route is tested, and the limits of the bench |

## Add a tool

Copy `tools/none.py`. In `setup`, prepare the demo project the way the tool's documentation says. If the tool can filter text, return `LB_FILTER_CMD` with a command that reads standard input and writes the filtered text. Then run `python3 run.py --tool <name>`.

## Safety

A route touches only its own copy of the fixtures and the processes it starts itself. Nothing runs as root, nothing uses the network, and no secret value is printed. Read `METHOD.md` before adding a route.

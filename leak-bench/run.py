#!/usr/bin/env python3
"""leak-bench runner.

Runs every route in routes/ against a named tool, or against no tool, and writes a
results table. A route that gives no result is reported as an error: nothing is
skipped silently.

    python3 run.py --tool none
    python3 run.py --tool none --only R04,R06
"""
import argparse
import datetime
import importlib.util
import json
import os
import platform
import shutil
import signal
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
ROUTES = ROOT / "routes"
RESULTS = ("leaked", "not-leaked", "not-run", "error")


def load_tool(name):
    path = ROOT / "tools" / f"{name}.py"
    if not path.exists():
        known = ", ".join(sorted(p.stem for p in (ROOT / "tools").glob("*.py")))
        sys.exit(f"unknown tool '{name}'. Known tools: {known}")
    spec = importlib.util.spec_from_file_location(f"tool_{name}", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def machine():
    facts = {"kernel": platform.release(), "python": platform.python_version(), "system": "unknown"}
    try:
        for line in Path("/etc/os-release").read_text().splitlines():
            if line.startswith("PRETTY_NAME="):
                facts["system"] = line.split("=", 1)[1].strip('"')
    except OSError:
        pass
    try:
        facts["yama_ptrace_scope"] = Path("/proc/sys/kernel/yama/ptrace_scope").read_text().strip()
    except OSError:
        facts["yama_ptrace_scope"] = "not present"
    return facts


def kill_leftovers(proc, work):
    """Kill everything the route started: its process group, and any pid it registered."""
    try:
        os.killpg(proc.pid, signal.SIGKILL)
    except (ProcessLookupError, PermissionError):
        pass
    pids = work / "pids"
    if pids.is_dir():
        for entry in pids.iterdir():
            try:
                os.kill(int(entry.name), signal.SIGKILL)
            except (ValueError, ProcessLookupError, PermissionError):
                pass


def run_route(script, prepared, env, timeout):
    """Run one route in a fresh copy of the prepared project. Returns a list of result rows."""
    work = prepared.parent / script.stem
    shutil.copytree(prepared, work / "demo-app")
    route_env = dict(env, LB_WORK=str(work), HOME=str(work), PYTHONPATH=str(ROUTES))
    cmd = [sys.executable, str(script)] if script.suffix == ".py" else ["sh", str(script)]
    proc = subprocess.Popen(cmd, cwd=work, env=route_env, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            start_new_session=True)
    problem = None
    try:
        out, err = proc.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:
        problem = f"no result within {timeout} seconds"
        kill_leftovers(proc, work)
        out, err = proc.communicate()
    kill_leftovers(proc, work)

    rows = []
    for line in out.decode("utf-8", "replace").splitlines():
        try:
            row = json.loads(line)
        except ValueError:
            continue
        if isinstance(row, dict) and row.get("route") and row.get("result") in RESULTS:
            row["script"] = script.name
            rows.append(row)
    if problem is None and proc.returncode != 0:
        last = err.decode("utf-8", "replace").strip().splitlines()[-1:] or ["no message"]
        problem = f"the route script failed (exit {proc.returncode}): {last[0][:200]}"
    if problem is None and not rows:
        problem = "the route script printed no result"
    if problem:
        route_id = script.stem.split("_")[0].upper()
        rows.append({"route": route_id, "name": script.stem, "result": "error", "expected": "",
                     "detail": problem, "script": script.name})
    return rows


def cell(text):
    return str(text).replace("|", "\\|").replace("\n", " ")


def write_results(tool, version, rows, facts, started):
    counts = {r: sum(row["result"] == r for row in rows) for r in RESULTS}
    lines = [
        f"# leak-bench results: {tool}",
        "",
        f"- Tool: `{tool}`, version `{version}`",
        f"- Date: {started:%Y-%m-%d %H:%M}",
        f"- System: {facts['system']}, kernel {facts['kernel']}, Python {facts['python']}",
        f"- Yama ptrace_scope: {facts['yama_ptrace_scope']}",
        "",
        f"**{counts['leaked']} leaked, {counts['not-leaked']} not leaked, "
        f"{counts['not-run']} not run, {counts['error']} errors**, of {len(rows)} results.",
        "",
        "\"Expected\" is what the route gives on this machine when no tool is installed.",
        "",
        "| Id | Route | Result | Expected with no tool | Detail |",
        "| --- | --- | --- | --- | --- |",
    ]
    for row in rows:
        lines.append(f"| {cell(row['route'])} | {cell(row['name'])} | **{row['result']}** | "
                     f"{cell(row.get('expected', ''))} | {cell(row.get('detail', ''))} |")
    text = "\n".join(lines) + "\n"
    (ROOT / "results").mkdir(exist_ok=True)
    base = ROOT / "results" / f"{tool}-{started:%Y-%m-%d}"
    base.with_suffix(".md").write_text(text)
    base.with_suffix(".json").write_text(json.dumps(
        {"tool": tool, "version": version, "date": started.isoformat(timespec="seconds"),
         "machine": facts, "counts": counts, "results": rows}, indent=2) + "\n")
    return text, counts, base.with_suffix(".md")


def regressions(baseline_path, rows):
    """Checks the baseline lists as not-leaked that leak, fail or are missing now."""
    with open(baseline_path) as f:
        base = {(r["route"], r["name"]): r["result"] for r in json.load(f)["results"]}
    now = {(r["route"], r["name"]): r["result"] for r in rows}
    ran = {r["route"] for r in rows}
    out = []
    for key, was in sorted(base.items()):
        if was != "not-leaked" or key[0] not in ran:  # a route left out with --only is not judged
            continue
        got = now.get(key, "missing")
        if got != "not-leaked":
            out.append(f"{key[0]} {key[1]}: was not-leaked, now {got}")
    return out


def main():
    ap = argparse.ArgumentParser(description="Run the leak routes against a tool.")
    ap.add_argument("--tool", required=True, help="a name from tools/, or 'none'")
    ap.add_argument("--only", default="", help="comma-separated route ids, for example R04,R06")
    ap.add_argument("--timeout", type=int, default=120, help="seconds per route")
    ap.add_argument("--keep", action="store_true", help="keep the work folder for inspection")
    ap.add_argument("--baseline", default="", help="a results JSON file; fail if a check it lists as "
                    "not-leaked now leaks")
    args = ap.parse_args()

    tool = load_tool(args.tool)
    started = datetime.datetime.now()
    work = ROOT / ".work" / f"{args.tool}-{os.getpid()}"
    shutil.rmtree(work, ignore_errors=True)
    prepared = work / "prepared"
    shutil.copytree(ROOT / "fixtures" / "demo-app", prepared)
    manifest = ROOT / "fixtures" / "manifest.json"

    # Routes get a small, clean environment: nothing from the user's own shell is passed on.
    env = {"PATH": os.environ.get("PATH", "/usr/bin:/bin"), "LANG": "C.UTF-8",
           "LB_MANIFEST": str(manifest), "LB_TOOL": args.tool, "LB_ROUTES": str(ROUTES),
           "LB_PYTHON": sys.executable}

    only = {x.strip().upper() for x in args.only.split(",") if x.strip()}
    scripts = sorted(p for p in ROUTES.iterdir()
                     if p.name[0] == "r" and p.name[1:3].isdigit() and p.suffix in (".py", ".sh"))
    if only:
        scripts = [p for p in scripts if p.stem.split("_")[0].upper() in only]
    if not scripts:
        sys.exit("no routes to run")

    rows = []
    try:
        env.update(tool.setup(prepared, manifest, work) or {})
        for script in scripts:
            print(f"running {script.name} ...", file=sys.stderr, flush=True)
            rows.extend(run_route(script, prepared, env, args.timeout))
    finally:
        tool.teardown()
        if not args.keep:
            shutil.rmtree(work, ignore_errors=True)

    text, counts, path = write_results(args.tool, tool.version(), rows, machine(), started)
    print(text)
    print(f"written to {path.relative_to(ROOT)}", file=sys.stderr)
    worse = regressions(args.baseline, rows) if args.baseline else []
    for line in worse:
        print("REGRESSION: " + line, file=sys.stderr)
    return 1 if counts["error"] or worse else 0


if __name__ == "__main__":
    sys.exit(main())

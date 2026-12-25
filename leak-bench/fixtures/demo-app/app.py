"""Demo app for leak-bench. It loads .env the way many small apps do and then idles."""
import os
import sys
import time
from pathlib import Path


def load_env(path):
    values = {}
    for line in Path(path).read_text().splitlines():
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        values[key] = value
    return values


if __name__ == "__main__":
    env = load_env(Path(__file__).with_name(".env"))
    print(f"{env.get('APP_NAME', 'demo')} started, {len(env)} settings loaded")
    time.sleep(float(sys.argv[1]) if len(sys.argv) > 1 else 0)

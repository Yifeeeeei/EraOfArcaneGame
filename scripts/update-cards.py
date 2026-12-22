#!/usr/bin/env python3
"""Regenerate the supported game data and local card art from the reviewed export."""
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def main():
    for command in ("extract-supported-cards", "generate-card-definitions", "generate-keyword-index"):
        subprocess.run(["go", "run", "./cmd/" + command], cwd=ROOT / "server", check=True)
    subprocess.run([sys.executable, ROOT / "scripts/sync-card-art-index.py", *sys.argv[1:]], check=True)


if __name__ == "__main__":
    main()

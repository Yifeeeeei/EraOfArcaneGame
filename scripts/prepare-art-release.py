"""Stage a pinned, validated set of originals and previews for static hosting."""
import argparse
import concurrent.futures
import json
import re
import subprocess
import time
from pathlib import Path, PurePosixPath
from urllib.parse import quote
from urllib.request import urlopen

from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
STAGE = ROOT / "agent-data/art-release"
REPO = "https://github.com/Yifeeeeei/ArcaneImages.git"


def resolve(ref):
    if re.fullmatch("[0-9a-f]{40}", ref):
        return ref
    result = subprocess.check_output(
        ["git", "ls-remote", "--exit-code", REPO, "refs/heads/" + ref], text=True
    ).strip().splitlines()
    if len(result) != 1 or result[0].split("\t")[1] != "refs/heads/" + ref:
        raise ValueError("Expected one exact branch")
    return result[0].split("\t")[0]


def fetch(url):
    for attempt in range(4):
        try:
            with urlopen(url, timeout=45) as response:
                return response.read()
        except OSError:
            if attempt == 3:
                raise
            time.sleep(2 ** attempt)


def build_image(job):
    source, target, preview, kind = job
    target.parent.mkdir(parents=True, exist_ok=True)
    preview.parent.mkdir(parents=True, exist_ok=True)
    if not target.exists():
        data = source.read_bytes() if isinstance(source, Path) else fetch(source)
        temp = target.with_suffix(".part")
        temp.write_bytes(data)
        with Image.open(temp) as image:
            image.verify()
        temp.replace(target)
    with Image.open(target) as image:
        image.load()
        if not preview.exists():
            limit = 480 if kind == "drawings" else 640
            image.thumbnail((limit, limit), Image.Resampling.LANCZOS)
            temp = preview.with_suffix(".part")
            image.save(temp, "WEBP", quality=74 if kind == "drawings" else 80)
            temp.replace(preview)
    with Image.open(preview) as image:
        image.load()
        if image.format != "WEBP":
            raise ValueError(preview)
    return target.stat().st_size + preview.stat().st_size


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("ref", help="ArcaneImages branch or full commit SHA")
    parser.add_argument("--checkout", type=Path, help="Optional clean local checkout at this commit")
    parser.add_argument("--base", default="/cards/", help="Public root, e.g. https://assets.example.com/cards/")
    args = parser.parse_args()
    if args.base != "/cards/" and not re.fullmatch(r"https://[a-zA-Z0-9.-]+/cards/", args.base):
        parser.error("Expected /cards/ or an HTTPS URL ending in /")
    sha = resolve(args.ref)
    source = f"https://raw.githubusercontent.com/Yifeeeeei/ArcaneImages/{sha}/"
    if args.checkout:
        git = ["git", "-C", str(args.checkout)]
        if subprocess.check_output(git + ["rev-parse", "HEAD"], text=True).strip() != sha:
            raise ValueError("Checkout does not match requested commit")
        if subprocess.check_output(git + ["status", "--porcelain", "--untracked-files=no"]):
            raise ValueError("Checkout has local changes")
        manifest = json.loads((args.checkout / "drawings/index.json").read_bytes())
    else:
        manifest = json.loads(fetch(source + "drawings/index.json"))
    index = (ROOT / "web/assets/card-art-index.js").read_text(encoding="utf-8")
    art = json.JSONDecoder().raw_decode(index.split("window.ArcaneArtworkIndex = Object.freeze(", 1)[1])[0]
    cards = json.loads((ROOT / "data/supported_card_infos.json").read_bytes())
    dest = STAGE / "cards" / sha
    jobs = []
    for card in cards:
        number = card["number"]
        if art[number] != manifest["images"][number]:
            raise ValueError(f"Index mismatch for {number}. Review focal points and regenerate the index.")
        for kind, name in (("drawings", art[number]), ("output", card["output_path"].replace("\\", "/"))):
            path = PurePosixPath(name)
            if path.parts[0] != kind or ".." in path.parts or path.stem != number or not re.fullmatch(r"\d{7}", number):
                raise ValueError(name)
            original = args.checkout / path if args.checkout else source + quote(name)
            jobs.append((original, dest / path, dest / "previews" / kind / (number + ".webp"), kind))
    print(f"Preparing {sha}: {len(jobs)} images", flush=True)
    size = 0
    with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
        for count, length in enumerate(pool.map(build_image, jobs), 1):
            size += length
            if count % 100 == 0:
                print(f"{count}/{len(jobs)}", flush=True)
    config = STAGE / "assets/art-release.js"
    config.parent.mkdir(parents=True, exist_ok=True)
    temp = config.with_suffix(".tmp")
    temp.write_text("window.ArcaneArtBase = " + json.dumps(args.base + sha + "/") + ";\n", encoding="utf-8")
    temp.replace(config)
    print(f"Verified {len(jobs)} originals and previews, {size} bytes. Configuration: {config}")


if __name__ == "__main__":
    main()

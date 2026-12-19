"""Download the reviewed CC0 sources into this local review folder."""

from concurrent.futures import ThreadPoolExecutor
from html import unescape
import json
from pathlib import Path
import re
from urllib.request import Request, urlopen
from zipfile import BadZipFile, ZipFile

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "source"
CC0 = "https://creativecommons.org/publicdomain/zero/1.0/"
FREESOUND = {
    "fire": ("wjl", 267887, "Short-Fireball-Woosh.flac"),
    "water": ("qubodup", 737234, "Water Splash"),
    "wind": ("phuonglamb", 738085, "WindGust"),
    "stone": ("Sheyvan", 569497, "Stone Impact Rubble Debris 1"),
    "chime": ("Psykoosiossi", 398661, "Chime.wav"),
    "drone": ("nomiqbomi", 579264, "Dark Drone 7"),
    "magic": ("qubodup", 442774, "Magic Spell"),
    "choir": ("Breviceps", 444491, "Short Choir"),
    "sword": ("fielastro", 423935, "Draw sword#1.wav"),
    "flip": ("Splashdust", 84322, "flipCard.wav"),
    "wood": ("Breviceps", 449955, "Wooden Thud (Mono)"),
    "metal": ("dslrguide", 321481, "Metal Hit Clang"),
}
OPEN_GAME_ART = {
    "playing-card-sounds": ("BMacZero / Brian MacIntosh", {
        "shuffle": "shuffle.wav",
        "deal": "contact1.wav",
        "place": "contact2.wav",
        "cut": "cut.wav",
    }),
    "electricity-game-sound-pack": ("faxcorp", {
        "electric": "crackleelectricityloop.wav",
    }),
}


def get(url):
    with urlopen(Request(url, headers={"User-Agent": "Mozilla/5.0"}), timeout=25) as response:
        return response.read()


def page(url):
    html = unescape(get(url).decode("utf-8"))
    if "creativecommons.org/publicdomain/zero/1.0" not in html:
        raise ValueError(f"CC0 marker missing at {url}")
    return html


def write(key, name, author, url, download, kind):
    (SOURCE / name).write_bytes(get(download))
    return key, dict(file=name, author=author, url=url, download=download, license=CC0, kind=kind)


def freesound(item):
    key, (author, ident, title) = item
    url = f"https://freesound.org/people/{author}/sounds/{ident}/"
    html = page(url)
    preview = re.search(rf"https://cdn\.freesound\.org/previews/\d+/{ident}_\d+-hq\.mp3", html)
    if not preview:
        raise ValueError(f"HQ preview missing at {url}")
    key, entry = write(key, f"{key}.mp3", author, url, preview[0], "Freesound HQ preview")
    return {key: dict(entry, title=title)}


def open_game_art(item):
    slug, (author, files) = item
    url = f"https://opengameart.org/content/{slug}"
    html = page(url)
    entries = {}
    for key, title in files.items():
        location = f"https://opengameart.org/sites/default/files/{title}"
        if location not in html:
            raise ValueError(f"{title} missing at {url}")
        key, entry = write(key, f"{key}.wav", author, url, location, "original WAV")
        entries[key] = dict(entry, title=title)
    return entries


def kenney():
    url = "https://opengameart.org/content/50-rpg-sound-effects"
    html = page(url)
    download = "https://opengameart.org/sites/default/files/RPGsounds_Kenney.zip"
    if download not in html:
        raise ValueError(f"Author's archive missing at {url}")
    key, entry = write("rpg-audio", "kenney-rpg-audio.zip", "Kenney", url, download, "original archive")
    with ZipFile(SOURCE / entry["file"]) as archive:
        entry["tracks"] = [name for name in archive.namelist() if name.lower().endswith(".ogg") and not name.startswith("__MACOSX")]
    return {key: dict(entry, title="50 RPG sound effects")}


def main():
    SOURCE.mkdir(exist_ok=True)
    index = SOURCE / "sources.json"
    entries = json.loads(index.read_text(encoding="utf-8")) if index.exists() else {}
    def missing(key):
        return key not in entries or not (SOURCE / entries[key]["file"]).is_file()

    failures = []
    with ThreadPoolExecutor(max_workers=6) as pool:
        pending = [
            *(pool.submit(freesound, item) for item in FREESOUND.items() if missing(item[0])),
            *(pool.submit(open_game_art, item) for item in OPEN_GAME_ART.items()
              if any(missing(key) for key in item[1][1])),
        ]
        if missing("rpg-audio"):
            pending.append(pool.submit(kenney))
        for task in pending:
            try:
                entries.update(task.result())
            except (OSError, ValueError, KeyError, BadZipFile) as err:
                failures.append(str(err))
    index.write_text(json.dumps(entries, indent=2), encoding="utf-8")
    if failures:
        raise SystemExit("Incomplete source cache. Check the original pages before retrying.\n" + "\n".join(failures))
    print(f"Source cache contains {len(entries)} recordings: {', '.join(entries)}")


if __name__ == "__main__":
    main()

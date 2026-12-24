"""Apply one verified image and record the actual running versions."""
import argparse
import datetime
import hashlib
import json
import os
import re
import subprocess
import time
import urllib.request
from pathlib import Path

BUNDLE = Path(__file__).resolve().parent


def run(*args, data=None):
    return subprocess.check_output(args, input=data, text=True).strip()


def current(compose, service):
    container = run(*compose, "ps", "-q", service)
    if not container:
        raise RuntimeError(f"{service} is not running")
    image = run("docker", "inspect", "--format", "{{.Image}}", container)
    label = run("docker", "inspect", "--format",
                '{{index .Config.Labels "org.opencontainers.image.version"}}', container)
    revision = run("docker", "inspect", "--format",
                   '{{index .Config.Labels "org.opencontainers.image.revision"}}', container)
    reference = run("docker", "inspect", "--format", "{{.Config.Image}}", container)
    return {"container": container, "image": image, "reference": reference, "version": label or None,
            "revision": revision or None}


def snapshot(compose, origin):
    with urllib.request.urlopen(origin + "/assets/art-release.js", timeout=8) as response:
        art = response.read().decode()
    match = re.search(r"/cards/([a-f0-9]{40})/", art)
    return {"api": current(compose, "api"), "web": current(compose, "web"),
            "cards": match.group(1) if match else None}


def healthy(origin):
    for _ in range(30):
        try:
            with urllib.request.urlopen(origin + "/healthz", timeout=4) as response:
                if response.read() == b"ok":
                    return
        except OSError:
            pass
        time.sleep(1)
    raise RuntimeError("Health check failed")


def deploy(args, log_dir):
    manifest = json.loads((BUNDLE / "release.json").read_text(encoding="utf-8"))
    service = manifest["service"]
    version = manifest["version"]
    if service not in ("api", "web") or not re.fullmatch(service + r"-v\d+\.\d+\.\d+", version):
        raise ValueError("Invalid service or version")
    tag = f"eraofarcane-{service}:{version}"
    if manifest["image"] != tag:
        raise ValueError("Unexpected image tag")
    archive = BUNDLE / "images.tar"
    with archive.open("rb") as stream:
        if hashlib.file_digest(stream, "sha256").hexdigest() != manifest["artifact_sha256"]:
            raise ValueError("Archive checksum mismatch")
    if args.local:
        compose = ["docker", "compose", "-f", "compose.yaml"]
        origin = "http://localhost:8080"
    else:
        compose = ["docker", "compose", "-f", "compose.aws.yaml", "-f", "compose.ip.yaml"]
        domain = next(row.split("=", 1)[1].strip() for row in Path(".env").read_text().splitlines()
                      if row.startswith("GAME_DOMAIN="))
        origin = "https://" + domain
    before = snapshot(compose, origin)
    if args.check:
        print(json.dumps({"target": manifest, "running": before}, indent=2))
        return
    if before[service]["version"] == version:
        if before[service]["image"] != manifest["id"]:
            raise ValueError("Version already deployed with a different image")
        print(f"{version} already running")
        return
    run("docker", "load", "-i", str(archive))
    image = run("docker", "image", "inspect", "--format", "{{.Id}}", tag)
    if image != manifest["id"]:
        raise ValueError("Image does not match manifest")
    def replace(image_id, reference):
        if args.local:
            override = json.dumps({"services": {service: {"image": reference}}})
            run(*compose, "-f", "-", "up", "-d", "--no-deps", "--no-build", service, data=override)
        else:
            run("docker", "tag", image_id, f"eraofarcane-{service}:release")
            run(*compose, "up", "-d", "--no-deps", "--no-build", service)
        healthy(origin)

    try:
        replace(image, tag)
        after = snapshot(compose, origin)
        other = "web" if service == "api" else "api"
        if (after[service]["image"] != image or after[service]["version"] != version
                or after[other] != before[other] or after["cards"] != before["cards"]):
            raise RuntimeError("Unexpected deployment state")
    except Exception:
        print("Restoring previous image", flush=True)
        replace(before[service]["image"], before[service]["reference"])
        if current(compose, service)["image"] != before[service]["image"]:
            raise RuntimeError("Rollback did not restore previous image")
        raise
    record = {"utc": datetime.datetime.now(datetime.timezone.utc).isoformat(), "change": manifest,
              "before": before, "running": after, "desktop_release": args.desktop_version}
    with (log_dir / "release-history.jsonl").open("a", encoding="utf-8") as output:
        output.write(json.dumps(record) + "\n")
    print(json.dumps(record, indent=2))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--local", action="store_true", help="Use the local Compose stack")
    parser.add_argument("--check", action="store_true", help="Verify the bundle and show current state only")
    parser.add_argument("--desktop-version", help="Published desktop version verified against this release")
    args = parser.parse_args()
    log_dir = Path("agent-data") if args.local else Path(".")
    with (log_dir / ".release.lock").open("a") as lock:
        if os.name == "nt":
            import msvcrt
            msvcrt.locking(lock.fileno(), msvcrt.LK_NBLCK, 1)
        else:
            import fcntl
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        deploy(args, log_dir)

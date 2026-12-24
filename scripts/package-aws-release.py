"""Build independent deployment bundles without changing the live services."""
import argparse
import hashlib
import json
import re
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ART = ROOT / "agent-data/art-release"
BUNDLE = ROOT / "agent-data/aws-release"


def run(*args):
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def stage_art(cdn, target):
    if not cdn or not re.fullmatch(r"https://[a-zA-Z0-9.-]+", cdn.rstrip("/")):
        raise ValueError("Expected an HTTPS CloudFront origin")
    config = (ART / "assets/art-release.js").read_text(encoding="utf-8")
    sha = re.search(r"/cards/([a-f0-9]{40})/", config).group(1)
    cards = json.loads((ROOT / "data/supported_card_infos.json").read_bytes())
    prefix = ART / "cards" / sha
    files = [p for p in prefix.rglob("*") if p.is_file()]
    if len(files) != len(cards) * 4 or any(p.suffix == ".part" for p in files):
        raise ValueError("Incomplete card release")
    assets = target / "assets"
    assets.mkdir(parents=True, exist_ok=True)
    (assets / "art-release.js").write_text(
        "window.ArcaneArtBase = " + json.dumps(f"{cdn.rstrip('/')}/cards/{sha}/") + ";\n", encoding="utf-8"
    )
    print(f'aws s3 sync "{prefix}" s3://YOUR_BUCKET/cards/{sha}/ --cache-control "public,max-age=31536000,immutable"')
    return sha


def build(service, version, revision):
    directory = {"api": "server", "web": "web"}[service]
    tag = f"eraofarcane-{service}:{version}"
    subprocess.run(["docker", "build", "--platform", "linux/amd64", "-t", tag,
                    "--label", f"org.opencontainers.image.version={version}",
                    "--label", f"org.opencontainers.image.revision={revision}", directory], cwd=ROOT, check=True)
    return {"version": version, "image": tag, "id": run("docker", "image", "inspect", "--format", "{{.Id}}", tag)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cdn", nargs="?", help="CloudFront origin for initial deployment or card updates")
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--api-only", action="store_true")
    modes.add_argument("--web-only", action="store_true")
    modes.add_argument("--config-only", action="store_true")
    parser.add_argument("--version", help="Component version, e.g. api-v1.0.1 or web-v1.0.1")
    args = parser.parse_args()
    service = "api" if args.api_only else "web" if args.web_only else None
    if service and args.cdn:
        parser.error("Component releases keep the active card configuration. Use --config-only separately.")
    if service and not re.fullmatch(service + r"-v\d+\.\d+\.\d+", args.version or ""):
        parser.error(f"Provide --version {service}-vMAJOR.MINOR.PATCH")
    if not service and args.version:
        parser.error("--version applies to single-component releases")
    if not service and not args.cdn:
        parser.error("Provide a CDN origin for initial setup or --config-only")
    target = BUNDLE / args.version if service else BUNDLE
    target.mkdir(parents=True, exist_ok=True)
    if args.config_only:
        stage_art(args.cdn, target)
        print(f"Updated {target / 'assets/art-release.js'}")
        return
    revision = run("git", "rev-parse", "HEAD")
    sources = {"api": ["server"], "web": ["web"], None: ["server", "web"]}[service]
    if run("git", "status", "--porcelain", "--", *sources):
        revision += "-dirty"
    components = {}
    if service:
        components[service] = build(service, args.version, revision)
    else:
        stage_art(args.cdn, target)
        for name in ("compose.aws.yaml", "Caddyfile", ".env.example", "compose.ip.yaml",
                     "Caddyfile.ip", "arcane-renew.service", "arcane-renew.timer"):
            shutil.copyfile(ROOT / "deploy" / name, target / name)
        for name in ("api", "web"):
            components[name] = build(name, "release", revision)
    archive = target / "images.tar"
    subprocess.run(["docker", "save", "-o", str(archive), *(c["image"] for c in components.values())], check=True)
    if service:
        shutil.copyfile(ROOT / "deploy/apply-release.py", target / "apply-release.py")
        with archive.open("rb") as stream:
            checksum = hashlib.file_digest(stream, "sha256").hexdigest()
        manifest = {"revision": revision, "service": service, "artifact_sha256": checksum, **components[service]}
        (target / "release.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
    print(f"Prepared {target}")


if __name__ == "__main__":
    main()

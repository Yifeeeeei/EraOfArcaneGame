"""Prepare the Lightsail deployment and print the separate S3 upload command."""
import argparse
import json
import re
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ART = ROOT / "agent-data/art-release"
BUNDLE = ROOT / "agent-data/aws-release"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cdn", help="CloudFront origin, e.g. https://d123example.cloudfront.net")
    parser.add_argument("--config-only", action="store_true", help="Update the CDN URL without rebuilding images")
    args = parser.parse_args()
    cdn = args.cdn.rstrip("/")
    if not re.fullmatch(r"https://[a-zA-Z0-9.-]+", cdn):
        parser.error("Expected an HTTPS origin without a path")
    config = (ART / "assets/art-release.js").read_text(encoding="utf-8")
    sha = re.search(r"/cards/([a-f0-9]{40})/", config).group(1)
    cards = json.loads((ROOT / "data/supported_card_infos.json").read_bytes())
    prefix = ART / "cards" / sha
    files = [p for p in prefix.rglob("*") if p.is_file()]
    if len(files) != len(cards) * 4 or any(p.suffix == ".part" for p in files):
        raise ValueError("Incomplete card release")
    assets = BUNDLE / "assets"
    assets.mkdir(parents=True, exist_ok=True)
    (assets / "art-release.js").write_text(
        "window.ArcaneArtBase = " + json.dumps(f"{cdn}/cards/{sha}/") + ";\n", encoding="utf-8"
    )
    for name in ("compose.aws.yaml", "Caddyfile", ".env.example", "compose.ip.yaml",
                 "Caddyfile.ip", "arcane-renew.service", "arcane-renew.timer"):
        shutil.copyfile(ROOT / "deploy" / name, BUNDLE / name)
    if not args.config_only:
        images = []
        for service, directory in (("api", "server"), ("web", "web")):
            tag = f"eraofarcane-{service}:release"
            subprocess.run(["docker", "build", "--platform", "linux/amd64", "-t", tag, directory], cwd=ROOT, check=True)
            images.append(tag)
        subprocess.run(["docker", "save", "-o", str(BUNDLE / "images.tar"), *images], check=True)
    print(f"Prepared {BUNDLE}")
    print(f'aws s3 sync "{prefix}" s3://YOUR_BUCKET/cards/{sha}/ --cache-control "public,max-age=31536000,immutable"')


if __name__ == "__main__":
    main()

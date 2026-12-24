"""Build a Mac-compatible ZIP from the packager's POSIX tar stream."""
import argparse
import plistlib
import stat
import struct
import tarfile
import zipfile
from pathlib import Path, PurePosixPath

parser = argparse.ArgumentParser()
parser.add_argument("source", type=Path)
parser.add_argument("output", type=Path)
args = parser.parse_args()
prefix = "EraOfArcane.app/Contents/"
with tarfile.open(args.source) as tar, zipfile.ZipFile(args.output, "w", zipfile.ZIP_DEFLATED, compresslevel=5) as out:
    for item in tar:
        info = zipfile.ZipInfo(item.name + ("/" if item.isdir() else ""))
        info.create_system = 3
        if item.issym():
            mode, data = stat.S_IFLNK, item.linkname.encode()
        elif item.isdir():
            mode, data = stat.S_IFDIR, b""
        elif item.isfile():
            mode, data = stat.S_IFREG, tar.extractfile(item).read()
        else:
            raise ValueError(item.name)
        info.external_attr = (mode | item.mode) << 16
        out.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=5)

with zipfile.ZipFile(args.output) as out:
    assert out.testzip() is None
    files = {i.filename.rstrip("/") for i in out.infolist()}
    links = {i.filename:out.read(i).decode() for i in out.infolist() if stat.S_ISLNK(i.external_attr >> 16)}
    def resolve(name):
        for _ in range(16):
            resolved = PurePosixPath()
            parts = PurePosixPath(name).parts
            for index, part in enumerate(parts):
                resolved /= part
                if str(resolved) in links:
                    name = resolved.parent / links[str(resolved)] / PurePosixPath(*parts[index+1:])
                    break
            else:
                return str(resolved)
        raise ValueError("Cyclic link")
    for item in out.infolist():
        if stat.S_ISLNK(item.external_attr >> 16):
            dest = resolve(item.filename)
            assert dest in files, dest
        if item.filename.endswith("/Contents/Info.plist"):
            plist = plistlib.loads(out.read(item))
            binary = str(PurePosixPath(item.filename).parent / "MacOS" / plist["CFBundleExecutable"])
            assert out.getinfo(binary).external_attr >> 16 & 0o111
            magic, cpu = struct.unpack("<II", out.read(binary)[:8])
            assert (magic, cpu) == (0xfeedfacf, 0x100000c), binary
    assert links
    assert prefix + "Resources/app.asar" in files
    print(f"{len(files)} entries, {len(links)} symlinks, ARM64 executables verified")

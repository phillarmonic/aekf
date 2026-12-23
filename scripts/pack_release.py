"""Build and package the aekf release archives and checksums."""

from __future__ import annotations

import argparse
import gzip
import hashlib
import os
import platform
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path

REPOSITORY = "github.com/phillarmonic/aekf"
TOOLS = ("aekf", "aekf-mcp")
TARGETS = (
    ("linux", "amd64"),
    ("linux", "arm64"),
    ("darwin", "amd64"),
    ("darwin", "arm64"),
    ("windows", "amd64"),
    ("windows", "arm64"),
)
ROOT = Path(__file__).resolve().parent.parent
LICENSE = ROOT / "LICENSE"


def run(cmd: list[str], env: dict[str, str] | None = None) -> None:
    subprocess.run(cmd, cwd=ROOT, env=env, check=True)


def build(tool: str, goos: str, goarch: str, version: str, work: Path) -> tuple[Path, str]:
    binary_name = tool + (".exe" if goos == "windows" else "")
    out = work / tool / goos / goarch / binary_name
    out.parent.mkdir(parents=True, exist_ok=True)
    env = os.environ.copy()
    env.update({"CGO_ENABLED": "0", "GOOS": goos, "GOARCH": goarch})
    ldflags = f"-s -w -X {REPOSITORY}/internal/version.Version={version}"
    run(
        [
            "go",
            "build",
            "-trimpath",
            "-ldflags",
            ldflags,
            "-o",
            str(out),
            f"./cmd/{tool}",
        ],
        env=env,
    )
    return out, binary_name


def archive_name(tool: str, version: str, goos: str, goarch: str) -> str:
    suffix = ".zip" if goos == "windows" else ".tar.gz"
    return f"{tool}_{version}_{goos}_{goarch}{suffix}"


def write_tar_gz(path: Path, files: list[tuple[Path, str, int]]) -> None:
    with path.open("wb") as raw:
        with gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=0) as gz:
            with tarfile.open(fileobj=gz, mode="w") as tar:
                for source, arcname, mode in files:
                    info = tar.gettarinfo(str(source), arcname=arcname)
                    info.mtime = 0
                    info.uid = 0
                    info.gid = 0
                    info.uname = ""
                    info.gname = ""
                    info.mode = mode
                    with source.open("rb") as handle:
                        tar.addfile(info, handle)


def write_zip(path: Path, files: list[tuple[Path, str, int]]) -> None:
    with zipfile.ZipFile(path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for source, arcname, mode in files:
            info = zipfile.ZipInfo(arcname, date_time=(1980, 1, 1, 0, 0, 0))
            info.external_attr = (0o100000 | mode) << 16
            info.compress_type = zipfile.ZIP_DEFLATED
            archive.writestr(info, source.read_bytes())


def pack(version: str, out_dir: Path) -> None:
    version = version.removeprefix("v")
    out_dir.mkdir(parents=True, exist_ok=True)
    for old in [*out_dir.glob("*.tar.gz"), *out_dir.glob("*.zip"), out_dir / "SHA256SUMS"]:
        if old.exists():
            old.unlink()

    with tempfile.TemporaryDirectory(prefix="aekf-pack-") as temp:
        work = Path(temp)
        for tool in TOOLS:
            for goos, goarch in TARGETS:
                binary, binary_name = build(tool, goos, goarch, version, work)
                files = [(binary, binary_name, 0o755), (LICENSE, "LICENSE", 0o644)]
                target = out_dir / archive_name(tool, version, goos, goarch)
                if goos == "windows":
                    write_zip(target, files)
                else:
                    write_tar_gz(target, files)
                print(f"packed {target.name}")

    archives = sorted(
        path for path in out_dir.iterdir() if path.name.endswith((".tar.gz", ".zip"))
    )
    lines = []
    for archive in archives:
        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        lines.append(f"{digest}  {archive.name}")
    (out_dir / "SHA256SUMS").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(f"wrote {out_dir / 'SHA256SUMS'}")


def host_target() -> tuple[str, str] | None:
    if sys.platform.startswith("linux"):
        goos = "linux"
    elif sys.platform == "darwin":
        goos = "darwin"
    elif os.name == "nt":
        goos = "windows"
    else:
        return None
    machine = platform.machine().lower()
    goarch = {
        "x86_64": "amd64",
        "amd64": "amd64",
        "aarch64": "arm64",
        "arm64": "arm64",
    }.get(machine)
    if goarch is None:
        return None
    return goos, goarch


def smoke_test(version: str, out_dir: Path) -> None:
    host = host_target()
    if host not in TARGETS:
        print("host target is not in the release matrix; skipping smoke test")
        return
    goos, goarch = host
    for tool in TOOLS:
        target = out_dir / archive_name(tool, version, goos, goarch)
        with tempfile.TemporaryDirectory(prefix="aekf-smoke-") as temp:
            if target.name.endswith(".zip"):
                with zipfile.ZipFile(target) as archive:
                    archive.extractall(temp)
            else:
                with tarfile.open(target) as archive:
                    archive.extractall(temp, filter="data")
            binary = Path(temp) / (tool + (".exe" if goos == "windows" else ""))
            args = ["version"] if tool == "aekf" else ["--help"]
            result = subprocess.run(
                [str(binary), *args], capture_output=True, text=True, check=True
            )
            output = result.stdout + result.stderr
            expected = version if tool == "aekf" else "aekf-mcp"
            if expected not in output:
                raise SystemExit(
                    f"{tool} smoke test did not report {expected!r}: {output!r}"
                )
            print(f"smoke tested {target.name}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True)
    parser.add_argument("--out", default="dist")
    args = parser.parse_args()

    version = args.version.removeprefix("v")
    out_dir = Path(args.out)
    if not out_dir.is_absolute():
        out_dir = ROOT / out_dir
    pack(version, out_dir)
    smoke_test(version, out_dir)
    return 0


if __name__ == "__main__":
    sys.exit(main())

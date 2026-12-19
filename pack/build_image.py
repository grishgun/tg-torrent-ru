#!/usr/bin/env python3
"""Build a single-layer OCI archive that RouterOS can import from a local file."""
import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import struct
import tarfile
import urllib.request

HERE = Path(__file__).resolve().parent
BASE = "https://dl-cdn.alpinelinux.org/alpine/v3.24/releases/aarch64/alpine-minirootfs-3.24.4-aarch64.tar.gz"
BASE_SHA256 = "4b14c18f7e90a063b61462ea1462a5732c154bf6adad594974fe6487cd98a8de"
CA = "etc/ssl/certs/ca-certificates.crt"
CA_SHA256 = "5961c0a3c65459931c023e0075c09733f09aea4ca439cb85bc4a08bb4f3f568b"
BINARY = "transmission-telegram"
LICENSES = (
    "MPL-2.0", "NOTICE.txt", "go-LICENSE.txt", "go-PATENTS.txt",
    "go-humanize-LICENSE.txt", "go-telegram-bot-LICENSE.txt",
    "pyed-transmission-LICENSE.txt", "transmission-telegram-Apache-2.0.txt",
    "x-sys-LICENSE.txt",
)
PLATFORM = {"os": "linux", "architecture": "arm64", "variant": "v8"}
OCI = "application/vnd.oci.image."
DATE = "2026-12-20T00:00:00Z"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def encode(data):
    return json.dumps(data, sort_keys=True, separators=(",", ":")).encode()


def ca_bundle():
    # The only imported file is the CA trust store. Never unpack the rootfs.
    local = os.environ.get("ALPINE_ROOTFS")
    if local:
        archive = Path(local).read_bytes()
    else:
        with urllib.request.urlopen(BASE, timeout=60) as response:
            archive = response.read(8 * 1024 * 1024)
    require(sha(archive) == BASE_SHA256, "Alpine minirootfs SHA-256 mismatch")
    with tarfile.open(fileobj=io.BytesIO(archive), mode="r:gz") as src:
        certs = src.extractfile("./" + CA).read()
    require(sha(certs) == CA_SHA256, "CA bundle SHA-256 mismatch")
    return certs


def check_executable(data):
    require(len(data) >= 64 and data[:6] == b"\x7fELF\x02\x01", "Expected ELF64 LE")
    require(struct.unpack_from("<HH", data, 16) == (2, 183), "Expected ARM64 executable")
    offset, = struct.unpack_from("<Q", data, 32)
    size, count = struct.unpack_from("<HH", data, 54)
    require(size >= 56 and count and offset + size * count <= len(data), "Invalid ELF headers")
    kinds = {struct.unpack_from("<I", data, offset + i * size)[0] for i in range(count)}
    require(1 in kinds and not kinds & {2, 3}, "Rebuild with CGO_ENABLED=0")


def tar(entries):
    stream = io.BytesIO()
    with tarfile.open(fileobj=stream, mode="w", format=tarfile.USTAR_FORMAT) as out:
        for name, contents in entries.items():
            entry = tarfile.TarInfo(name)
            if name == "config":
                entry.uid = entry.gid = 1000
            if contents is None:
                entry.type = tarfile.DIRTYPE
                entry.mode = 0o1777 if name == "tmp" else 0o755
                out.addfile(entry)
            else:
                entry.mode = 0o755 if name == BINARY else 0o644
                entry.size = len(contents)
                out.addfile(entry, io.BytesIO(contents))
    return stream.getvalue()


def layer(binary):
    check_executable(binary)
    folders = (
        "config", "dev", "proc", "sys", "run", "tmp", "etc", "etc/ssl",
        "etc/ssl/certs", "usr", "usr/share", "usr/share/licenses",
        "usr/share/licenses/tg-torrent-ru",
    )
    files = dict.fromkeys(folders)
    files[BINARY] = binary
    files[CA] = ca_bundle()
    for name in LICENSES:
        path = HERE / "licenses" / name
        require(path.is_file() and not path.is_symlink() and path.stat().st_size, name)
        files["usr/share/licenses/tg-torrent-ru/" + name] = path.read_bytes()
    return tar(files)


def build(raw, version):
    tag = "local/tg-torrent-ru:" + version + "-ros"
    # Normalize gzip's OS marker across supported Python versions.
    gz = gzip.compress(raw, compresslevel=6, mtime=0)
    payload = gz[:9] + b"\x03" + gz[10:]
    cfg = encode({
        **PLATFORM, "created": DATE,
        "config": {
            "User": "1000:1000", "WorkingDir": "/",
            "Entrypoint": ["/" + BINARY],
            "Env": ["TT_STATE=/config/state.json"],
            "Labels": {
                "org.opencontainers.image.title": "Transmission Telegram RU",
                "org.opencontainers.image.version": version,
                "org.opencontainers.image.licenses": "Apache-2.0 AND MPL-2.0 AND MIT AND BSD-3-Clause",
            },
        },
        "history": [{"created": DATE, "created_by": "Transmission Telegram RU"}],
        "rootfs": {"type": "layers", "diff_ids": ["sha256:" + sha(raw)]},
    })

    def descriptor(data, kind):
        return {"mediaType": OCI + kind, "digest": "sha256:" + sha(data), "size": len(data)}

    def blob(data):
        return "blobs/sha256/" + sha(data)

    manifest = encode({
        "mediaType": OCI + "manifest.v1+json", "schemaVersion": 2,
        "config": descriptor(cfg, "config.v1+json"),
        "layers": [descriptor(payload, "layer.v1.tar+gzip")],
    })
    index = encode({
        "mediaType": OCI + "index.v1+json", "schemaVersion": 2,
        "manifests": [{
            **descriptor(manifest, "manifest.v1+json"), "platform": PLATFORM,
            "annotations": {"io.containerd.image.name": tag, "org.opencontainers.image.ref.name": tag},
        }],
    })
    # RouterOS 7.25 reads the compatibility manifest alongside the OCI index.
    image = tar({
        "oci-layout": encode({"imageLayoutVersion": "1.0.0"}),
        "index.json": index,
        "manifest.json": encode([{"Config": blob(cfg), "RepoTags": [tag], "Layers": [blob(payload)]}]),
        "blobs": None, "blobs/sha256": None,
        blob(manifest): manifest, blob(cfg): cfg, blob(payload): payload,
    })
    return image


def verify(image, raw, version):
    with tarfile.open(fileobj=io.BytesIO(image), mode="r:") as outer:
        def resolve(desc):
            data = outer.extractfile("blobs/sha256/" + desc["digest"].split(":")[1]).read()
            require(desc["digest"] == "sha256:" + sha(data) and desc["size"] == len(data), "Bad blob")
            return data

        index = json.load(outer.extractfile("index.json"))
        ref, = index["manifests"]
        require(ref["platform"] == PLATFORM, "Unexpected platform")
        manifest = json.loads(resolve(ref))
        cfg = json.loads(resolve(manifest["config"]))
        require(cfg["config"]["Labels"]["org.opencontainers.image.version"] == version, "Bad version")
        desc, = manifest["layers"]
        require(gzip.decompress(resolve(desc)) == raw, "Filesystem mismatch")
        require(cfg["rootfs"]["diff_ids"] == ["sha256:" + sha(raw)], "Bad layer ID")
    with tarfile.open(fileobj=io.BytesIO(raw), mode="r:") as root:
        config = root.getmember("config")
        require(config.isdir() and config.uid == config.gid == 1000, "Invalid /config")
        require(not any(p.startswith("config/") for p in root.getnames()), "Embedded state")
        require(root.getmember(BINARY).mode & 0o111, "Program is not executable")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    require(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+-ru[0-9]+", args.version), "Expected X.Y.Z-ruN")
    raw = layer(args.binary.read_bytes())
    image = build(raw, args.version)
    verify(image, raw, args.version)
    args.output.write_bytes(image)
    stamp = sha(image) + "  " + args.output.name + "\n"
    args.output.with_name("SHA256SUMS").write_text(stamp, encoding="ascii")
    print(stamp, end="")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, tarfile.TarError) as error:
        raise SystemExit(f"Image build failed: {error}") from error

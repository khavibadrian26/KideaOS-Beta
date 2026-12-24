# SPDX-License-Identifier: Apache-2.0
"""Build and verify a BIOS+UEFI hybrid USB installer from a pinned Debian netinst image."""
import argparse
import hashlib
import json
import os
import re
import runpy
import shutil
import subprocess
import tarfile
import tempfile
from pathlib import Path

ISO_DIR = Path(__file__).resolve().parent
source = Path("debian-13.8.0-amd64-netinst.iso")
expected = "3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e"

FORBIDDEN_PRESEED_KEYS = (
    "partman/confirm",
    "partman/confirm_nooverwrite",
    "partman-auto/disk",
    "partman/choose_partition",
)


def digest(p: Path, alg: str = "sha256") -> str:
    with open(p, "rb") as f:
        return hashlib.file_digest(f, alg).hexdigest()


def resolve_xorriso() -> str:
    if os.name == "nt":
        os.environ["PATH"] = os.environ.get("PATH", "") + os.pathsep + r"C:\Program Files\Git\usr\bin"
    return os.environ.get("XORRISO") or shutil.which("xorriso") or str(ISO_DIR / "tools/usr/bin/xorriso.exe")


def check_preseed_interactive(preseed_text: str) -> None:
    """Ensure partitioning and disk-wipe confirmation stay strictly interactive."""
    for lineno, raw_line in enumerate(preseed_text.splitlines(), 1):
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split()
        if len(parts) >= 2 and parts[0] == "d-i":
            key = parts[1]
            if key in FORBIDDEN_PRESEED_KEYS:
                raise SystemExit(
                    f"Preseed line {lineno} sets forbidden auto-partition/wipe key '{key}'. "
                    "Disk selection and confirmation must stay interactive."
                )


def verify_hybrid_usb_iso(iso_path: Path, xorriso_bin: str | None = None) -> dict:
    """Verify MBR boot signature, GPT/isohybrid layout, ESP partition, and BIOS+UEFI El Torito."""
    if not iso_path.is_file():
        raise SystemExit(f"ISO not found: {iso_path}")
    size = iso_path.stat().st_size
    if size < 1024 * 1024 or size % 512 != 0:
        raise SystemExit(f"Invalid hybrid ISO size ({size} bytes): must be >= 1 MiB and 512-byte aligned")
    with open(iso_path, "rb") as f:
        mbr = f.read(512)
    if mbr[510:512] != b"\x55\xaa":
        raise SystemExit("Hybrid ISO missing MBR 0x55AA boot signature")

    xorriso = xorriso_bin or resolve_xorriso()
    proc = subprocess.run(
        [xorriso, "-indev", str(iso_path), "-report_system_area", "plain", "-report_el_torito", "plain"],
        capture_output=True,
        text=True,
    )
    report = (proc.stdout or "") + "\n" + (proc.stderr or "")
    if proc.returncode != 0:
        raise SystemExit(f"xorriso failed to inspect {iso_path}:\n{report}")

    checks = {
        "mbr_isohybrid": "MBR isohybrid" in report,
        "gpt_present": bool(re.search(r"System area summary:.*\bGPT\b", report)),
        "mbr_esp_0xef": bool(re.search(r"MBR partition\s*:\s*\d+\s+0x00\s+0xef\b", report)),
        "mbr_esp_efi_img": bool(re.search(r"MBR partition path\s*:\s*\d+\s+/boot/grub/efi\.img", report)),
        "eltorito_bios_isohybrid": (
            bool(re.search(r"El Torito boot img\s*:\s*\d+\s+BIOS\b", report))
            and "/isolinux/isolinux.bin" in report
            and "isohybrid-suitable" in report
        ),
        "eltorito_uefi_efi_img": (
            bool(re.search(r"El Torito boot img\s*:\s*\d+\s+UEFI\b", report))
            and "/boot/grub/efi.img" in report
        ),
    }
    failed = [name for name, ok in checks.items() if not ok]
    if failed:
        raise SystemExit(f"Hybrid USB verification failed ({', '.join(failed)}):\n{report}")
    return {"sizeBytes": size, "mbrSignature": "0x55AA", "checks": checks}


def main() -> None:
    os.chdir(ISO_DIR)
    parser = argparse.ArgumentParser()
    parser.add_argument("--output", type=Path, help="Filename relative to iso/ or absolute path")
    parser.add_argument("--archive", type=Path, default=Path("../dist-linux/kidea-os-linux-amd64.tar.gz"))
    parser.add_argument("--verify-only", action="store_true", help="Check the release bundle before remastering")
    parser.add_argument("--verify-iso", type=Path, help="Verify an existing ISO is BIOS+UEFI hybrid USB bootable")
    args = parser.parse_args()

    xorriso = resolve_xorriso()

    if args.verify_iso is not None:
        info = verify_hybrid_usb_iso(args.verify_iso.resolve(), xorriso)
        print(f"HYBRID_USB_OK: {args.verify_iso} ({info['sizeBytes']} bytes, MBR {info['mbrSignature']}, BIOS+UEFI+GPT+ESP)")
        return

    def run(*cmd_args):
        subprocess.run(
            [xorriso, "-abort_on", "FAILURE", *(a.as_posix() if isinstance(a, Path) else a for a in cmd_args)],
            check=True,
        )

    package = args.archive
    verify_archive = runpy.run_path("../scripts/package-release.py")["verify_archive"]
    count, checksum = verify_archive(package, "amd64")
    if Path(str(package) + ".sha256").read_text(encoding="utf-8").split()[0] != checksum:
        raise SystemExit("Invalid package checksum")
    with tarfile.open(package, "r:gz") as tar:
        def read_member(name):
            with tar.extractfile(f"kidea-os/{name}") as f:
                return f.read()

        info = json.loads(read_member("manifest.json"))
        version = read_member("VERSION").decode().strip()
        if info["target"] != "linux/amd64" or info["version"] != version or not re.fullmatch(r"[0-9A-Za-z.+-]+", version):
            raise SystemExit("Invalid package identity")
        if version != Path("../VERSION").read_text(encoding="utf-8").strip():
            raise SystemExit("Rebuild Linux package after changing VERSION")
        if read_member("install-kidea.sh") != Path("../scripts/install-kidea.sh").read_bytes().replace(b"\r\n", b"\n"):
            raise SystemExit("Rebuild Linux package after installer changes")
        manifest_web = json.loads(read_member("web/manifest.json"))
        if manifest_web.get("start_url") != "/" or b"addEventListener" not in read_member("web/sw.js"):
            raise SystemExit("Invalid PWA assets")
        for icon in manifest_web["icons"]:
            if not read_member("web/" + icon["src"].lstrip("/")).startswith(b"\x89PNG"):
                raise SystemExit("Missing or invalid PWA icon")
    print(f"Verified {count} files in amd64 bundle {version}, SHA256 {checksum}")
    if args.verify_only:
        return

    out = args.output or Path(f"KIDEA-OS-{version}-{checksum[:12]}-amd64.iso")
    if digest(source) != expected:
        raise SystemExit("Invalid or incomplete Debian 13.8.0 netinst image")
    if out.exists() or Path(str(out) + ".sha256").exists():
        raise SystemExit("Archive the existing output before rebuilding.")

    preseed_text = Path("preseed.cfg").read_text(encoding="utf-8")
    check_preseed_interactive(preseed_text)
    basic_text = re.sub(
        r"^d-i pkgsel/include .*",
        "d-i pkgsel/include string sudo iproute2 util-linux",
        preseed_text,
        flags=re.MULTILINE,
    ) + "\nd-i apt-setup/use_mirror boolean false\n"
    check_preseed_interactive(basic_text)

    with tempfile.TemporaryDirectory(prefix="remaster-", dir=".") as d:
        tmp = Path(d).resolve().relative_to(Path.cwd())
        payload = tmp / "kidea"
        payload.mkdir()
        for name in ("preseed.cfg", "install.sh", "install-target.sh"):
            (payload / name).write_text(Path(name).read_text(encoding="utf-8"), encoding="utf-8", newline="\n")
        (payload / "basic.cfg").write_text(basic_text, encoding="utf-8", newline="\n")
        archive_name = "kidea-os-linux-amd64.tar.gz"
        shutil.copyfile(package, payload / archive_name)
        (payload / (archive_name + ".sha256")).write_text(f"{checksum}  {archive_name}\n", encoding="utf-8", newline="\n")
        for p in [payload, *payload.rglob("*")]:
            p.chmod(0o755 if p.is_dir() else 0o644)
        manifest = tmp / "md5sum.txt"
        run("-osirrox", "on", "-indev", source, "-extract", "/md5sum.txt", manifest)
        menu = {"boot/grub/grub.cfg": tmp / "boot-grub.cfg", "isolinux/isolinux.cfg": tmp / "boot-bios.cfg"}
        for path in menu.values():
            path.write_text(Path(path.name).read_text(encoding="utf-8").replace("@VERSION@", version + "-" + checksum[:12]), encoding="utf-8", newline="\n")
        files = {p.relative_to(tmp).as_posix(): p for p in payload.rglob("*") if p.is_file()}
        files.update(menu)
        lines = [
            line
            for line in manifest.read_text(encoding="utf-8").splitlines()
            if line.strip() and line.split()[-1].removeprefix("./") not in (*menu, "isolinux/isolinux.bin", "isolinux/boot.cat", "md5sum.txt")
        ]
        lines.extend(f"{digest(p, 'md5')}  ./{name}" for name, p in sorted(files.items()))
        manifest.chmod(0o644)
        manifest.write_text("\n".join(lines) + "\n", encoding="utf-8", newline="\n")
        image = tmp / "candidate.iso"
        run(
            "-indev", source, "-outdev", image, "-overwrite", "on",
            "-map", payload, "/kidea", "-map", manifest, "/md5sum.txt",
            "-map", menu["boot/grub/grub.cfg"], "/boot/grub/grub.cfg",
            "-map", menu["isolinux/isolinux.cfg"], "/isolinux/isolinux.cfg",
            "-boot_image", "any", "replay", "-commit", "-end",
        )
        run(
            "-osirrox", "on", "-indev", image, "-report_el_torito", "plain",
            "-extract", "/kidea", tmp / "check", "-extract", "/boot/grub/grub.cfg", tmp / "uefi",
            "-extract", "/isolinux/isolinux.cfg", tmp / "bios",
        )
        for name, p in files.items():
            target = {"boot/grub/grub.cfg": "uefi", "isolinux/isolinux.cfg": "bios"}.get(name, name.replace("kidea/", "check/", 1))
            if digest(tmp / target) != digest(p):
                raise SystemExit(f"Verification failed for {name}")
        hyb = verify_hybrid_usb_iso(image.resolve(), xorriso)
        image.rename(out)
    Path(str(out) + ".sha256").write_text(f"{digest(out)}  {out.name}\n", encoding="utf-8", newline="\n")
    print(f"Verified hybrid USB installer contents: {out} ({hyb['sizeBytes']} bytes, MBR {hyb['mbrSignature']}, BIOS+UEFI+GPT+ESP)")


if __name__ == "__main__":
    main()

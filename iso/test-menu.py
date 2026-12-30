# SPDX-License-Identifier: Apache-2.0
"""Headless BIOS+UEFI (amd64) or UEFI (arm64) boot smoke test for cdrom or raw USB media."""
import argparse
import os
import shutil
import subprocess
import time
from pathlib import Path

os.chdir(Path(__file__).resolve().parent)


def resolve_uefi_firmware(arg_val: str | None, arch: str) -> Path | None:
    if not arg_val:
        if arch == "arm64":
            arg_val = "auto"
        else:
            return None
    if arg_val != "auto":
        return Path(arg_val)
    if arch == "arm64":
        candidates = [
            Path("tools/qemu/share/edk2-aarch64-code.fd"),
            Path("/usr/share/AAVMF/AAVMF_CODE.fd"),
            Path("/usr/share/qemu-efi-aarch64/QEMU_EFI.fd"),
        ]
    else:
        candidates = [
            Path("tools/qemu/share/edk2-x86_64-code.fd"),
            Path("/usr/share/OVMF/OVMF_CODE_4M.fd"),
            Path("/usr/share/OVMF/OVMF_CODE.fd"),
            Path("/usr/share/ovmf/OVMF.fd"),
        ]
    for c in candidates:
        if c.is_file():
            return c
    raise SystemExit(f"No UEFI firmware found for --arch {arch} --uefi auto")


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--arch", choices=("amd64", "arm64"), default="amd64", help="Target architecture")
    parser.add_argument("--iso", type=Path, help="Installer to test, relative to iso/ or absolute")
    parser.add_argument("--uefi", type=str, help="Path to UEFI firmware image, or 'auto'")
    parser.add_argument("--media", choices=("usb", "cdrom"), default="usb", help="Boot media mode (default: usb)")
    parser.add_argument("--seconds", type=int, default=18)
    parser.add_argument("--enter", action="store_true", help="Start installer in RAM, no disk attached")
    args = parser.parse_args()

    if args.arch == "arm64":
        qemu = os.environ.get("QEMU_ARM64") or shutil.which("qemu-system-aarch64") or "tools/qemu/qemu-system-aarch64.exe"
    else:
        qemu = os.environ.get("QEMU") or shutil.which("qemu-system-x86_64") or "tools/qemu/qemu-system-x86_64.exe"

    uefi_fw = resolve_uefi_firmware(args.uefi, args.arch)
    kind = f"{args.arch}-uefi" if args.arch == "arm64" else ("uefi" if uefi_fw else "bios")
    images = list(Path.cwd().glob(f"KIDEA-OS-*-{args.arch}.iso"))
    if args.iso is None and len(images) != 1:
        parser.error("Pass --iso with the exact installer filename when zero or multiple images are present")
    image = args.iso if args.iso is not None else images[0]
    image_posix = image.resolve().as_posix()

    cmd = [qemu, "-accel", "tcg", "-m", "1536", "-nic", "none", "-display", "none", "-monitor", "stdio", "-no-reboot"]
    if args.arch == "arm64":
        cmd.extend(["-machine", "virt", "-cpu", "cortex-a57", "-device", "virtio-gpu-pci", "-device", "qemu-xhci,id=xhci", "-device", "usb-kbd"])
        if args.media == "usb":
            cmd.extend([
                "-device", "usb-storage,drive=usb0,bus=xhci.0,bootindex=1",
                "-drive", f"id=usb0,if=none,format=raw,readonly=on,file={image_posix}",
            ])
        else:
            cmd.extend([
                "-device", "virtio-scsi-pci,id=scsi",
                "-device", "scsi-cd,drive=cd0,bootindex=1",
                "-drive", f"id=cd0,if=none,format=raw,readonly=on,file={image_posix}",
            ])
    elif args.media == "usb":
        if uefi_fw:
            cmd.extend([
                "-device", "qemu-xhci,id=xhci",
                "-device", "usb-storage,drive=usb0,bus=xhci.0,bootindex=1",
                "-drive", f"id=usb0,if=none,format=raw,readonly=on,file={image_posix}",
            ])
        else:
            # Raw MBR isohybrid disk image path mirrors BIOS USB flash booting on SeaBIOS TCG.
            # snapshot=on keeps the source ISO untouched while satisfying IDE writeability checks.
            cmd.extend([
                "-boot", "order=c",
                "-drive", f"format=raw,media=disk,snapshot=on,file={image_posix}",
            ])
    else:
        cmd.extend(["-boot", "d", "-cdrom", str(image)])

    if uefi_fw:
        cmd.extend(["-drive", f"if=pflash,format=raw,unit=0,readonly=on,file={uefi_fw.resolve().as_posix()}"])

    def command(c: str) -> None:
        proc.stdin.write(c + "\n")
        proc.stdin.flush()

    shot = Path(f"menu-{kind}.png")
    if shot.exists():
        shot.unlink()

    with open(f"boot-{kind}.log", "w", encoding="utf-8") as log:
        proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=log, stderr=subprocess.STDOUT, text=True)
        try:
            time.sleep(args.seconds)
            if proc.poll() is not None:
                raise SystemExit("QEMU exited early, check " + log.name)
            command(f"screendump {shot.name} -f png")
            time.sleep(2)
            if args.enter:
                command("sendkey ret")
                time.sleep(70)
                command(f"screendump installer-{kind}.png -f png")
                time.sleep(2)
            command("quit")
            proc.wait(12)
            if not shot.is_file() or shot.stat().st_size <= 1024 or not shot.read_bytes().startswith(b"\x89PNG"):
                raise SystemExit(f"Invalid screenshot {shot.name}, check {log.name}")
            print(f"OK [{kind}/{args.media}]: {shot.name} ({shot.stat().st_size} bytes)")
        finally:
            if proc.poll() is None:
                proc.terminate()
                proc.wait()


if __name__ == "__main__":
    main()

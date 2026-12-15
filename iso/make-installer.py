"""Build a BIOS+UEFI hybrid installer from a pinned Debian netinst image."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

os.chdir(Path(__file__).resolve().parent)
source = Path("debian-13.8.0-amd64-netinst.iso")
expected = "3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e"
parser = argparse.ArgumentParser()
parser.add_argument("--output", type=Path, default=Path("KIDEA-OS-0.3.0-amd64.iso"))
parser.add_argument("--daemon", type=Path, default=Path("kidead-v0.3.0-amd64"))
parser.add_argument("--helper", type=Path, default=Path("kidea-helper-v0.3.0-amd64"))
args = parser.parse_args()
out = args.output
if os.name == "nt":
    os.environ["PATH"] += os.pathsep + r"C:\Program Files\Git\usr\bin"
xorriso = os.environ.get("XORRISO") or shutil.which("xorriso") or "tools/usr/bin/xorriso.exe"

def digest(p, alg="sha256"):
    with open(p,"rb") as f:
        return hashlib.file_digest(f,alg).hexdigest()

def run(*args):
    subprocess.run([xorriso,"-abort_on","FAILURE",*(a.as_posix() if isinstance(a,Path) else a for a in args)],check=True)

if digest(source) != expected:
    raise SystemExit("Invalid or incomplete Debian 13.8.0 netinst image")
if out.exists() or Path(str(out)+".sha256").exists():
    raise SystemExit("Archive the existing output before rebuilding.")
with tempfile.TemporaryDirectory(prefix="remaster-",dir=".") as d:
    tmp=Path(d).resolve().relative_to(Path.cwd())
    payload=tmp/"kidea"
    payload.mkdir()
    for name in ("preseed.cfg","install.sh","kidea-helper.service","kidead.service","kidea-console.service"):
        shutil.copyfile(name,payload/name)
    shutil.copyfile(args.daemon,payload/"kidead")
    shutil.copyfile(args.helper,payload/"kidea-helper")
    shutil.copytree("../web/dist",payload/"web")
    for p in [payload,*payload.rglob("*")]:
        p.chmod(0o755 if p.is_dir() else 0o644)
    if not (payload/"web/index.html").is_file():
        raise SystemExit("Missing frontend")
    manifest=tmp/"md5sum.txt"
    run("-osirrox","on","-indev",source,"-extract","/md5sum.txt",manifest)
    menu={"boot/grub/grub.cfg":Path("boot-grub.cfg"),"isolinux/isolinux.cfg":Path("boot-bios.cfg")}
    files={p.relative_to(tmp).as_posix():p for p in payload.rglob("*") if p.is_file()}
    files.update(menu)
    lines=[line for line in manifest.read_text().splitlines()
           if line.strip() and line.split()[-1].removeprefix("./") not in (*menu,"isolinux/isolinux.bin","isolinux/boot.cat","md5sum.txt")]
    lines.extend(f"{digest(p,'md5')}  ./{name}" for name,p in sorted(files.items()))
    manifest.chmod(0o644)
    manifest.write_text("\n".join(lines)+"\n",newline="\n")
    image=tmp/"candidate.iso"
    run("-indev",source,"-outdev",image,"-overwrite","on",
        "-map",payload,"/kidea","-map",manifest,"/md5sum.txt",
        "-map",menu["boot/grub/grub.cfg"],"/boot/grub/grub.cfg",
        "-map",menu["isolinux/isolinux.cfg"],"/isolinux/isolinux.cfg",
        "-boot_image","any","replay","-commit","-end")
    run("-osirrox","on","-indev",image,"-report_el_torito","plain",
        "-extract","/kidea",tmp/"check","-extract","/boot/grub/grub.cfg",tmp/"uefi",
        "-extract","/isolinux/isolinux.cfg",tmp/"bios")
    for name,p in files.items():
        target={"boot/grub/grub.cfg":"uefi","isolinux/isolinux.cfg":"bios"}.get(name,name.replace("kidea/","check/",1))
        if digest(tmp/target)!=digest(p):
            raise SystemExit(f"Verification failed for {name}")
    image.rename(out)
Path(str(out)+".sha256").write_text(f"{digest(out)}  {out.name}\n",newline="\n")
print("Verified installer contents:",out)

"""Build a BIOS+UEFI hybrid installer from a pinned Debian netinst image."""
import argparse
import hashlib
import json
import os
import re
import runpy
import tarfile
from pathlib import Path
import shutil
import subprocess
import tempfile

os.chdir(Path(__file__).resolve().parent)
source = Path("debian-13.8.0-amd64-netinst.iso")
expected = "3770c7a54890f7574a68a8b402e553806a81d6bccfb379554caad3a9a857931e"
parser = argparse.ArgumentParser()
parser.add_argument("--output", type=Path, help="Filename relative to iso/ or absolute path")
parser.add_argument("--archive", type=Path, default=Path("../dist-linux/kidea-os-linux-amd64.tar.gz"))
parser.add_argument("--verify-only", action="store_true", help="Check the release bundle before remastering")
args = parser.parse_args()
if os.name == "nt":
    os.environ["PATH"] += os.pathsep + r"C:\Program Files\Git\usr\bin"
xorriso = os.environ.get("XORRISO") or shutil.which("xorriso") or "tools/usr/bin/xorriso.exe"

def digest(p, alg="sha256"):
    with open(p,"rb") as f:
        return hashlib.file_digest(f,alg).hexdigest()

def run(*args):
    subprocess.run([xorriso,"-abort_on","FAILURE",*(a.as_posix() if isinstance(a,Path) else a for a in args)],check=True)

package = args.archive
verify_archive = runpy.run_path("../scripts/package-release.py")["verify_archive"]
count, checksum = verify_archive(package, "amd64")
if Path(str(package)+".sha256").read_text().split()[0] != checksum:
    raise SystemExit("Invalid package checksum")
with tarfile.open(package, "r:gz") as tar:
    def read_member(name):
        with tar.extractfile(f"kidea-os/{name}") as f:
            return f.read()
    info = json.loads(read_member("manifest.json"))
    version = read_member("VERSION").decode().strip()
    if info["target"] != "linux/amd64" or info["version"] != version or not re.fullmatch(r"[0-9A-Za-z.+-]+", version):
        raise SystemExit("Invalid package identity")
    if version != Path("../VERSION").read_text().strip():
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
    raise SystemExit(0)
out = args.output or Path(f"KIDEA-OS-{version}-{checksum[:12]}-amd64.iso")
if digest(source) != expected:
    raise SystemExit("Invalid or incomplete Debian 13.8.0 netinst image")
if out.exists() or Path(str(out)+".sha256").exists():
    raise SystemExit("Archive the existing output before rebuilding.")
with tempfile.TemporaryDirectory(prefix="remaster-",dir=".") as d:
    tmp=Path(d).resolve().relative_to(Path.cwd())
    payload=tmp/"kidea"
    payload.mkdir()
    for name in ("preseed.cfg","install.sh","install-target.sh"):
        (payload/name).write_text(Path(name).read_text(encoding="utf-8"),encoding="utf-8",newline="\n")
    basic = re.sub(r"^d-i pkgsel/include .*", "d-i pkgsel/include string sudo iproute2 util-linux",
                   Path("preseed.cfg").read_text(), flags=re.MULTILINE)
    (payload/"basic.cfg").write_text(basic+"\nd-i apt-setup/use_mirror boolean false\n", newline="\n")
    archive_name = "kidea-os-linux-amd64.tar.gz"
    shutil.copyfile(package, payload/archive_name)
    (payload/(archive_name+".sha256")).write_text(f"{checksum}  {archive_name}\n", newline="\n")
    for p in [payload,*payload.rglob("*")]:
        p.chmod(0o755 if p.is_dir() else 0o644)
    manifest=tmp/"md5sum.txt"
    run("-osirrox","on","-indev",source,"-extract","/md5sum.txt",manifest)
    menu={"boot/grub/grub.cfg":tmp/"boot-grub.cfg","isolinux/isolinux.cfg":tmp/"boot-bios.cfg"}
    for path in menu.values():
        path.write_text(Path(path.name).read_text().replace("@VERSION@",version+"-"+checksum[:12]),newline="\n")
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

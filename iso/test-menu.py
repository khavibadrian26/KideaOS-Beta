"""Headless optical boot without any attached writable disk or network."""
import os, time, subprocess, shutil, argparse
from pathlib import Path
os.chdir(Path(__file__).resolve().parent)
parser=argparse.ArgumentParser()
parser.add_argument("--iso",type=Path,help="Installer to test, relative to iso/ or absolute")
parser.add_argument("--uefi",type=Path,help="Path to a read-only OVMF firmware image")
parser.add_argument("--seconds",type=int,default=18)
parser.add_argument("--enter",action="store_true",help="Start installer in RAM, no disk attached")
args=parser.parse_args()
qemu=os.environ.get("QEMU") or shutil.which("qemu-system-x86_64") or "tools/qemu/qemu-system-x86_64.exe"
kind="uefi" if args.uefi else "bios"
images = list(Path.cwd().glob("KIDEA-OS-*-amd64.iso"))
if args.iso is None and len(images) != 1:
    parser.error("Pass --iso with the exact installer filename when zero or multiple images are present")
image = args.iso if args.iso is not None else images[0]
cmd=[qemu,"-accel","tcg","-m","1536","-nic","none","-display","none","-monitor","stdio","-no-reboot","-boot","d","-cdrom",str(image)]
if args.uefi:
    cmd.extend(["-drive",f"if=pflash,format=raw,unit=0,readonly=on,file={args.uefi.resolve().as_posix()}"])
def command(c):
    proc.stdin.write(c+"\n")
    proc.stdin.flush()
with open("boot-"+kind+".log","w") as log:
    proc=subprocess.Popen(cmd,stdin=subprocess.PIPE,stdout=log,stderr=subprocess.STDOUT,text=True)
    try:
        time.sleep(args.seconds)
        if proc.poll() is not None:
            raise SystemExit("QEMU exited, check "+log.name)
        command("screendump menu-"+kind+".png -f png")
        time.sleep(2)
        if args.enter:
            command("sendkey ret")
            time.sleep(70)
            command("screendump installer-"+kind+".png -f png")
            time.sleep(2)
        command("quit")
        proc.wait(12)
        if not Path("menu-"+kind+".png").is_file():
            raise SystemExit("No screenshot, check "+log.name)
        print("Review menu-"+kind+".png before releasing the image.")
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait()

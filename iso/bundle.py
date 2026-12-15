from pathlib import Path
import os,tarfile,hashlib
os.chdir(Path(__file__).resolve().parent)
out=Path("KIDEA-0.3.0-debian-amd64.tar.gz")
with tarfile.open(out,"w:gz") as tar:
    for src,name in [("kidead-v0.3.0-amd64","kidead"),("../web/dist","web"),("kidead.service","kidead.service"),("install-debian.sh","install-debian.sh")]:
        tar.add(src,arcname="kidea/"+name)
with tarfile.open(out) as tar:
    for p in ["web/index.html","kidead","install-debian.sh","kidead.service"]:
        assert tar.getmember("kidea/"+p).size > 0
with out.open("rb") as f:
    Path(str(out)+".sha256").write_text(hashlib.file_digest(f,"sha256").hexdigest()+"  "+out.name+"\n",newline="\n")

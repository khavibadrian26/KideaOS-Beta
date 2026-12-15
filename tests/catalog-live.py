"""Smoke-test the bundled catalog against real Docker on an isolated WSL test server.
Run as root from the repository root: python3 tests/catalog-live.py dist-linux/kidead [app-id ...]
Uses only locally cached images for selection; the normal App Store pull still runs.
"""
import http.cookiejar
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request

def docker(*args):
    return subprocess.check_output(["docker", *args], text=True, timeout=45).strip()

client = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                                    urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

def api(path, body=None):
    req = urllib.request.Request(base+"/api/"+path,
        None if body is None else json.dumps(body).encode(), {"Content-Type":"application/json"})
    with client.open(req, timeout=60) as res:
        return json.load(res)

def job(action, payload):
    result = api("appstore/"+action, payload)
    with client.open(base+"/api/appstore/jobs/"+result["jobId"]+"/stream",timeout=180) as stream:
        for line in stream:
            if line.startswith(b"data:"):
                ev=json.loads(line[5:])
                if ev.get("status")=="error":
                    raise RuntimeError(ev.get("message"))
                if ev.get("status")=="done":
                    return result.get("resolvedPort")
    raise RuntimeError("Missing completion event")

def test(app):
    key, image = app["id"], app["image"]
    print("TEST",key,image,flush=True)
    project = "label=com.docker.compose.project="+key
    for query in (["ps","-aq"],["network","ls","-q"],["volume","ls","-q"]):
        if docker(*query,"--filter",project):
            raise RuntimeError("Existing Compose project: "+key)
    if '@sha256:' not in image:
        assert docker("image","inspect","--format","{{.Id}}",image)
    # Bind only to loopback. Use an empty media folder instead of the user's library.
    yaml = app["composeYaml"].replace("/nas/Media:",str(root/"media")+":")
    yaml = re.sub(r'"(\d+):(\d+)',r'"127.0.0.1:\1:\2',yaml)
    port=job("install",dict(id=key,composeYaml=yaml if yaml!=app['composeYaml'] else '',autoResolvePorts=True))
    try:
        cid=docker("ps","-aq","--filter",project)
        assert cid and "\n" not in cid
        assert docker("inspect","--format","{{.Config.Image}}",cid).split('@')[-1]==image.split('@')[-1]
        path={"ollama":"/api/version","nextcloud":"/status.php","n8n":"/healthz",
              "jellyfin":"/health","vaultwarden":"/alive"}.get(key,"/")
        for _ in range(90):
            try:
                if key=="postgres":
                    result=docker("exec",cid,"sh","-ec",'PGPASSWORD="$POSTGRES_PASSWORD" psql -h 127.0.0.1 -U postgres -Atc "show server_version"')
                    assert result.startswith("19.")
                else:
                    with urllib.request.urlopen("http://127.0.0.1:"+str(port)+path,timeout=4) as r:
                        assert r.status==200 and r.read(256)
                    result="HTTP 200 "+path
                time.sleep(3)
                assert docker("inspect","--format","{{.State.Running}}:{{.RestartCount}}",cid)=="true:0"
                assert next(a["status"] for a in api("apps")["apps"] if a["id"]==key)=="running"
                print("READY",key,port,result,flush=True)
                break
            except (OSError,subprocess.CalledProcessError,AssertionError):
                time.sleep(2)
        else:
            raise RuntimeError("Service unavailable "+key)
    finally:
        job("uninstall",dict(id=key,deleteData='@sha256:' in image))
        assert not docker("ps","-aq","--filter",project)
    print("PASS",key,flush=True)

# /tmp can be a small tmpfs on WSL. Jellyfin requires at least 2 GiB free.
with tempfile.TemporaryDirectory(prefix="kidea-catalog-", dir="/var/tmp") as tmp:
    root=Path(tmp)
    (root/"media").mkdir()
    with socket.socket() as sock:
        sock.bind(("127.0.0.1",0))
        port=sock.getsockname()[1]
    base="http://127.0.0.1:"+str(port)
    daemon=subprocess.Popen([str(Path(sys.argv[1]).resolve()),"--port",str(port),"--bind","127.0.0.1",
        "--web-dir",str(Path("dist-linux/web/dist").resolve()),"--data-dir",tmp],
        env={**os.environ,"KIDEA_STORE_REPO_URL":"","KIDEA_APPDATA_DIR":tmp+"/appdata"},
        stdout=subprocess.DEVNULL)
    try:
        for _ in range(80):
            if daemon.poll() is not None:
                raise RuntimeError("Test daemon exited")
            try:
                if api("auth/status")["setupRequired"]:
                    break
            except OSError:
                time.sleep(.25)
        else:
            raise RuntimeError("Test daemon unavailable")
        creds=dict(username="catalogtest",password=secrets.token_hex(24)+"X5")
        api("auth/activate",dict(**creds,code=(root/"activation-code").read_text().strip()))
        api("auth/login",creds)
        catalog=api("apps")
        assert catalog["dockerAvailable"] and catalog["appDataDir"]==tmp+"/appdata"
        apps={a["id"]:a for a in catalog["apps"]}
        assert len(apps)>=111
        for a in apps.values():
            assert "image: "+a["image"]+"\n" in a["composeYaml"]
            subprocess.run(["docker","compose","-p","catalogcheck","-f","-","config","-q"],
                input=a["composeYaml"],env={**os.environ,"KIDEA_POSTGRES_PASSWORD":"validation-only","KIDEA_SECRET":"validation-only"},text=True,check=True)
        print("Validated",len(apps),"Compose files",flush=True)
        failed=[]
        for key in sys.argv[2:] or [k for k,a in apps.items() if '@sha256:' not in a['image']]:
            try:
                test(apps[key])
            except Exception as e:
                print("FAIL",key,repr(e),flush=True)
                failed.append(key)
        if failed:
            sys.exit("Failed: "+str(failed))
    finally:
        daemon.terminate()
        daemon.wait(timeout=15)

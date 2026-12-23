"""Real Compose smoke tests for pinned catalog images, with a local Trivy inventory."""
import json, os, platform, secrets, sys, time, subprocess as sp, tempfile, socket, concurrent.futures, threading, pathlib, hashlib, re, urllib.request, urllib.error
from pathlib import Path
raw_args=sys.argv[1:]
core_only='--core-only' in raw_args
pos_args=[a for a in raw_args if a!='--core-only']
root=Path(pos_args[0]).resolve()
app_filters=pos_args[1:]
scanner=root/'trivy'
assert scanner.is_file() and (root/'cache/db/trivy.db').is_file()
out=Path("catalog/reports");out.mkdir(exist_ok=True)
apps=json.loads(Path('kidead/internal/apps/bundled/catalog.json').read_text())['apps']
core_ids=set()
idx_path=Path('kidead/internal/apps/bundled/verification_index.json')
if idx_path.is_file():
    core_ids=set(json.loads(idx_path.read_text()).get('coreAppIds',[]))
machine=platform.machine().lower()
host_arch='arm64' if machine in ('arm64','aarch64') else ('amd64' if machine in ('x86_64','amd64') else machine)
env={**os.environ,'KIDEA_SECRET':secrets.token_hex(32),'COMPOSE_ANSI':'never','TMPDIR':'/var/tmp'}
def run(*args,timeout=120,check=True):
    p=sp.run(args,text=True,env=env,stdout=sp.PIPE,stderr=sp.STDOUT,timeout=timeout)
    if check and p.returncode:raise RuntimeError(p.stdout[-420:].replace(env['KIDEA_SECRET'],'***'))
    return p.stdout.strip()
def digest(app):
    return hashlib.sha256(app['composeYaml'].encode()).hexdigest()
def valid(a):
    cfg=json.loads(run('docker','compose','-p','kcheck','-f',str(a),'config','--format','json'))
    assert len(cfg['services'])==1
    svc=cfg['services']['app']
    assert not any(k in svc for k in ['privileged','devices','cap_add','network_mode','pid','build','env_file','ipc'])
    assert 'no-new-privileges:true' in svc['security_opt']
    assert all(v['type']=='volume' for v in svc.get('volumes',[]))
    assert all(p['host_ip']=='127.0.0.1' for p in svc['ports'])
lock=threading.Lock()
def test(app):
    k=app['id'];image=app['image'];report=out/(k+'.json')
    if report.exists() and not app_filters and not core_only:
        prev=json.loads(report.read_text())
        if prev.get('ready') and prev.get('manifest')==digest(app):return
    assert re.fullmatch('[a-z0-9-]+',k) and re.fullmatch(r'[a-z0-9./_-]+:[\w.-]+@sha256:[0-9a-f]{64}',image),image
    repo=image.split(':')[0]; ref=repo+'@'+image.split('@')[1]
    project='kcheck-'+k+'-'+secrets.token_hex(5)
    rec=dict(image=image,manifest=digest(app),arch=host_arch,templateOrigin='kidea-curated',serviceReadiness='unverified',userFlowStatus='pending-e2e',ready=False)
    with tempfile.TemporaryDirectory(dir='/var/tmp') as d:
        file=Path(d)/'compose.yaml';file.write_text(app['composeYaml'])
        c=['docker','compose','-p',project,'-f',str(file)]
        pulled=False;started=False
        try:
            valid(file);rec['compose']=True
            if int(run('df','-B1','--output=avail','/').splitlines()[-1])<5000000000:raise RuntimeError('space')
            existed=sp.run(['docker','image','inspect',ref],stdout=sp.DEVNULL,stderr=sp.DEVNULL).returncode==0
            print('Pull',k,flush=True)
            for attempt in range(3):
                try:
                    run('docker','pull','-q',image,timeout=5400)
                    break
                except (RuntimeError, sp.TimeoutExpired) as pull_err:
                    msg=str(pull_err).lower()
                    if attempt<2 and any(t in msg for t in ('timeout','eof','connection reset','temporary failure')):
                        time.sleep(5)
                        continue
                    raise
            pulled=True
            rec['pulled']=True
            with lock:
                scan=Path(d)/'scan.json'
                run(str(scanner),'image','--cache-dir',str(root/'cache'),'--skip-db-update','--skip-java-db-update','--offline-scan','--scanners','vuln','--image-src','docker','--no-progress','--severity','HIGH,CRITICAL','--format','json','--output',str(scan),ref,timeout=420)
                data=json.loads(scan.read_text())
                vulns=[v for r in data.get('Results',[]) for v in r.get('Vulnerabilities',[])]
                rec['scan']={sev:len({v['VulnerabilityID'] for v in vulns if v['Severity']==sev}) for sev in ['HIGH','CRITICAL']}
                rec['advisories']=sorted({v['VulnerabilityID'] for v in vulns})
                rec['fixableCritical']=sorted({v['VulnerabilityID'] for v in vulns if v['Severity']=='CRITICAL' and v.get('FixedVersion')})
                rec['targets']=len(data.get('Results',[]))
                rec['scannedAt']=data.get('CreatedAt')
                (root/(k+'.json')).write_bytes(scan.read_bytes())
                started=True
                run(*c,'up','--pull','never','-d')
                cid=run(*c,'ps','-aq')
                for attempt in range(36):
                    time.sleep(2)
                    status=run('docker','inspect','-f','{{.State.Status}} {{.RestartCount}}',cid)
                    if int(status.split()[-1])>1:break
                    if not status.startswith('running'):continue
                    try:
                        if app['scheme']=='tcp':
                            with socket.create_connection(('127.0.0.1',app['port']),timeout=3) as sock:
                                sock.settimeout(.6)
                                try:
                                    if sock.recv(1)==b'':continue
                                except socket.timeout:pass
                            resp='TCP'
                        else:
                            url='http://127.0.0.1:'+str(app['port'])+app['indexPath']
                            resp=run('curl','--max-time','4','-s','-o','/dev/null','-w','%{http_code}',url,check=False)
                            if not (resp.startswith(('2','3')) or resp in ['401','403','405'] or resp=='404' and k in ['wiremock','mockserver','otel']):continue
                        time.sleep(4)
                        if run('docker','inspect','-f','{{.State.Running}} {{.RestartCount}}',cid)=='true 0':
                            rec['ready']=True;rec['serviceReadiness']='verified-smoke';rec['response']=resp;break
                    except OSError:pass
                if not rec['ready']:
                    rec['error']='Not ready: '+status
                    (root/(k+'.log')).write_text(run(*c,'logs','--tail','40',check=False).replace(env['KIDEA_SECRET'],'***'))
        except Exception as err:
            rec['error']=str(err)[-450:]
        finally:
            if started:run(*c,'down','-v','--timeout','5',timeout=70)
            if pulled and not existed:
                run('docker','image','rm',ref,check=False)
            report.write_text(json.dumps(rec,indent=2)+'\n')
            print(k,rec.get('ready'),rec.get('scan'),str(rec.get('error',''))[-95:],flush=True)
selected=[a for a in apps if (not core_only or a['id'] in core_ids) and (not app_filters or a['id'] in app_filters)]
with concurrent.futures.ThreadPoolExecutor(3) as pool:list(pool.map(test,sorted(selected,key=lambda a:a['ramEstimateMB'])))

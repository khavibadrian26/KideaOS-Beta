"""Resolve publisher tags to immutable manifest digests. Run from the project root."""
from pathlib import Path
import html.parser, urllib.request as u, urllib.parse as p, json, re, concurrent.futures, sys, os
base=Path('catalog')
cache=Path(os.environ.get('TEMP','/tmp'))/'kidea-catalog-resolver'
cache.mkdir(exist_ok=True)
def read(url,headers={},limit=4000000):
    with u.urlopen(u.Request(url,headers={'User-Agent':'KideaCatalog/1.0',**headers}),timeout=15) as f:
        return f.read(limit),f.url
def get(url,headers={}):return json.loads(read(url,headers)[0])
def release(repo):
    url='https://github.com/'+repo+'/releases/latest'
    with u.urlopen(u.Request(url,headers={'User-Agent':'KideaCatalog/1.0'}),timeout=15) as f:
        if '/tag/' not in f.url:return ''
        return p.unquote(f.url.split('/tag/')[-1])
def check(row):
    key,name,img,repo,site,*_=row
    path=cache/(key+'.json')
    if path.exists() and not sys.argv[1:]:return
    try:
        if img.startswith('ghcr.io/'):
            repoimg=img[8:]
            tag=release(repo)
            if not tag or re.search('alpha|beta|rc|nightly',tag,re.I):raise ValueError('unstable '+tag)
            token=get('https://ghcr.io/token?service=ghcr.io&scope=repository:'+repoimg+':pull')['token']
            headers={'Authorization':'Bearer '+token,'Accept':'application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.manifest.v1+json'}
            for t in dict.fromkeys([tag,tag.lstrip('v'),'v'+tag]):
                try:
                    with u.urlopen(u.Request('https://ghcr.io/v2/'+repoimg+'/manifests/'+t,headers=headers),timeout=15) as f:
                        digest=f.headers['Docker-Content-Digest']; doc=json.load(f)
                    arch=[i['platform']['architecture'] for i in doc['manifests'] if i['platform'].get('os')=='linux']
                    result=dict(tag=t,digest=digest,arch=arch,source='https://github.com/'+repo+'/releases/tag/'+tag)
                    break
                except Exception as err:last=err
            else:raise last
        else:
            url='https://hub.docker.com/v2/repositories/'+img+'/tags/'
            tags=get(url+'?page_size=100')['results']
            versions=[x for x in tags if re.fullmatch(r'v?\d+(?:\.\d+){1,4}(?:-(?:alpine|apache|community|bookworm|lts|management|slim|stable))?',x['name'])]
            latest=next((x for x in tags if x['name']=='latest'),None)
            if not latest:
                try:latest=get(url+'latest')
                except Exception:pass
            same=[x for x in versions if latest and latest.get('digest') and x.get('digest')==latest['digest']]
            exact=max(same,key=lambda v:(v['name'].split('-')[0].count('.'),'-' not in v['name']),default=None)
            src=url+'latest'
            if not exact:
                tag=release(repo)
                if not tag or re.search('alpha|beta|rc|nightly',tag,re.I):raise ValueError('release '+tag)
                for t in dict.fromkeys([tag,tag.lstrip('v'),'v'+tag]):
                    try:exact=get(url+t);break
                    except Exception:pass
                src='https://github.com/'+repo+'/releases/tag/'+tag
            if not exact:raise ValueError('no tag '+str([x['name'] for x in tags[:4]]))
            result=dict(tag=exact['name'],digest=exact['digest'],arch=[i['architecture'] for i in exact['images'] if i['os']=='linux'],size=exact.get('full_size'),source=src)
        if 'amd64' not in result['arch'] or not re.fullmatch('sha256:[0-9a-f]{64}',result['digest']):raise ValueError('arch or digest')
        path.write_text(json.dumps(result))
        print('OK',key,result['tag'],flush=True)
    except Exception as e:print('FAIL',key,str(e)[:100],flush=True)
def rows():
    return [l.split('|') for l in (base/'publishers.txt').read_text(encoding='utf8').splitlines() if l and not l.startswith('#')]
if __name__=='__main__':
    with concurrent.futures.ThreadPoolExecutor(6) as pool:
        list(pool.map(check,[row for row in rows() if not sys.argv[1:] or row[0] in sys.argv[1:]]))

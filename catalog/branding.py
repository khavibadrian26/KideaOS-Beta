"""Collect site icons from publisher sites. No third-party icon service."""
from resolve import *
class Icons(html.parser.HTMLParser):
    def __init__(self):
        super().__init__()
        self.urls=[]
    def handle_starttag(self,tag,attrs):
        a=dict(attrs)
        if tag=='link' and 'icon' in (a.get('rel') or '') and a.get('href'):
            self.urls.append(a['href'])
def kind(b):
    if b.startswith(b'\x89PNG\r\n\x1a\n') and b'IEND' in b:return 'png'
    if b.startswith(b'\x00\x00\x01\x00') and len(b)>100:return 'ico'
    if b'<svg' in b[:512] and not re.search(br'<(?:script|foreignObject|iframe|image|!entity)|\son\w+=|(?:href|src)=["\'](?!#)|@import|url\(\s*[^#]|javascript:',b,re.I):return 'svg'
def icon(row):
    key,_,_,repo,site,*_=row
    path=cache/(key+'.brand')
    if path.exists():return
    doc=Icons()
    home='https://'+site+'/'
    try:
        b,home=read(home,limit=900000)
        doc.feed(b.decode('utf8','ignore'))
    except Exception:pass
    for rel in list(dict.fromkeys(sorted(doc.urls,key=lambda x:('apple' not in x,'svg' not in x,'png' not in x))+['/favicon.ico']))[:7]:
        url=p.urljoin(home,rel)
        if not url.startswith('https://') or p.urlsplit(home).hostname!=p.urlsplit(url).hostname:continue
        try:
            b,final=read(url,limit=200001)
            ext=kind(b)
            if ext and len(b)<=200000 and final.startswith('https://'):
                (cache/(key+'.'+ext)).write_bytes(b)
                path.write_text(json.dumps(dict(url=final,ext=ext)))
                print(key,ext,flush=True);return
        except Exception:pass
    print("FAIL",key,flush=True)
if __name__=='__main__':
    with concurrent.futures.ThreadPoolExecutor(10) as pool:list(pool.map(icon,[r for r in rows() if not sys.argv[1:] or r[0] in sys.argv[1:]]))

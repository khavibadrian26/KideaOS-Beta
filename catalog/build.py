"""Build the Kidea bundle from verified registry and branding metadata."""
from resolve import *
import shutil, hashlib
dest=Path('kidead/internal/apps/bundled')
dest.mkdir(exist_ok=True)
# Each service uses its own project, isolated Docker network and named volumes.
include="""redis valkey mongo mariadb mysql adminer phpmyadmin couchdb influxdb clickhouse neo4j qdrant meilisearch typesense cassandra rabbitmq nats emqx zookeeper nginx httpd caddy traefik jetty drupal mediawiki redmine grafana prometheus alertmanager pushgateway blackbox-exporter node-exporter victoriametrics loki jaeger zipkin beszel changedetection statping jenkins verdaccio mailpit maildev wiremock mockserver plantuml drawio it-tools stirling-pdf gotenberg pdf-ding etherpad memos linkding shiori vikunja actual freshrss navidrome audiobookshelf kavita komga jellyseerr filebrowser syncthing sftpgo rustfs seaweedfs adguard technitium ntfy gotify apprise homepage homarr dashy homer nodered openhab homeassistant esphome zigbee2mqtt mealie homebox trilium silverbullet flatnotes nocodb metabase whoami pocket-id pairdrop microbin wakapi itdog bentopdf cyberchef shlink shlink-web pgadmin redisinsight otel statsd snmp vlogs vtraces dumbpad dumbassets kitchenowl roundcube freshping synesthesia karakeep cloudbeaver linkstack mini""".split()
include += 'gramps forgejo-alt echo-server swagger swagger-editor redoc code-server influx-chronograf kapacitor graphite-exporter consul-exporter postgres-exporter nginx-exporter json-exporter memcached-exporter influx-exporter cadence grafana-pyroscope inbucket mailcatcher element speedtest-alt music metube wallos octoprint stirling-sign'.split()
tcp=set("redis valkey mongo mariadb mysql cassandra rabbitmq nats zookeeper".split())
extra={'mailpit':[1025],'maildev':[1025],'syncthing':[22000],'sftpgo':[2022],'rustfs':[9000],'audiobookshelf':[],'emqx':[1883],'jaeger':[4318],'statsd':[9125],'neo4j':[7687],'shlink':[],'adguard':[80],'technitium':[]}
more={'drupal':['/var/www/html/modules','/var/www/html/themes'],'linkding':[],'audiobookshelf':['/metadata','/audiobooks'],'filebrowser':['/config','/database'],'navidrome':['/music'],'adguard':['/opt/adguardhome/work'],'synesthesia':['/app/config'],'kavita':['/books'],'komga':['/data'],'redmine':['/usr/src/redmine/sqlite'],'vikunja':['/db'],'kitchenowl':[],'mealie':[]}
commands={'ntfy':['serve'],'traefik':['--entryPoints.web.address=:80','--ping=true','--ping.entrypoint=web'],'seaweedfs':['server','-dir=/data','-ip=localhost'],'miniserve':['/data']}
paths={'qdrant':'/dashboard','traefik':'/ping','victoriametrics':'/vmui/','vlogs':'/select/vmui/','vtraces':'/select/jaeger/','adguard':'/','loki':'/ready','shlink':'/rest/health','influxdb':'/','clickhouse':'/play','pushgateway':'/','node-exporter':'/metrics','statsd':'/metrics','otel':'/v1/traces','shiori':'/'}
def collect():
    extra.update({'inbucket':[2500], 'mailcatcher':[1025], 'graphite-exporter':[9109], 'influx-exporter':[9122]})
    paths.update({k:'/metrics' for k in include if k.endswith('-exporter') and k!='blackbox-exporter'})
    paths.update({'kapacitor':'/kapacitor/v1/ping','grafana-pyroscope':'/ready'})
    apps=[]; old={}; brands={}; used=set()
    for idx,row in enumerate(rows()):
        k,name,img,repo,site,port,cat,summary,mount,env=(row+['',''])[:10]
        if k not in include and cat!='Existing':continue
        meta=cache/(k+'.json');icon=cache/(k+'.brand')
        if not meta.exists() or not icon.exists():
            print("Missing",k);continue
        m=json.loads(meta.read_text()); b=json.loads(icon.read_text())
        assert re.fullmatch('[a-z0-9-]+',k) and k not in used
        used.add(k)
        filename=k+'.'+b['ext']
        shutil.copyfile(cache/filename,dest/filename)
        logo='/catalog-icons/'+filename
        brands[k]=dict(website='https://'+site,logo=b['url'],sha256=hashlib.sha256((dest/filename).read_bytes()).hexdigest(),release=m['source'])
        if cat=='Existing':
            old[k]=logo
            continue
        image=img.removeprefix('library/')+':'+m['tag']+'@'+m['digest']
        assert re.fullmatch(r'[A-Za-z0-9./_-]+:[\w.-]+@sha256:[0-9a-f]{64}',image)
        host=21000+idx*5
        volumes=([mount] if mount and mount!='-' else [])+more.get(k,[])
        ports=list(dict.fromkeys([int(port)]+extra.get(k,[])))
        yaml='services:\n  app:\n    image: '+image+'\n    restart: unless-stopped\n    security_opt:\n      - no-new-privileges:true\n    pids_limit: 512\n    logging:\n      driver: json-file\n      options:\n        max-size: "10m"\n        max-file: "3"\n    ports:\n'
        for n,cp in enumerate(ports):
            proto='/udp' if k=='statsd' and n else ''
            yaml+=f'      - "127.0.0.1:{host+n}:{cp}{proto}"\n'
        if k in commands:yaml+='    command: '+json.dumps(commands[k])+'\n'
        extra_env={}
        if k=='homepage':
            env=''
            extra_env['HOMEPAGE_ALLOWED_HOSTS']=f'localhost:{host},127.0.0.1:{host}'
        if k=='homebox':env='HBOX_AUTH_API_KEY_PEPPER=SECRET'
        if k=='pdf-ding':env+=',HOST_NAME=127.0.0.1'
        if k=='vikunja':env+=f',VIKUNJA_DATABASE_PATH=/db/vikunja.db,VIKUNJA_SERVICE_PUBLICURL=http://localhost:{host}/'
        if k=='linkding':env='LD_SUPERUSER_NAME=admin,LD_SUPERUSER_PASSWORD=SECRET'
        if k=='mariadb':env+=',MARIADB_DATABASE=kidea'
        if k=='mongo':env='MONGO_INITDB_ROOT_USERNAME=admin,MONGO_INITDB_ROOT_PASSWORD=SECRET'
        if k in ['redis','valkey']:yaml+='    command: ["'+k+'-server", "--requirepass", "'+'$'+'{KIDEA_SECRET:?missing secret}"]\n'
        env_pairs=[part.split('=',1) for part in env.split(',') if part]+list(extra_env.items())
        if env_pairs:
            yaml+='    environment:\n'
            for key,val in env_pairs:
                yaml+=f'      {key}: '+json.dumps(val.replace('SECRET','$'+'{KIDEA_SECRET:?missing secret}'))+'\n'
        if volumes:
            yaml+='    volumes:\n'+''.join(f'      - data{i}:{v}\n' for i,v in enumerate(volumes))
            yaml+='volumes:\n'+''.join(f'  data{i}: {{}}\n' for i in range(len(volumes)))
        tips='Akses lokal melalui '+('klien TCP' if k in tcp else 'localhost')+'. '
        if 'KIDEA_SECRET' in yaml:tips+='Rahasia unik dibuat saat instalasi. Admin server dapat membaca KIDEA_SECRET di apps/'+k+'/.env dalam direktori data KideaOS. '
        if volumes:tips+='Data berada di volume Docker proyek '+k+'. '
        if len(ports)>1:tips+='Port tambahan '+', '.join(str(host+n)+' → '+str(cp) for n,cp in enumerate(ports) if n)+'. '
        heavy=k in 'cassandra clickhouse neo4j jenkins metabase openhab komga plantuml drawio stirling-pdf gotenberg cloudbeaver homeassistant esphome karakeep'.split()
        ram=1024 if heavy else 512 if (m.get('size') or 0)>150000000 else 256 if (m.get('size') or 0)>65000000 else 128
        apps.append(dict(id=k,name=name,category=cat,tagline=summary,description=summary+' Versi '+m['tag']+'. Situs proyek: https://'+site,developer='Docker Official Images' if img.startswith('library/') else img.rsplit('/',1)[0],author=repo,iconUrl=logo,icon='box',accent='#2872c7',image=image,port=host,ramEstimateMB=ram,installed=False,status='available',composeYaml=yaml,recentLogs=[],updatedAt='',storeId='kidea-official',trustTier='official',scheme='tcp' if k in tcp else 'http',indexPath=paths.get(k,'/'),architectures=sorted(set(m['arch'])&{'amd64','arm64'}),tipsBeforeInstall=tips.strip(),beginnerTip=tips.strip()))
    (dest/'catalog.json').write_text(json.dumps(dict(apps=apps,icons=old),indent=2,ensure_ascii=False)+'\n',encoding='utf8')
    (base/'sources.json').write_text(json.dumps(brands,indent=2)+'\n')
    print(len(apps),'new',len(old),'original icons')
if __name__=='__main__':collect()

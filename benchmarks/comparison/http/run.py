import argparse, json, pathlib, subprocess, time, urllib.request, urllib.parse, hashlib, sys, os, tarfile
P=pathlib.Path
root=P(__file__).resolve().parents[3]; os.chdir(root)
parser=argparse.ArgumentParser(); parser.add_argument('--engines',nargs='+',choices=['searchgo','meili','typesense','elastic'],default=['searchgo','meili','typesense','elastic']); parser.add_argument('--resume'); args=parser.parse_args()
out=P(args.resume).resolve() if args.resume else root/'benchmarks/results/linux'/('phase-b-'+time.strftime('%Y%m%d-%H%M%S'));out.mkdir(parents=True,exist_ok=True)
corpus=root/'data/benchmarks/shared/ag-news-tokens.jsonl'; assert hashlib.sha256(corpus.read_bytes()).hexdigest()=='7c6ea15d65e2bb967b464ab44929462d21751d7929c386cbdc533a5638bf97d9'
docs=[{'id':str(d['id']),'body':' '.join(d['tokens'])} for d in map(json.loads,corpus.open())]; assert len(docs)==60000
queries=[(m,q,int(n)) for m,q,n in (l.rstrip('\n').split('\t') for l in (root/'data/benchmarks/shared/queries.tsv').open()) if m=='and'];assert len(queries)==10
key='searchgo-local-benchmark-key'; docker=['sudo','docker']; subprocess.run(['sudo','-v'],check=True)
load=out/'load';subprocess.run(['go','build','-o',str(load),str(P(__file__).with_name('load.go'))],check=True)
def req(url,method='GET',data=None,headers=None,raw=False):
    h=dict(headers or {}); b=None
    if data is not None:
        b=data if isinstance(data,bytes) else json.dumps(data).encode(); h.setdefault('Content-Type','application/json')
    with urllib.request.urlopen(urllib.request.Request(url,data=b,headers=h,method=method),timeout=180) as r:
        x=r.read();return x if raw else json.loads(x)
def wait(fn,seconds=180):
    end=time.monotonic()+seconds
    while time.monotonic()<end:
        try:
            x=fn()
            if x:return x
        except (OSError,ValueError):pass
        time.sleep(.5)
    raise RuntimeError('readiness timeout')
def task(base,t):
    uid=t['taskUid']; end=time.monotonic()+600
    while time.monotonic()<end:
        s=req(base+'/tasks/'+str(uid)); state=s['status']
        if state=='succeeded':return
        if state in ('failed','canceled'):raise RuntimeError(str(s))
        time.sleep(.25)
    raise RuntimeError('task timeout')
def cmd(a):return subprocess.check_output(a,text=True,stderr=subprocess.STDOUT).strip()
def logline(f,**kw): print(json.dumps(kw),file=f,flush=True);print(kw,flush=True)
for engine in args.engines:
    if (out/(engine+'.done')).exists(): print('skip completed',engine);continue
    name='searchgo-bench-'+engine+'-'+str(os.getpid()); proc=None; started=False
    with (out/(engine+'.log')).open('w') as f,(out/(engine+'-server.log')).open('w') as srv:
        try:
            start=time.monotonic(); h={}
            if engine=='searchgo':
                base='http://127.0.0.1:18080';proc=subprocess.Popen([str(root/'bin/searchgo-server'),'-index','data/index/ag-news.sgidx','-addr','127.0.0.1:18080','-max-concurrent-searches','64'],stdout=srv,stderr=srv);wait(lambda:req(base+'/ready'));assert proc.poll() is None
            else:
                port,internal,image,extra={'meili':(17700,7700,'getmeili/meilisearch:v1.15.0',['-e','MEILI_ENV=development']),'typesense':(18108,8108,'typesense/typesense:29.0',['--mount','type=volume,destination=/data']),'elastic':(19200,9200,'docker.elastic.co/elasticsearch/elasticsearch:9.2.0',['-e','discovery.type=single-node','-e','xpack.security.enabled=false','-e','ES_JAVA_OPTS=-Xms1g -Xmx1g'])}[engine];base=f'http://127.0.0.1:{port}'
                a=docker+['run','-d','--name',name,'-p',f'127.0.0.1:{port}:{internal}']+extra+[image]
                if engine=='typesense':a+=['--data-dir=/data','--api-key='+key]
                cmd(a);started=True;wait(lambda:req(base+('/' if engine=='elastic' else '/health')),300)
            logline(f,engine=engine,ready_seconds=time.monotonic()-start)
            start=time.monotonic()
            if engine=='meili':
                task(base,req(base+'/indexes','POST',{'uid':'bench','primaryKey':'id'}));task(base,req(base+'/indexes/bench/settings','PATCH',{'searchableAttributes':['body'],'displayedAttributes':['id'],'typoTolerance':{'enabled':False},'prefixSearch':'disabled','stopWords':[],'pagination':{'maxTotalHits':60000}}));task(base,req(base+'/indexes/bench/documents','POST',docs));assert req(base+'/indexes/bench/stats')['numberOfDocuments']==60000
            elif engine=='typesense':
                h={'X-TYPESENSE-API-KEY':key};req(base+'/collections','POST',{'name':'bench','fields':[{'name':'body','type':'string'}]},h)
                for i in range(0,len(docs),5000):
                    b='\n'.join(map(json.dumps,docs[i:i+5000])).encode();result=req(base+'/collections/bench/documents/import?action=create','POST',b,{**h,'Content-Type':'text/plain'},True);rows=list(map(json.loads,result.splitlines()));assert len(rows)==len(docs[i:i+5000]) and all(r['success'] for r in rows),str(rows[:2])
                assert req(base+'/collections/bench',headers=h)['num_documents']==60000
            elif engine=='elastic':
                req(base+'/bench','PUT',{'settings':{'number_of_shards':1,'number_of_replicas':0,'refresh_interval':'-1'},'mappings':{'properties':{'body':{'type':'text','analyzer':'whitespace','index_options':'freqs'},'id':{'type':'keyword','index':False}}}})
                for i in range(0,len(docs),5000):
                    b=''.join(json.dumps({'index':{'_index':'bench','_id':d['id']}})+'\n'+json.dumps(d)+'\n' for d in docs[i:i+5000]).encode();r=req(base+'/_bulk','POST',b,{'Content-Type':'application/x-ndjson'});assert not r['errors']
                req(base+'/bench/_refresh','POST');assert req(base+'/bench/_count')['count']==60000
            else: assert req(base+'/stats')['documents']==60000
            logline(f,engine=engine,index_ingest_seconds=None if engine=='searchgo' else time.monotonic()-start)
            for profile in ['strict','native']:
                workload=[]; mismatches=0
                for mode,q,n in queries:
                    method='GET';data=None;hh=dict(h)
                    if engine=='searchgo': url=base+'/search?'+urllib.parse.urlencode({'q':q,'mode':'and','k':10,'rank':'bm25','exact_count':'true'})
                    elif engine=='meili':
                        url=base+'/indexes/bench/search';method='POST';data={'q':q,'page':1,'hitsPerPage':10,'matchingStrategy':'all' if profile=='strict' else 'last','attributesToRetrieve':['id']}
                    elif engine=='typesense':
                        params={'q':q,'query_by':'body','per_page':10,'include_fields':'id','highlight_fields':'none'}
                        if profile=='strict':params.update(prefix='false',num_typos=0,drop_tokens_threshold=0,split_join_tokens='off')
                        url=base+'/collections/bench/documents/search?'+urllib.parse.urlencode(params)
                    else:
                        url=base+'/bench/_search?request_cache=false';method='POST';data={'size':10,'track_total_hits':True,'_source':['id'],'query':{'match':{'body':{'query':q,'operator':'and' if profile=='strict' else 'or'}}}}
                    r=req(url,method,data,hh); count={'searchgo':lambda:r['total_matches'],'meili':lambda:r['totalHits'],'typesense':lambda:r['found'],'elastic':lambda:r['hits']['total']['value']}[engine]();exact= r.get('total_matches_exact',True) if engine=='searchgo' else (r['hits']['total']['relation']=='eq' if engine=='elastic' else None)
                    mismatches+=count!=n or exact is False; logline(f,profile=profile,query=q,expected=n,observed=count,exact_flag=exact)
                    workload.append({'URL':url,'Method':method,'Body':json.dumps(data) if data is not None else '', 'Headers':{**hh,'Content-Type':'application/json'},'Expected':n,'Query':q})
                logline(f,profile=profile,mismatches=mismatches)
                p=out/(engine+'-'+profile+'.json');p.write_text(json.dumps(workload));subprocess.run([str(load),str(p)],stdout=f,stderr=f,check=True)
            if started:
                logline(f,container_stats=cmd(docker+['stats','--no-stream','--format','{{json .}}',name]));pid=int(cmd(docker+['inspect','-f','{{.State.Pid}}',name])); logline(f,container_rootfs=cmd(docker+['inspect','--size','-f','{{.SizeRw}}',name]));
            else:pid=proc.pid;logline(f,index_bytes=(root/'data/index/ag-news.sgidx').stat().st_size)
            try:logline(f,smaps_rollup=cmd(['sudo','cat',f'/proc/{pid}/smaps_rollup']))
            except subprocess.CalledProcessError as e:logline(f,memory_error=str(e))
            (out/(engine+'.done')).touch()
        except Exception as e:logline(f,error=repr(e));print('FAILED',engine,repr(e),file=sys.stderr)
        finally:
            if started:
                subprocess.run(docker+['logs',name],stdout=srv,stderr=srv);subprocess.run(docker+['rm','-fv',name],stdout=srv,stderr=srv)
            if proc is not None:
                proc.terminate();proc.wait(timeout=30)
archive=out.with_suffix('.tar.gz')
with tarfile.open(archive,'w:gz') as t:
    for p in out.iterdir():
        if p.suffix in ('.log','.json','.done'):t.add(p,arcname=out.name+'/'+p.name)
print('Results:',archive);print('Resume directory:',out);print('Completed:',[e for e in args.engines if (out/(e+'.done')).exists()])

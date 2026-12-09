import csv, math, sys
from pathlib import Path
ids=dict(line.rstrip('\n').split('\t',1) for line in open(sys.argv[1]))
rels={}
for row in csv.DictReader(open(sys.argv[2]),delimiter='\t'):
    q,d,g=list(row.values()); rels.setdefault(q,{})[d]=int(g)
seen=set(); sums=[0.,0.,0.]
for line in open(sys.argv[3]):
    if not line.startswith('hits\t'): continue
    _,q,h=line.rstrip('\n').split('\t');
    if q not in rels: continue
    assert q not in seen; seen.add(q)
    relevant={d:g for d,g in rels[q].items() if g>0}; hits=[ids[x] for x in h.split(',') if x]; assert len(set(hits))==len(hits)
    dcg=lambda grades:sum((2**g-1)/math.log2(i+2) for i,g in enumerate(grades))
    n=dcg([relevant.get(d,0) for d in hits[:10]])/dcg(sorted(relevant.values(),reverse=True)[:10]); m=next((1/(i+1) for i,d in enumerate(hits[:10]) if d in relevant),0); r=sum(d in relevant for d in hits[:100])/len(relevant)
    print(f'query={q} ndcg10={n:.9f} mrr10={m:.9f} recall100={r:.9f}')
    sums=[a+b for a,b in zip(sums,[n,m,r])]
assert seen==set(rels), (len(seen),len(rels))
print('queries=',len(seen),'ndcg10,mrr10,recall100=',[v/len(seen) for v in sums])

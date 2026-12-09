import java.nio.file.*;
import java.util.*;
import java.util.concurrent.*;
import org.apache.lucene.analysis.core.WhitespaceAnalyzer;
import org.apache.lucene.document.*;
import org.apache.lucene.index.*;
import org.apache.lucene.search.*;
import org.apache.lucene.search.similarities.BM25Similarity;
import org.apache.lucene.store.*;

public class PhaseA {
    record Work(String mode, String text, int expected, Query query) {}
    static volatile long sink;
    static Query query(String text, String mode) {
        if (text.isBlank()) return new MatchNoDocsQuery();
        var terms = new LinkedHashSet<>(Arrays.asList(text.split("\\s+")));
        if (terms.size()==1) return new TermQuery(new Term("body",terms.iterator().next()));
        var b = new BooleanQuery.Builder();
        for (String term:terms) b.add(new TermQuery(new Term("body",term)),mode.equals("and")?BooleanClause.Occur.MUST:BooleanClause.Occur.SHOULD);
        return b.build();
    }
    static TopDocs run(IndexSearcher s, Work w, boolean exact, int k) throws Exception {
        var r=s.search(w.query(),new TopScoreDocCollectorManager(k,exact?Integer.MAX_VALUE:1000));
        if(exact && (r.totalHits.value()!=w.expected() || r.totalHits.relation()!=TotalHits.Relation.EQUAL_TO)) throw new IllegalStateException(w.toString());
        if(w.expected()>=0 && r.scoreDocs.length!=Math.min(k,w.expected())) throw new IllegalStateException("hit length");
        return r;
    }
    static double ms(long ns){return ns/1e6;}
    public static void main(String[] args) throws Exception {
        String action=args[0]; Path corpus=Path.of(args[1]), queries=Path.of(args[2]), path=Path.of(args[3]);
        if(action.equals("build")) {
            var lines=Files.readAllLines(corpus); long start=System.nanoTime(); Files.createDirectory(path);
            try(var dir=FSDirectory.open(path); var analyzer=new WhitespaceAnalyzer(); var writer=new IndexWriter(dir,new IndexWriterConfig(analyzer).setOpenMode(IndexWriterConfig.OpenMode.CREATE).setRAMBufferSizeMB(64))) {
                var type=new FieldType(); type.setTokenized(true); type.setIndexOptions(IndexOptions.DOCS_AND_FREQS); type.freeze();
                for(String line:lines){var p=line.split("\t",2); var d=new Document(); d.add(new Field("body",p[1],type)); d.add(new StoredField("id",Integer.parseInt(p[0]))); writer.addDocument(d);}
                writer.commit();
            }
            long elapsed=System.nanoTime()-start; long bytes; try(var paths=Files.walk(path)){bytes=paths.filter(Files::isRegularFile).mapToLong(p->{try{return Files.size(p);}catch(Exception e){throw new RuntimeException(e);}}).sum();}
            System.out.printf("engine=Lucene docs=%d build_ms=%.6f index_bytes=%d%n",lines.size(),ms(elapsed),bytes); return;
        }
        long start=System.nanoTime();
        try(var dir=FSDirectory.open(path);var reader=DirectoryReader.open(dir)){
            var s=new IndexSearcher(reader);s.setSimilarity(new BM25Similarity(1.2f,0.75f));s.setQueryCache(null);
            System.out.printf("engine=Lucene open_ms=%.6f docs=%d%n",ms(System.nanoTime()-start),reader.numDocs());
            if(action.equals("relevance")){
                for(String line:Files.readAllLines(queries)){var p=line.split("\t",2);var r=s.search(query(p[1],"or"),100);var ids=new StringJoiner(",");for(var h:r.scoreDocs)ids.add(s.storedFields().document(h.doc).getField("id").numericValue().toString());System.out.println("hits\t"+p[0]+"\t"+ids);}
                return;
            }
            var work=new ArrayList<Work>();for(String line:Files.readAllLines(queries)){var p=line.split("\t");var w=new Work(p[0],p[1],Integer.parseInt(p[2]),query(p[1],p[0]));run(s,w,true,10);work.add(w);}if(work.size()!=20)throw new IllegalStateException();
            for(boolean exact:new boolean[]{true,false}){
                for(var w:work){long end=System.nanoTime()+1_000_000_000L;while(System.nanoTime()<end)sink+=run(s,w,exact,10).scoreDocs.length;}
                System.out.println("memory engine=Lucene exact="+exact+"\n"+Files.readString(Path.of("/proc/self/smaps_rollup")));
                for(var w:work)for(int round=1;round<=5;round++){
                    long n=0;long begin=System.nanoTime();do{for(int i=0;i<64;i++)sink+=run(s,w,exact,10).scoreDocs.length;n+=64;}while(System.nanoTime()-begin<2_000_000_000L);long elapsed=System.nanoTime()-begin;
                    System.out.printf("benchmark engine=Lucene exact=%b mode=%s query=\"%s\" round=%d operations=%d ns_op=%.3f qps=%.3f%n",exact,w.mode(),w.text(),round,n,(double)elapsed/n,n*1e9/elapsed);
                }
                for(int workers:new int[]{1,4,12,24,48})try(var pool=Executors.newFixedThreadPool(workers)){
                    for(int round=1;round<=5;round++){
                        var ready=new CountDownLatch(workers);var gate=new CountDownLatch(1);var tasks=new ArrayList<Future<long[]>>();
                        for(int w=0;w<workers;w++){final int offset=w;tasks.add(pool.submit(()->{long[] times=new long[2000];long sum=0;ready.countDown();gate.await();for(int i=0;i<times.length;i++){long begin=System.nanoTime();var result=run(s,work.get((i+offset)%work.size()),exact,10);times[i]=System.nanoTime()-begin;sum+=result.scoreDocs.length;}sink=sum;return times;}));}
                        ready.await();long begin=System.nanoTime();gate.countDown();long[] times=new long[workers*2000];int pos=0;for(var task:tasks){var a=task.get();System.arraycopy(a,0,times,pos,a.length);pos+=a.length;}long elapsed=System.nanoTime()-begin;Arrays.sort(times);long zeros=Arrays.stream(times).filter(x->x==0).count();int n=times.length;
                        System.out.printf("mixed engine=Lucene exact=%b workers=%d round=%d samples=%d qps=%.3f p50_ns=%d p95_ns=%d p99_ns=%d max_ns=%d zeros=%d%n",exact,workers,round,n,n*1e9/elapsed,times[(n*50+99)/100-1],times[(n*95+99)/100-1],times[(n*99+99)/100-1],times[n-1],zeros);
                    }
                }
            }
        }
    }
}

use super::*;
use std::sync::Barrier;

pub fn run() -> Result<(), Box<dyn Error>> {
    let args: Vec<String> = std::env::args().collect();
    if args.len() != 5 { return Err("usage: phase-a <build|bench|relevance> <corpus> <queries> <index>".into()); }
    let action = &args[1];
    let path = Path::new(&args[4]);
    if action == "build" {
        let records: Vec<Record> = BufReader::new(File::open(&args[2])?).lines().map(|l| -> Result<Record, Box<dyn Error>> { Ok(serde_json::from_str(&l?)?) }).collect::<Result<_,_>>()?;
        let mut b = Schema::builder();
        let id = b.add_u64_field("id", FAST);
        let body = b.add_text_field("body", TextOptions::default().set_indexing_options(TextFieldIndexing::default().set_tokenizer("shared").set_index_option(IndexRecordOption::WithFreqs)));
        let start = Instant::now();
        fs::create_dir(path)?;
        let index = Index::create_in_dir(path, b.build())?;
        index.tokenizers().register("shared", WhitespaceTokenizer::default());
        let mut writer = index.writer_with_num_threads(1, 64_000_000)?;
        for r in &records { writer.add_document(doc!(id => r.id, body => r.tokens.join(" ")))?; }
        writer.commit()?;
        writer.wait_merging_threads()?;
        println!("engine=Tantivy docs={} build_ms={:.6} index_bytes={}",records.len(),start.elapsed().as_secs_f64()*1000.0,directory_size(path)?);
        return Ok(());
    }
    let start = Instant::now();
    let index = Index::open_in_dir(path)?;
    let reader = index.reader()?;
    let searcher = reader.searcher();
    println!("engine=Tantivy open_ms={:.6} docs={}",start.elapsed().as_secs_f64()*1000.0,searcher.num_docs());
    let body = index.schema().get_field("body")?;
    if action == "relevance" {
        for line in BufReader::new(File::open(&args[3])?).lines() {
            let line = line?;
            let (qid, text) = line.split_once('\t').ok_or("invalid query")?;
            let query = make_query(body,text,"or");
            let hits = searcher.search(query.as_ref(), &TopDocs::with_limit(100))?;
            let mut ids = Vec::new();
            for (_, addr) in hits {
                let col = searcher.segment_reader(addr.segment_ord).fast_fields().u64("id")?;
                ids.push(col.first(addr.doc_id).ok_or("missing id")?.to_string());
            }
            println!("hits\t{}\t{}",qid,ids.join(","));
        }
        return Ok(());
    }
    if action != "bench" { return Err("unknown action".into()); }
    let mut work = Vec::new();
    for line in BufReader::new(File::open(&args[3])?).lines() {
        let line = line?;
        let p: Vec<_> = line.split('\t').collect();
        let w = Workload { mode:p[0].into(),text:p[1].into(),expected:p[2].parse()?,query:make_query(body,p[1],p[0]) };
        execute(&searcher,&w,true)?;
        work.push(w);
    }
    assert_eq!(work.len(),20);
    for exact in [true,false] {
        for w in &work { for _ in 0..100 { execute(&searcher,w,exact)?; } }
        println!("memory engine=Tantivy exact={}\n{}",exact,fs::read_to_string("/proc/self/smaps_rollup")?);
        for workers in [1usize,4,12,24,48] {
            for round in 1..=5 {
                let barrier = Barrier::new(workers+1);
                let (elapsed,mut samples) = std::thread::scope(|scope| {
                    let mut handles = Vec::new();
                    for worker in 0..workers {
                        let barrier = &barrier;
                        let work = &work;
                        let searcher = &searcher;
                        handles.push(scope.spawn(move || {
                            let mut samples = Vec::with_capacity(2000);
                            barrier.wait();
                            for i in 0..2000 {
                                let s = Instant::now();
                                execute(searcher,&work[(i+worker)%work.len()],exact).unwrap();
                                samples.push(s.elapsed().as_nanos() as u64);
                            }
                            samples
                        }));
                    }
                    let start = Instant::now();
                    barrier.wait();
                    let samples: Vec<u64> = handles.into_iter().flat_map(|h|h.join().unwrap()).collect();
                    (start.elapsed(),samples)
                });
                samples.sort_unstable();
                let n=samples.len();
                let p=|q:usize| samples[(n*q).div_ceil(100)-1];
                println!("mixed engine=Tantivy exact={} workers={} round={} samples={} qps={:.3} p50_ns={} p95_ns={} p99_ns={} max_ns={} zeros={}",exact,workers,round,n,n as f64/elapsed.as_secs_f64(),p(50),p(95),p(99),samples[n-1],samples.iter().filter(|&&x|x==0).count());
            }
        }
    }
    Ok(())
}

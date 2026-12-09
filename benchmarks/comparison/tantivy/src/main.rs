use serde::Deserialize;
use std::collections::HashSet;
use std::error::Error;
use std::fs::{self, File};
use std::hint::black_box;
use std::io::{self, BufRead, BufReader};
use std::path::Path;
use std::time::{Duration, Instant};
use tantivy::collector::{Count, TopDocs};
use tantivy::query::{BooleanQuery, EmptyQuery, Occur, Query, TermQuery};
use tantivy::schema::{FAST, Field, IndexRecordOption, Schema, TextFieldIndexing, TextOptions};
use tantivy::tokenizer::WhitespaceTokenizer;
use tantivy::{Index, Searcher, Term, doc};

mod phase_a;

const TOP_K: usize = 10;

#[derive(Deserialize)]
struct Record {
    id: u64,
    tokens: Vec<String>,
}

struct Workload {
    mode: String,
    text: String,
    expected: usize,
    query: Box<dyn Query>,
}

fn make_query(body: Field, text: &str, mode: &str) -> Box<dyn Query> {
    let occur = if mode == "and" {
        Occur::Must
    } else {
        Occur::Should
    };
    let mut seen = HashSet::new();
    let mut clauses: Vec<(Occur, Box<dyn Query>)> = Vec::new();
    for token in text.split_ascii_whitespace() {
        if seen.insert(token) {
            let term = Term::from_field_text(body, token);
            clauses.push((
                occur,
                Box::new(TermQuery::new(term, IndexRecordOption::WithFreqs)),
            ));
        }
    }
    match clauses.len() {
        0 => Box::new(EmptyQuery),
        1 => clauses.remove(0).1,
        _ => Box::new(BooleanQuery::new(clauses)),
    }
}

fn execute(searcher: &Searcher, work: &Workload, exact: bool) -> Result<(), Box<dyn Error>> {
    let query = work.query.as_ref();
    let top = TopDocs::with_limit(TOP_K);
    let hits = if exact {
        let (hits, count) = searcher.search(query, &(top, Count))?;
        if count != work.expected {
            return Err(format!(
                "mode={} query={:?}: expected {} matches, got {count}",
                work.mode, work.text, work.expected
            )
            .into());
        }
        hits
    } else {
        searcher.search(query, &top)?
    };
    let expected_hits = TOP_K.min(work.expected);
    if hits.len() != expected_hits {
        return Err(format!(
            "mode={} query={:?}: expected {expected_hits} hits, got {}",
            work.mode,
            work.text,
            hits.len()
        )
        .into());
    }
    black_box(hits);
    Ok(())
}

fn directory_size(path: &Path) -> io::Result<u64> {
    let mut size = 0;
    for entry in fs::read_dir(path)? {
        let entry = entry?;
        let kind = entry.file_type()?;
        if kind.is_dir() {
            size += directory_size(&entry.path())?;
        } else if kind.is_file() {
            size += entry.metadata()?.len();
        }
    }
    Ok(size)
}

fn run_sequential(corpus: &Path, queries: &Path, path: &Path) -> Result<(), Box<dyn Error>> {
    let records: Vec<Record> = BufReader::new(File::open(corpus)?)
        .lines()
        .map(|line| -> Result<Record, Box<dyn Error>> { Ok(serde_json::from_str(&line?)?) })
        .collect::<Result<_, _>>()?;
    let mut schema = Schema::builder();
    let id = schema.add_u64_field("id", FAST);
    let indexing = TextFieldIndexing::default()
        .set_tokenizer("shared")
        .set_index_option(IndexRecordOption::WithFreqs);
    let body = schema.add_text_field(
        "body",
        TextOptions::default().set_indexing_options(indexing),
    );
    let schema = schema.build();

    println!("engine=Tantivy documents={}", records.len());
    let start = Instant::now();
    fs::create_dir(path)?;
    let index = Index::create_in_dir(path, schema)?;
    index
        .tokenizers()
        .register("shared", WhitespaceTokenizer::default());
    let mut writer = index.writer_with_num_threads(1, 64_000_000)?;
    for record in &records {
        writer.add_document(doc!(id => record.id, body => record.tokens.join(" ")))?;
    }
    writer.commit()?;
    writer.wait_merging_threads()?;
    println!("build_ms={:.6}", start.elapsed().as_secs_f64() * 1000.0);
    println!("index_bytes={}", directory_size(path)?);
    drop(index);
    drop(records);

    let start = Instant::now();
    let index = Index::open_in_dir(path)?;
    let reader = index.reader()?;
    let searcher = reader.searcher();
    println!("open_ms={:.6}", start.elapsed().as_secs_f64() * 1000.0);
    let body = index.schema().get_field("body")?;

    let mut workloads = Vec::new();
    for line in BufReader::new(File::open(queries)?).lines() {
        let line = line?;
        let mut fields = line.split('\t');
        let mode = fields.next().unwrap_or_default();
        let text = fields.next().ok_or("missing query text")?;
        let expected = fields
            .next()
            .ok_or("missing expected match count")?
            .parse()?;
        if !matches!(mode, "and" | "or") || fields.next().is_some() {
            return Err(format!("invalid workload row: {line:?}").into());
        }
        let work = Workload {
            mode: mode.into(),
            text: text.into(),
            expected,
            query: make_query(body, text, mode),
        };
        execute(&searcher, &work, true)?;
        println!("correctness mode={mode} query={text:?} matches={expected}");
        workloads.push(work);
    }

    for exact in [true, false] {
        for work in &workloads {
            for _ in 0..100 {
                execute(&searcher, work, exact)?;
            }
        }
        for work in &workloads {
            for round in 1..=5 {
                let mut operations = 0;
                let start = Instant::now();
                let elapsed = loop {
                    for _ in 0..64 {
                        execute(&searcher, work, exact)?;
                    }
                    operations += 64;
                    let elapsed = start.elapsed();
                    if elapsed >= Duration::from_secs(2) {
                        break elapsed.as_secs_f64();
                    }
                };
                let qps = f64::from(operations) / elapsed;
                let ns_op = elapsed * 1e9 / f64::from(operations);
                println!(
                    "benchmark engine=Tantivy exact={exact} mode={} query={:?} round={round} operations={operations} ns_op={ns_op:.3} qps={qps:.3}",
                    work.mode, work.text
                );
            }
        }
    }
    Ok(())
}

fn main() -> Result<(), Box<dyn Error>> {
    let args: Vec<_> = std::env::args().collect();
    match args.as_slice() {
        [_, corpus, queries, index] => run_sequential(Path::new(corpus), Path::new(queries), Path::new(index)),
        [_, _, _, _, _] => phase_a::run(),
        _ => Err("usage: tantivy-bench <corpus> <queries> <index>\n       tantivy-bench <build|bench|relevance> <corpus> <queries> <index>".into()),
    }
}

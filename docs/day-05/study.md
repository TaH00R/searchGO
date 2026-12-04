# Day 5 — Study: Inverted index and ranked retrieval

> Reading record: roadmap recommendations and supplementary references are distinguished from confirmed learning discussions. Do not present every listed source as personally read. Links are reference pointers, not freshly verified.

## Concepts and references
Inverted indexes, sorted postings, document frequency, Boolean intersection/union, TF-IDF, BM25, top-K heaps, persistence, benchmark methodology and profiling. Implementation and test logs establish practical work; exact completed book chapters are not independently recorded.

Original roadmap readings:
- [Stanford IR book](https://nlp.stanford.edu/IR-book/) — chapters 1–2 (Boolean retrieval and vocabulary), 4 (index construction), 6 (scoring), 7 (efficient scoring), 11 (probabilistic retrieval).

Supplementary references:
- [Robertson and Zaragoza, The Probabilistic Relevance Framework: BM25 and Beyond (2009)](https://doi.org/10.1561/1500000019)
- [encoding/gob](https://pkg.go.dev/encoding/gob)
- [container/heap](https://pkg.go.dev/container/heap)
- [Go testing benchmarks](https://pkg.go.dev/testing)
- [Go pprof](https://go.dev/blog/pprof)
- [AG News dataset reference](https://huggingface.co/datasets/fancyzhx/ag_news) — reference for dataset family; exact downloaded variant and license must be verified before publication.

## Apply the theory
A posting list maps a term to document IDs and term frequencies. Sorted lists allow linear intersection. TF-IDF rewards rare terms; BM25 adds frequency saturation and document-length normalization.

BM25 contribution: IDF(t) × f(k1+1)/(f+k1(1-b+b·dl/avgdl)), with positive IDF = ln(1+(N-df+0.5)/(df+0.5)). Sum contributions across distinct query terms under the implemented query policy. A bounded min-heap retains the best K candidates without sorting all results. TAAT accumulates scores across terms; DAAT scores one document at a time. Profile before choosing an execution strategy.

## Blog preparation
Explain the concept in your own words, show a small example, connect it to the implementation, and cite the sources you actually consulted.

[Progress](progress.md)

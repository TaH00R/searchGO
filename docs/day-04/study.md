# Day 4 — Study: Document processing and NLP

> Reading record: roadmap recommendations and supplementary references are distinguished from confirmed learning discussions. Do not present every listed source as personally read. Links are reference pointers, not freshly verified.

## Concepts and references
HTML boilerplate removal, Unicode normalization, case folding, token boundaries, stopwords, stemming, term frequencies and exact-content fingerprints. Porter2 was explicitly studied in a separate learning conversation; the developer also reported enjoying NLP study.

Original roadmap: Stanford IR chapters 1, 2 and 4 (index construction moved to Day 5 in practice).

- [Stanford IR book, chapter 2](https://nlp.stanford.edu/IR-book/) — vocabulary, tokenization, normalization and stemming.
- [Snowball English stemming algorithm](https://snowballstem.org/algorithms/english/stemmer.html) — Porter2 rules and regions R1/R2.
- [Unicode normalization UAX #15](https://unicode.org/reports/tr15/)
- [Go Unicode package](https://pkg.go.dev/unicode)
- [Go case folding](https://pkg.go.dev/golang.org/x/text/cases)
- [Go normalization](https://pkg.go.dev/golang.org/x/text/unicode/norm)
- [Go fuzzing](https://go.dev/doc/security/fuzz/)

## Apply the theory
Tokenization splits text; normalization unifies equivalent representations; stemming reduces morphological variants without guaranteeing dictionary words. Stopword removal can hurt phrase meaning. Keep index and query analysis consistent. Differential fuzzing compares optimized behavior against a reference, rather than proving correctness for every input.

## Blog preparation
Explain the concept in your own words, show a small example, connect it to the implementation, and cite the sources you actually consulted.

[Progress](progress.md)

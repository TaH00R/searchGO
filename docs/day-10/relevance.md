# Judged retrieval relevance

SciFact (BEIR): 5,183 documents, 300 queries. Same prepared corpus and respective configured scoring implementations.

| Metric | SearchGO | Bleve |
|---|---:|---:|
| nDCG@10 | 0.661676 | 0.663929 |
| MRR@10 | 0.627618 | 0.621586 |
| Recall@100 | 0.885889 | 0.881222 |

Differences are small; competitive observed relevance does not prove equivalence or superiority. AG News match-count agreement is not judged relevance. Empty results should not be counted as meaningful top-10 overlap. Reference ranking tests validate SearchGO against its own exhaustive scorer, not Bleve's scoring function.

Scoring audit: 2,395,625 analyzed tokens, mean 39.927083333, min 12, max 175. Captured Bleve explanations report avgFieldLength=2.0 and square-root-transformed term frequency. Query normalization and coordination appear in multi-term explanations. Cause unresolved; no confirmed upstream bug. Retain both native scoring implementations.

Source: relevance-scifact.txt, ranking.txt and scoring.txt in the supplied archives.


## Linux extension and recovery

Linux Phase A SciFact: Tantivy and Lucene each report nDCG@10 0.661084, MRR@10 0.627037 and Recall@100 0.889222 over 300 judged queries. These point estimates do not establish statistical equivalence. No judged Wikipedia relevance evaluation was performed.

See [Linux results](linux-benchmarks.md) and [scalability](scalability.md).

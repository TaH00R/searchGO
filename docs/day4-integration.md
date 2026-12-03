# Day 4 integration

The crawler now parses HTML once, extracts crawl links independently of searchable content, and passes the shared DOM to the document processor. JSONL records include headings, language, analyzed length and the canonical SHA-256 fingerprint. The legacy content_hash remains the authoritative storage/recovery key. SQLite frontier and acknowledgement logic are unchanged. New crawls use DefaultConfig (stemming and stop-word filtering disabled). The worker checks the document size limit before parsing.

Changed files: internal/parser/parser.go, internal/parser/parser_test.go, internal/crawler/worker.go, internal/crawler/document_integration_test.go, internal/storage/storage.go, internal/storage/document_integration_test.go.

Existing corpus records remain readable; missing fields decode to zero values. For a consistent corpus, start a fresh crawl using a new output file and frontier database. Do not mix old and new extraction policies if comparable content deduplication is required. The canonical fingerprint is persisted but not yet used as the storage uniqueness key. The indexer must regenerate term frequencies from stored text with the same analysis policy. No fingerprint migration is performed.

Verification: modified Go files formatted with gofmt. Compilation and test execution were blocked because this repository requires Go 1.26.0; the available Go 1.23.2 toolchain cannot download Go 1.26.0 in this environment. Run locally:

```powershell
go fmt ./...
go vet ./...
go test ./... -count=1
go test ./... -race -count=1
```

This archive contains source, documentation and example seed configuration, not Git history, personal seed lists, databases, binaries or profiling artifacts. Copy changed files into the existing checkout rather than deleting its data or .git directory.

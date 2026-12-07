package snapshot

// Access restricts raw snapshot access to packages within internal/index.
type Access struct {
	indexOnly struct{}
}

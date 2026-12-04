package index

func (idx *InvertedIndex) SearchAND(terms []string) []uint32 {
	if len(terms) == 0 {
		return nil
	}

	matches := postingIDs(idx.terms[terms[0]])
	for _, term := range terms[1:] {
		matches = intersect(matches, postingIDs(idx.terms[term]))
		if len(matches) == 0 {
			break
		}
	}

	return matches
}

func (idx *InvertedIndex) SearchOR(terms []string) []uint32 {
	var matches []uint32
	for _, term := range terms {
		matches = union(matches, postingIDs(idx.terms[term]))
	}
	return matches
}

func (idx *InvertedIndex) Document(docID uint32) (Document, bool) {
	if uint64(docID) >= uint64(len(idx.documents)) {
		return Document{}, false
	}
	return idx.documents[docID], true
}

func postingIDs(postings []Posting) []uint32 {
	ids := make([]uint32, len(postings))
	for i, posting := range postings {
		ids[i] = posting.DocID
	}
	return ids
}

func intersect(left, right []uint32) []uint32 {
	var matches []uint32
	i, j := 0, 0
	for i < len(left) && j < len(right) {
		switch {
		case left[i] == right[j]:
			matches = append(matches, left[i])
			i++
			j++
		case left[i] < right[j]:
			i++
		default:
			j++
		}
	}
	return matches
}

func union(left, right []uint32) []uint32 {
	if len(left) == 0 {
		return right
	}
	if len(right) == 0 {
		return left
	}

	matches := make([]uint32, 0, len(left)+len(right))
	i, j := 0, 0
	for i < len(left) && j < len(right) {
		switch {
		case left[i] == right[j]:
			matches = append(matches, left[i])
			i++
			j++
		case left[i] < right[j]:
			matches = append(matches, left[i])
			i++
		default:
			matches = append(matches, right[j])
			j++
		}
	}
	matches = append(matches, left[i:]...)
	return append(matches, right[j:]...)
}

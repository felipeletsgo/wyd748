package staffcontent

// The functions in this file call the production functions with the default
// clock, random source or scope. Only tests use them.

// Search returns the first page for callers that need a smaller preview.
func (ix *Index) Search(query string, limit int) []SearchHit {
	hits, _, _ := ix.SearchPage(query, "", limit)
	return hits
}

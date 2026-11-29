package legal

// Parse parses raw markdown with front matter into a Document under slug.
func Parse(slug string, raw []byte) (*Document, error) { return parse(slug, raw) }

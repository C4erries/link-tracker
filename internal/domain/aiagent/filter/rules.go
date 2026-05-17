package filter

type Rules struct {
	MinLength       int
	ExcludedAuthors []string
	StopWords       []string
}

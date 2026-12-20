package sharedpage

type Page struct {
	Entries []string       `json:"entries,omitempty"`
	Facets  map[string]int `json:"facets,omitempty"`
}

type GenericPage[T any] struct {
	Records []T               `json:"records,omitempty"`
	Lookup  map[string]T      `json:"lookup,omitempty"`
	Meta    map[string]string `json:"meta,omitempty"`
}

type SearchSections struct {
	Products struct {
		Items []string `json:"items,omitempty"`
	} `json:"products"`
	Categories struct {
		Items []int `json:"items,omitempty"`
	} `json:"categories"`
}

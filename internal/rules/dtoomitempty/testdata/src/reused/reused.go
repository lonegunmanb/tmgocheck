package reused

import "sharedpage"

type pageSchema struct {
	Entries []string `json:"entries,omitempty"` // want "OrdersResponse.Entries .* must not use json .omitempty. on slice/map"
}

type OrdersResponse = pageSchema

type productSchema struct {
	Attributes map[string]string `json:"attributes,omitempty"` // want "ProductResponse.Attributes .* must not use json .omitempty. on slice/map"
}

type ProductResponse productSchema

type page[T any] struct {
	Items []T `json:"items,omitempty"` // want "GenericOrdersResponse.Items .* must not use json .omitempty. on slice/map"
}

type GenericOrdersResponse = page[string]

type ParenthesizedResponse = (struct {
	Values []int `json:"values,omitempty"` // want "ParenthesizedResponse.Values .* must not use json .omitempty. on slice/map"
})

type duplicateSchema struct {
	Rows []string `json:"rows,omitempty"` // want "must not use json .omitempty. on slice/map"
}

type FirstDuplicateResponse = duplicateSchema

type SecondDuplicateResponse = duplicateSchema

type ImportedAliasResponse = sharedpage.Page // want "ImportedAliasResponse.Entries .* must not use json .omitempty. on slice/map" "ImportedAliasResponse.Facets .* must not use json .omitempty. on slice/map"

type ImportedNamedResponse sharedpage.Page // want "ImportedNamedResponse.Entries .* must not use json .omitempty. on slice/map" "ImportedNamedResponse.Facets .* must not use json .omitempty. on slice/map"

type ImportedGenericResponse = sharedpage.GenericPage[string] // want "ImportedGenericResponse.Records .* must not use json .omitempty. on slice/map" "ImportedGenericResponse.Lookup .* must not use json .omitempty. on slice/map" "ImportedGenericResponse.Meta .* must not use json .omitempty. on slice/map"

type SearchResponse = sharedpage.SearchSections // want "SearchResponse.Products.Items .* must not use json .omitempty. on slice/map" "SearchResponse.Categories.Items .* must not use json .omitempty. on slice/map"

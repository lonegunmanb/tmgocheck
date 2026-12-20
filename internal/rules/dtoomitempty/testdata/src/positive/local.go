package positive

func listOrdersHandler() {
	type ListResponse struct {
		Items []string `json:"items,omitempty"` // want "ListResponse.Items .* must not use json .omitempty. on slice/map"
	}

	_ = ListResponse{Items: []string{}}
}

package positive

type UntaggedParentResponse struct {
	Page struct {
		IDs []string `json:"ids,omitempty"` // want "UntaggedParentResponse.IDs .* must not use json .omitempty. on slice/map"
	}
}

type VisibilityResponse struct {
	Hidden struct {
		Ignored []string `json:"ignored,omitempty"`
	} `json:"-"`

	hiddenBranch struct {
		AlsoIgnored []string `json:"also_ignored,omitempty"`
	} `json:"hidden_branch,omitempty"`

	Visible struct {
		Kept []string `json:"kept,omitempty"` // want "VisibilityResponse.Kept .* must not use json .omitempty. on slice/map"
	} `json:"-,"`

	Plain struct {
		Lookup map[string]string `json:"lookup,omitempty"` // want "VisibilityResponse.Lookup .* must not use json .omitempty. on slice/map"
	}
}

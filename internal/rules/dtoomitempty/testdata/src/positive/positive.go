package positive

type Tags []string

type Attributes map[string]int

type TagAlias = []string

type AttrAlias = map[string]int

type EmbeddedList []string

type EmbeddedMap map[string]string

type OrderResponse struct {
	Items        []string                         `json:"items,omitempty"`        // want "OrderResponse.Items .* must not use json .omitempty. on slice/map"
	Tags         []string                         `json:",omitempty"`             // want "OrderResponse.Tags .* must not use json .omitempty. on slice/map"
	Metadata     map[string]string                `json:"metadata,omitempty"`     // want "OrderResponse.Metadata .* must not use json .omitempty. on slice/map"
	NamedSlice   Tags                             `json:"named_slice,omitempty"`  // want "OrderResponse.NamedSlice .* must not use json .omitempty. on slice/map"
	NamedMap     Attributes                       `json:"named_map,omitempty"`    // want "OrderResponse.NamedMap .* must not use json .omitempty. on slice/map"
	AliasSlice   TagAlias                         `json:"alias_slice,omitempty"`  // want "OrderResponse.AliasSlice .* must not use json .omitempty. on slice/map"
	AliasMap     AttrAlias                        `json:"alias_map,omitempty"`    // want "OrderResponse.AliasMap .* must not use json .omitempty. on slice/map"
	DashName     []string                         `json:"-,omitempty"`            // want "OrderResponse.DashName .* must not use json .omitempty. on slice/map"
	MultiOpt     []int                            `json:"multi,string,omitempty"` // want "OrderResponse.MultiOpt .* must not use json .omitempty. on slice/map"
	EmbeddedList `json:"embedded_list,omitempty"` // want "OrderResponse.EmbeddedList .* must not use json .omitempty. on slice/map"
	EmbeddedMap  `json:"embedded_map,omitempty"`  // want "OrderResponse.EmbeddedMap .* must not use json .omitempty. on slice/map"
	Nested       struct {
		Counts []int          `json:"counts,omitempty"` // want "OrderResponse.Counts .* must not use json .omitempty. on slice/map"
		Lookup map[string]int `json:"lookup,omitempty"` // want "OrderResponse.Lookup .* must not use json .omitempty. on slice/map"
	} `json:"nested"`
}

type UserResp struct {
	Roles []string `json:"roles,omitempty"` // want "UserResp.Roles .* must not use json .omitempty. on slice/map"
}

type UserDTO struct {
	Permissions map[string]bool `json:"permissions,omitempty"` // want "UserDTO.Permissions .* must not use json .omitempty. on slice/map"
}

type UserView struct {
	Scopes []string `json:"scopes,omitempty"` // want "UserView.Scopes .* must not use json .omitempty. on slice/map"
}

type OrderSummary struct {
	Totals map[string]int `json:"totals,omitempty"` // want "OrderSummary.Totals .* must not use json .omitempty. on slice/map"
}

type SearchResult struct {
	Hits []string `json:"hits,omitempty"` // want "SearchResult.Hits .* must not use json .omitempty. on slice/map"
}

type EventPayload struct {
	Lines []string `json:"lines,omitempty"` // want "EventPayload.Lines .* must not use json .omitempty. on slice/map"
}

type SystemEvent struct {
	Tags map[string]string `json:"tags,omitempty"` // want "SystemEvent.Tags .* must not use json .omitempty. on slice/map"
}

type DataFrame struct {
	Rows [][]string `json:"rows,omitempty"` // want "DataFrame.Rows .* must not use json .omitempty. on slice/map"
}

type LineItem struct {
	Values []int `json:"values,omitempty"` // want "LineItem.Values .* must not use json .omitempty. on slice/map"
}

type AuditRecord struct {
	Fields map[string]any `json:"fields,omitempty"` // want "AuditRecord.Fields .* must not use json .omitempty. on slice/map"
}

type StateSnapshot struct {
	IDs []string `json:"ids,omitempty"` // want "StateSnapshot.IDs .* must not use json .omitempty. on slice/map"
}

type MessageEnvelope struct {
	Warnings []string `json:"warnings,omitempty"` // want "MessageEnvelope.Warnings .* must not use json .omitempty. on slice/map"
}

type JobStatus struct {
	Steps []string `json:"steps,omitempty"` // want "JobStatus.Steps .* must not use json .omitempty. on slice/map"
}

type AliasResponse = struct {
	Values []int `json:"values,omitempty"` // want "AliasResponse.Values .* must not use json .omitempty. on slice/map"
}

type GroupedResponse struct {
	IDs, Keys []string `json:",omitempty"` // want "GroupedResponse.IDs, Keys .* must not use json .omitempty. on slice/map"
}

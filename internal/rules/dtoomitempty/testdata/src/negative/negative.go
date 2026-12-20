package negative

import (
	"encoding/json"
	"time"
)

type Tags []string

type Bytes []byte

type RawAlias = json.RawMessage

type EmbeddedNoTag []string

type EmbeddedIgnored []string

type Response struct {
	OptionalSlice   *[]string       `json:"optional_slice,omitempty"`
	OptionalMap     *map[string]int `json:"optional_map,omitempty"`
	OptionalNamed   *Tags           `json:"optional_named,omitempty"`
	Bytes           []byte          `json:"bytes,omitempty"`
	Uint8s          []uint8         `json:"uint8s,omitempty"`
	Raw             json.RawMessage `json:"raw,omitempty"`
	RawAliased      RawAlias        `json:"raw_aliased,omitempty"`
	NamedBytes      Bytes           `json:"named_bytes,omitempty"`
	NamedOmitEmpty  []string        `json:"omitempty"`
	Ignored         []string        `json:"-"`
	DashComma       []string        `json:"-,"`
	unexported      []string        `json:"unexported,omitempty"`
	NoOmit          []string        `json:"no_omit"`
	SubstringOption []string        `json:"substring,noomitempty"`
	NotOmit         []string        `json:"not,omitempty_later"`
	ScalarString    string          `json:"scalar_string,omitempty"`
	ScalarInt       int             `json:"scalar_int,omitempty"`
	ScalarBool      bool            `json:"scalar_bool,omitempty"`
	ScalarStruct    time.Time       `json:"scalar_struct,omitempty"`
	ScalarPointer   *string         `json:"scalar_pointer,omitempty"`
	Array           [3]string       `json:"array,omitempty"`
	NoTag           []string
	noTagMap        map[string]int
	EmbeddedNoTag              // embedded without json tag
	EmbeddedIgnored `json:"-"` // embedded with ignore tag
	Nested          struct {   // anonymous struct in response, offending field allowed? no: this is response
		Allowed *[]string       `json:"allowed,omitempty"`
		Bytes   []byte          `json:"bytes,omitempty"`
		Raw     json.RawMessage `json:"raw,omitempty"`
	} `json:"nested"`
}

type EmptyResponse struct {
	Items []string
}

type CreateUserRequest struct {
	Roles []string `json:"roles,omitempty"`
}

type ServerConfig struct {
	Hosts []string `json:"hosts,omitempty"`
}

type ClientOptions struct {
	Tags map[string]string `json:"tags,omitempty"`
}

type AppSettings struct {
	Scopes []string `json:"scopes,omitempty"`
}

type SearchFilter struct {
	IDs []string `json:"ids,omitempty"`
}

type ListQuery struct {
	Fields []string `json:"fields,omitempty"`
}

type FetchParams struct {
	Labels map[string]string `json:"labels,omitempty"`
}

type BuildInput struct {
	Args []string `json:"args,omitempty"`
}

type RunSpec struct {
	Volumes []string `json:"volumes,omitempty"`
}

type AppState struct {
	Names []string `json:"names,omitempty"`
}

type DataStore struct {
	Keys []string `json:"keys,omitempty"`
}

type APIClient struct {
	Headers map[string]string `json:"headers,omitempty"`
}

type HTTPServer struct {
	Listeners []string `json:"listeners,omitempty"`
}

type MemoryCache struct {
	Entries map[string]string `json:"entries,omitempty"`
}

type NonDTOResponseHolder struct {
	Inner struct {
		Items []string `json:"items,omitempty"`
	} `json:"inner"`
}

package negative

import (
	"encoding/json"
	"time"

	"shared"
)

type AgentMode string

type Modes []string

type StringAlias = string

type UpdateRequest struct {
	PtrBool       *bool             `json:"ptr_bool"`
	PtrInt        *int              `json:"ptr_int"`
	PtrInt64      *int64            `json:"ptr_int64"`
	PtrFloat      *float64          `json:"ptr_float"`
	PtrMode       *AgentMode        `json:"ptr_mode"`
	PtrDuration   *time.Duration    `json:"ptr_duration"`
	PlainString   string            `json:"plain_string"`
	PlainStrings  []string          `json:"plain_strings"`
	Modes         Modes             `json:"modes"`
	Lookup        map[string]string `json:"lookup"`
	Timestamp     time.Time         `json:"timestamp"`
	Raw           json.RawMessage   `json:"raw"`
	Bytes         []byte            `json:"bytes"`
	Any           any               `json:"any"`
	AliasString   StringAlias       `json:"alias_string"`
	Ignored       bool              `json:"-"`
	IgnoredInt    int               `json:"-"`
	unexported    bool              `json:"unexported"`
	unexportedInt int               `json:"unexported_int"`
	Untagged      bool
	UntaggedInt   int
	Nested        struct {
		Allowed *bool     `json:"allowed"`
		Plain   string    `json:"plain"`
		When    time.Time `json:"when"`
	} `json:"nested"`
}

type CreateSpaceRequest struct {
	Enabled bool      `json:"enabled"`
	Count   int       `json:"count"`
	Mode    AgentMode `json:"mode"`
}

type SpaceResponse struct {
	Enabled bool `json:"enabled"`
	Count   int  `json:"count"`
}

type Config struct {
	Enabled bool `json:"enabled"`
}

type Options struct {
	Retries int `json:"retries"`
}

type SetRequest struct {
	Enabled bool
	Count   int
	Mode    AgentMode
}

type UpdateReq struct {
	Enabled  *bool `json:"enabled"`
	Untagged bool
	ignored  bool `json:"ignored"`
}

type LocalFullSettings struct {
	Enabled bool `json:"enabled"`
}

type LegacyUpdateRequest = LocalFullSettings

type LegacyAnonymousPutRequest = struct {
	Enabled bool `json:"enabled"`
}

type ImportedLegacyUpdateRequest = shared.FullSettings

type AliasBeforeUpdateRequest = RealUpdateRequest

type RealUpdateRequest struct {
	Dirty bool `json:"dirty"` // want "update/PUT request DTO field RealUpdateRequest.Dirty \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type NamedSection struct {
	Enabled bool `json:"enabled"`
}

type NamedPointerUpdateRequest struct {
	Section *NamedSection `json:"section"`
}

type IgnoredPointerUpdateRequest struct {
	Skipped *struct {
		Enabled bool `json:"enabled"`
	} `json:"-"`
	hidden *struct {
		Enabled bool `json:"enabled"`
	} `json:"hidden"`
}

type DeepPointerUpdateRequest struct {
	Outer *struct {
		Inner *struct {
			Value bool `json:"value"`
		} `json:"inner"`
	} `json:"outer"`
}

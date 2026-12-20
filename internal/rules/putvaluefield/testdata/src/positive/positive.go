package positive

import (
	"time"

	wire "shared"
)

type AgentMode string

type Visibility string

type Priority int

type Role int64

type PutRequest struct {
	Enabled  bool          `json:"enabled"`  // want "update/PUT request DTO field PutRequest.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
	Count    int           `json:"count"`    // want "update/PUT request DTO field PutRequest.Count \\(int\\) uses bare value type; use a pointer \\(\\*int\\) so omitted fields cannot silently overwrite existing state with zero values"
	Limit    int64         `json:"limit"`    // want "update/PUT request DTO field PutRequest.Limit \\(int64\\) uses bare value type; use a pointer \\(\\*int64\\) so omitted fields cannot silently overwrite existing state with zero values"
	Retries  uint32        `json:"retries"`  // want "update/PUT request DTO field PutRequest.Retries \\(uint32\\) uses bare value type; use a pointer \\(\\*uint32\\) so omitted fields cannot silently overwrite existing state with zero values"
	Ratio    float64       `json:"ratio"`    // want "update/PUT request DTO field PutRequest.Ratio \\(float64\\) uses bare value type; use a pointer \\(\\*float64\\) so omitted fields cannot silently overwrite existing state with zero values"
	Mode     AgentMode     `json:"mode"`     // want "update/PUT request DTO field PutRequest.Mode \\(AgentMode\\) uses bare value type; use a pointer \\(\\*AgentMode\\) so omitted fields cannot silently overwrite existing state with zero values"
	Visible  Visibility    `json:"visible"`  // want "update/PUT request DTO field PutRequest.Visible \\(Visibility\\) uses bare value type; use a pointer \\(\\*Visibility\\) so omitted fields cannot silently overwrite existing state with zero values"
	Priority Priority      `json:"priority"` // want "update/PUT request DTO field PutRequest.Priority \\(Priority\\) uses bare value type; use a pointer \\(\\*Priority\\) so omitted fields cannot silently overwrite existing state with zero values"
	Role     Role          `json:"role"`     // want "update/PUT request DTO field PutRequest.Role \\(Role\\) uses bare value type; use a pointer \\(\\*Role\\) so omitted fields cannot silently overwrite existing state with zero values"
	Interval time.Duration `json:"interval"` // want "update/PUT request DTO field PutRequest.Interval \\(time.Duration\\) uses bare value type; use a pointer \\(\\*time.Duration\\) so omitted fields cannot silently overwrite existing state with zero values"
	Dashed   bool          `json:"-,"`       // want "update/PUT request DTO field PutRequest.Dashed \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type PutReq struct {
	Enabled bool `json:"enabled"` // want "update/PUT request DTO field PutReq.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type UpdateRequest struct {
	Enabled bool `json:"enabled"` // want "update/PUT request DTO field UpdateRequest.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
	Limits  struct {
		MaxRetries int            `json:"max_retries"` // want "update/PUT request DTO field UpdateRequest.MaxRetries \\(int\\) uses bare value type; use a pointer \\(\\*int\\) so omitted fields cannot silently overwrite existing state with zero values"
		Plain      string         `json:"plain"`
		Timeout    *time.Duration `json:"timeout"`
		Ignored    bool           `json:"-"`
	} `json:"limits"`
	Skipped struct {
		Value bool `json:"value"`
	} `json:"-"`
	hidden struct {
		Value bool `json:"value"`
	} `json:"hidden"`
}

type UpdateReq struct {
	Enabled bool `json:"enabled"` // want "update/PUT request DTO field UpdateReq.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type PatchRequest struct {
	Enabled bool `json:"enabled,omitempty"` // want "update/PUT request DTO field PatchRequest.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type PatchReq struct {
	Enabled bool `json:"enabled"` // want "update/PUT request DTO field PatchReq.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type PolicyRequest struct {
	Allow bool `json:"allow"` // want "update/PUT request DTO field PolicyRequest.Allow \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type PolicyReq struct {
	Allow bool `json:"allow"` // want "update/PUT request DTO field PolicyReq.Allow \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type GovernanceRequest struct {
	Threshold float64 `json:"threshold"` // want "update/PUT request DTO field GovernanceRequest.Threshold \\(float64\\) uses bare value type; use a pointer \\(\\*float64\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type GovernanceReq struct {
	Threshold float64 `json:"threshold"` // want "update/PUT request DTO field GovernanceReq.Threshold \\(float64\\) uses bare value type; use a pointer \\(\\*float64\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type SetRequest struct {
	Mode Visibility `json:"mode"` // want "update/PUT request DTO field SetRequest.Mode \\(Visibility\\) uses bare value type; use a pointer \\(\\*Visibility\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type SetReq struct {
	Enabled bool `json:"enabled"` // want "update/PUT request DTO field SetReq.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type UntaggedNestedUpdateRequest struct {
	Details struct {
		Enabled bool `json:"enabled"` // want "update/PUT request DTO field UntaggedNestedUpdateRequest.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
	}
}

type BoolAlias = bool

type AliasedUpdateRequest struct {
	Enabled BoolAlias `json:"enabled"` // want "update/PUT request DTO field AliasedUpdateRequest.Enabled \\(BoolAlias\\) uses bare value type; use a pointer \\(\\*BoolAlias\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type WireUpdateRequest struct {
	Mode wire.Mode `json:"mode"` // want "update/PUT request DTO field WireUpdateRequest.Mode \\(wire.Mode\\) uses bare value type; use a pointer \\(\\*wire.Mode\\) so omitted fields cannot silently overwrite existing state with zero values"
}

type AccountPatchRequest struct {
	Direct struct {
		Retries int `json:"retries"` // want "update/PUT request DTO field AccountPatchRequest.Retries \\(int\\) uses bare value type; use a pointer \\(\\*int\\) so omitted fields cannot silently overwrite existing state with zero values"
		Backend struct {
			LegacyDefaults bool `json:"legacy_defaults"`
		} `json:"backend"`
	} `json:"direct"`
}

type FeatureUpdateRequest (struct {
	Enabled bool `json:"enabled"` // want "update/PUT request DTO field FeatureUpdateRequest.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
	Direct  struct {
		Retries int `json:"retries"` // want "update/PUT request DTO field FeatureUpdateRequest.Retries \\(int\\) uses bare value type; use a pointer \\(\\*int\\) so omitted fields cannot silently overwrite existing state with zero values"
	} `json:"direct"`
})

type TuningPatchRequest struct {
	Tuning *struct {
		Enabled bool   `json:"enabled"` // want "update/PUT request DTO field TuningPatchRequest.Enabled \\(bool\\) uses bare value type; use a pointer \\(\\*bool\\) so omitted fields cannot silently overwrite existing state with zero values"
		Limit   int    `json:"limit"`   // want "update/PUT request DTO field TuningPatchRequest.Limit \\(int\\) uses bare value type; use a pointer \\(\\*int\\) so omitted fields cannot silently overwrite existing state with zero values"
		Plain   string `json:"plain"`
		Pointer *bool  `json:"pointer"`
	} `json:"tuning,omitempty"`
}

type QuotaUpdateRequest struct {
	Limits *(struct {
		Total int    `json:"total"` // want "update/PUT request DTO field QuotaUpdateRequest.Total \\(int\\) uses bare value type; use a pointer \\(\\*int\\) so omitted fields cannot silently overwrite existing state with zero values"
		Note  string `json:"note"`
	})
}

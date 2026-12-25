package negative

import (
	"time"
	tm "time"
)

type Timestamp = time.Time

type MyTime time.Time

type TimePtr = *time.Time

type stamp = time.Time

type Negative struct {
	Pointer              *time.Time  `json:"pointer,omitempty"`
	PointerAlias         TimePtr     `json:"pointer_alias,omitempty"`
	DoublePointer        **time.Time `json:"double_pointer,omitempty"`
	ImportedPointer      *tm.Time    `json:"imported_pointer,omitempty"`
	NoTag                time.Time
	NoJSONTag            time.Time            `yaml:"no_json,omitempty"`
	NoOmitEmpty          time.Time            `json:"no_omitempty"`
	NameOnly             time.Time            `json:"time"`
	OmitZero             time.Time            `json:"omit_zero,omitzero"`
	OmitZeroAndOmitEmpty time.Time            `json:"both,omitempty,omitzero"`
	OmitZeroFirst        time.Time            `json:"both_first,omitzero,omitempty"`
	Ignored              time.Time            `json:"-"`
	IgnoredWithOtherTag  time.Time            `json:"-" yaml:"ignored,omitempty"`
	IgnoredComma         time.Time            `json:"-,"`
	FieldNameOmitEmpty   time.Time            `json:"omitempty"`
	NoOmitEmptyOption    time.Time            `json:"not_omitempty"`
	SuffixOption         time.Time            `json:"suffix,omitempty_later"`
	PrefixOption         time.Time            `json:"prefix,noomitempty"`
	StringOption         time.Time            `json:"string_option,string"`
	unexported           time.Time            `json:"unexported,omitempty"`
	_                    time.Time            `json:"blank,omitempty"`
	Defined              MyTime               `json:"defined,omitempty"`
	Slice                []time.Time          `json:"slice,omitempty"`
	Array                [2]time.Time         `json:"array,omitempty"`
	Map                  map[string]time.Time `json:"map,omitempty"`
	PointerSlice         []*time.Time         `json:"pointer_slice,omitempty"`
	Struct               struct{}             `json:"struct,omitempty"`
	Any                  any                  `json:"any,omitempty"`
	Duration             time.Duration        `json:"duration,omitempty"`
	LocalAlias           Timestamp            `json:"local_alias"`
	LocalAliasOmitZero   Timestamp            `json:"local_alias_zero,omitzero"`
}

type EmbeddedPointer struct {
	*time.Time `json:"embedded_pointer,omitempty"`
}

type EmbeddedNoTag struct {
	time.Time
}

type EmbeddedOmitZero struct {
	time.Time `json:",omitzero"`
}

type EmbeddedUnexportedOmitZero struct {
	stamp `json:"at,omitzero"`
}

type EmbeddedUnexportedDash struct {
	stamp `json:"-"`
}

type EmbeddedUnexportedPointer struct {
	*stamp `json:"at,omitempty"`
}

type NestedNegative struct {
	Details struct {
		Pointer *time.Time `json:"pointer,omitempty"`
		NoOmit  time.Time  `json:"no_omit"`
		Zero    time.Time  `json:"zero,omitzero"`
		Ignored time.Time  `json:"-"`
	} `json:"details"`
}

type GenericBox[T any] struct {
	Next T `json:"next,omitempty"`
	Zero T `json:"zero,omitzero"`
}

var genericInt GenericBox[int]
var genericPointer GenericBox[*time.Time]
var genericDefined GenericBox[MyTime]
var genericSlice GenericBox[[]time.Time]

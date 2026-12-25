package positive

import (
	"time"
	tm "time"
)

type Timestamp = time.Time

type ChainedTimestamp = Timestamp

type Event struct {
	CreatedAt time.Time        `json:"created_at,omitempty"`         // want `field Event\.CreatedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	UpdatedAt time.Time        `json:",omitempty"`                   // want `field Event\.UpdatedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	DeletedAt time.Time        `json:"deleted_at,string,omitempty"`  // want `field Event\.DeletedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Aliased   Timestamp        `json:"aliased,omitempty"`            // want `field Event\.Aliased has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Chained   ChainedTimestamp `json:"chained,omitempty"`            // want `field Event\.Chained has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Imported  tm.Time          `json:"imported,omitempty"`           // want `field Event\.Imported has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	DashName  time.Time        `json:"-,omitempty"`                  // want `field Event\.DashName has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	MultiTag  time.Time        `json:"multi,omitempty" yaml:"multi"` // want `field Event\.MultiTag has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	QuotedTag time.Time        "json:\"quoted,omitempty\""           // want `field Event\.QuotedTag has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

type Grouped struct {
	CreatedAt, UpdatedAt time.Time `json:",omitempty"` // want `field Grouped\.CreatedAt, UpdatedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

type Embedded struct {
	time.Time `json:",omitempty"` // want `embedded field Embedded\.Time has type time\.Time with json "omitempty"; time\.Time promotes MarshalJSON.*use a named time\.Time field with omitzero or \*time\.Time if the enclosing type should serialize as an object`
}

type EmbeddedAlias struct {
	Timestamp `json:",omitempty"` // want `embedded field EmbeddedAlias\.Timestamp has type time\.Time with json "omitempty"; time\.Time promotes MarshalJSON.*use a named time\.Time field with omitzero or \*time\.Time if the enclosing type should serialize as an object`
}

type timestamp = time.Time

type EmbeddedPrivateAlias struct {
	timestamp `json:"at,omitempty"` // want `embedded field EmbeddedPrivateAlias\.timestamp has type time\.Time with json "omitempty"; time\.Time promotes MarshalJSON.*use a named time\.Time field with omitzero or \*time\.Time if the enclosing type should serialize as an object`
}

type Outer struct {
	Details struct {
		At time.Time `json:"at,omitempty"` // want `field Outer\.Details\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	} `json:"details"`
}

type OuterPointer struct {
	Details *struct {
		At time.Time `json:"at,omitempty"` // want `field OuterPointer\.Details\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	} `json:"details"`
}

type Alias = struct {
	At time.Time `json:"at,omitempty"` // want `field Alias\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

type Box[T any] struct {
	At    time.Time `json:"at,omitempty"` // want `field Box\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Value T         `json:"value,omitempty"`
}

func localStruct() {
	type Local struct {
		At time.Time `json:"at,omitempty"` // want `field Local\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	}
	_ = Local{}
}

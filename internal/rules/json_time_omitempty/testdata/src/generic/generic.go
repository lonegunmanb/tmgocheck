package generic

import (
	"time"

	"sourcea"
	"sourceb"
)

type Response[T any] struct {
	Next T `json:"next,omitempty"` // want `field Response\.Next has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Zero T `json:"zero,omitempty,omitzero"`
	Dash T `json:"-"`
}

var value Response[time.Time]
var valueAgain Response[time.Time]
var pointer Response[*time.Time]

type Concrete Response[time.Time]

type AliasResponse[T any] = Response[T]

var aliased AliasResponse[time.Time]
var aliasedPointer AliasResponse[*time.Time]

type Grouped[T any] struct {
	A, B T `json:"ab,omitempty"` // want `field Grouped\.A, B has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

var grouped Grouped[time.Time]

type Envelope[T any] struct {
	Details struct {
		At T `json:"at,omitempty"` // want `field Envelope\.Details\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	} `json:"details"`
}

var envelope Envelope[time.Time]

type Inner[T any] struct {
	At T `json:"at,omitempty"` // want `field Inner\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

type Outer[T any] struct {
	Inner Inner[T] `json:"inner"`
}

var inner Inner[time.Time]
var outer Outer[time.Time]
var innerPointer Inner[*time.Time]

type Item[T any] struct {
	At T `json:"at,omitempty"` // want `field Item\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

type Page[T any] struct {
	Items []Item[T] `json:"items,omitempty"`
}

var page Page[time.Time]
var pagePointer Page[*time.Time]

type Node[T any] struct {
	At       T         `json:"at,omitempty"` // want `field Node\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Children []Node[T] `json:"children"`
}

var node Node[time.Time]
var nodePointer Node[*time.Time]

type Timeline[T any] []Event[T]

type Event[T any] struct {
	At   T `json:"at,omitempty"` // want `field Event\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Zero T `json:"zero,omitempty,omitzero"`
	Dash T `json:"-"`
}

var timeline Timeline[time.Time]
var timelinePointer Timeline[*time.Time]

type Hierarchy map[string]Hierarchy

type HierarchyResponse[T any] struct {
	Tree T         `json:"tree,omitempty"`
	At   time.Time `json:"at,omitempty"` // want `field HierarchyResponse\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

var hierarchyResponse HierarchyResponse[Hierarchy]

type InferredResult[T any] struct {
	Next T `json:"next,omitempty"` // want `field InferredResult\.Next has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
	Zero T `json:"zero,omitempty,omitzero"`
	Dash T `json:"-"`
}

func NewInferredResult[T any](next T) InferredResult[T] {
	return InferredResult[T]{Next: next}
}

var inferredValue = NewInferredResult(time.Time{})
var inferredPointer = NewInferredResult((*time.Time)(nil))

type CombinedPage[T any] struct {
	Left  sourcea.Item[T] `json:"left"`
	Right sourceb.Item[T] `json:"right"`
}

var combinedPage CombinedPage[time.Time] // want `imported field sourcea\.Item\.At` `imported field sourceb\.Item\.At`
var combinedPagePointer CombinedPage[*time.Time]

type AnonymousTimestamp[T any] = struct {
	At T `json:"at,omitempty"` // want `field AnonymousTimestamp\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps, so use \*time\.Time or omitzero instead`
}

type SecondAnonymousTimestamp[T any] = AnonymousTimestamp[T]

var anonymousTimestamp AnonymousTimestamp[time.Time]
var secondAnonymousTimestamp SecondAnonymousTimestamp[time.Time]

package negative

import (
	"maps"
	"slices"
	"time"
)

type ValueOnly struct {
	Count   int
	Name    string
	Created time.Time
}

func (in ValueOnly) Clone() ValueOnly {
	out := in
	return out
}

type ValuePtrRecv struct {
	Count int
}

func (in *ValuePtrRecv) Clone() *ValuePtrRecv {
	out := *in
	return &out
}

type Wrapper struct {
	V ValueOnly
	N int
}

func (in Wrapper) Clone() Wrapper {
	return in
}

type DirectValueOnly struct {
	V ValueOnly
}

func (in *DirectValueOnly) Clone() *DirectValueOnly {
	return in
}

type ValueContainer struct {
	Items     []ValueOnly
	ByKey     map[string]ValueOnly
	Strings   []string
	StringMap map[string]int
}

func (in ValueContainer) Clone() ValueContainer {
	out := in
	out.Items = slices.Clone(in.Items)
	out.ByKey = maps.Clone(in.ByKey)
	out.Strings = append([]string(nil), in.Strings...)
	out.StringMap = make(map[string]int, len(in.StringMap))
	for k, v := range in.StringMap {
		out.StringMap[k] = v
	}
	return out
}

type Item struct {
	Tags  []string
	Count int
}

func (in Item) Clone() Item {
	out := in
	out.Tags = slices.Clone(in.Tags)
	return out
}

func cloneItems(items []Item) []Item {
	out := make([]Item, len(items))
	for i := range items {
		out[i] = items[i].Clone()
	}
	return out
}

type Deep struct {
	Items  []Item
	ByKey  map[string]Item
	Ptr    *int
	Nested Item
}

func (in Deep) Clone() Deep {
	out := in
	out.Items = make([]Item, len(in.Items))
	for i := range in.Items {
		out.Items[i] = in.Items[i].Clone()
	}
	out.ByKey = make(map[string]Item, len(in.ByKey))
	for k, v := range in.ByKey {
		out.ByKey[k] = v.Clone()
	}
	p := *in.Ptr
	out.Ptr = &p
	out.Nested = in.Nested.Clone()
	return out
}

type PtrDeep struct {
	P *Item
}

func (in PtrDeep) Clone() PtrDeep {
	out := in
	p := *in.P
	out.P = &p
	out.P.Tags = slices.Clone(in.P.Tags)
	return out
}

type MapAppend struct {
	ByKey map[string]Item
}

func (in MapAppend) Clone() MapAppend {
	out := MapAppend{ByKey: make(map[string]Item, len(in.ByKey))}
	for k, v := range in.ByKey {
		out.ByKey[k] = v.Clone()
	}
	return out
}

type TimeOnly struct {
	At   time.Time
	Name string
}

func (in *TimeOnly) Clone() *TimeOnly {
	out := *in
	return &out
}

type TimeWrapper struct {
	At time.Time
}

func (in TimeWrapper) Clone() TimeWrapper {
	return in
}

type ArrayValue struct {
	Items [4]ValueOnly
}

func (in ArrayValue) Clone() ArrayValue {
	out := in
	return out
}

type NilFields struct {
	Tags []string
	Meta map[string]string
	P    *int
}

func (in NilFields) Clone() NilFields {
	out := in
	out.Tags = nil
	out.Meta = nil
	out.P = nil
	return out
}

type FreshFields struct {
	Tags []string
	Meta map[string]string
	P    *int
}

func (in FreshFields) Clone() FreshFields {
	out := in
	out.Tags = make([]string, len(in.Tags))
	copy(out.Tags, in.Tags)
	out.Meta = maps.Clone(in.Meta)
	out.P = new(int)
	*out.P = *in.P
	return out
}

type BranchCopy struct {
	Tags []string
}

func (in BranchCopy) Clone() BranchCopy {
	out := in
	if len(in.Tags) > 0 {
		out.Tags = slices.Clone(in.Tags)
	} else {
		out.Tags = nil
	}
	return out
}

type LoopCopy struct {
	ByKey map[string]Item
}

func (in LoopCopy) Clone() LoopCopy {
	out := LoopCopy{ByKey: make(map[string]Item, len(in.ByKey))}
	for k, v := range in.ByKey {
		copied := v.Clone()
		out.ByKey[k] = copied
	}
	return out
}

type SimpleTags struct {
	Tags []string
}

type DeepSlice struct {
	Items []SimpleTags
}

func (in DeepSlice) Clone() DeepSlice {
	out := in
	out.Items = make([]SimpleTags, len(in.Items))
	for i := range in.Items {
		cp := in.Items[i]
		cp.Tags = slices.Clone(in.Items[i].Tags)
		out.Items[i] = cp
	}
	return out
}

type AppendValue struct {
	Items []Item
}

func (in AppendValue) Clone() AppendValue {
	out := in
	out.Items = append([]Item(nil), cloneItems(in.Items)...)
	return out
}

type ItemPtr struct {
	Tags []string
	P    *int
}

type PointerDeep struct {
	Items []ItemPtr
}

func (in PointerDeep) Clone() PointerDeep {
	out := in
	out.Items = make([]ItemPtr, len(in.Items))
	for i := range in.Items {
		cp := in.Items[i]
		cp.Tags = slices.Clone(in.Items[i].Tags)
		if in.Items[i].P != nil {
			v := *in.Items[i].P
			cp.P = &v
		} else {
			cp.P = nil
		}
		out.Items[i] = cp
	}
	return out
}

type MapPtr struct {
	ByKey map[string]*Item
}

func (in MapPtr) Clone() MapPtr {
	out := in
	out.ByKey = make(map[string]*Item, len(in.ByKey))
	for k, v := range in.ByKey {
		cp := *v
		cp.Tags = slices.Clone(v.Tags)
		out.ByKey[k] = &cp
	}
	return out
}

type NestedPartial struct {
	Child Item
}

func (in NestedPartial) Clone() NestedPartial {
	out := in
	out.Child.Tags = slices.Clone(in.Child.Tags)
	return out
}

type Child struct {
	Tags []string
	Meta map[string]string
}

type NestedFull struct {
	Child Child
}

func (in NestedFull) Clone() NestedFull {
	out := in
	out.Child.Tags = slices.Clone(in.Child.Tags)
	out.Child.Meta = maps.Clone(in.Child.Meta)
	return out
}

type NonClone struct {
	Tags []string
}

func (in NonClone) Copy() NonClone {
	return in
}

func (in NonClone) CloneWithError() (NonClone, error) {
	return in, nil
}

type WrongReturnPrimitive struct {
	Tags []string
}

func (in WrongReturnPrimitive) Clone() int {
	return 0
}

type WrongReturnOther struct {
	Tags []string
}

type Other struct {
	Tags []string
}

func (in WrongReturnOther) Clone() Other {
	return Other{}
}

type NonStruct int

func (n NonStruct) Clone() NonStruct {
	return n
}

type NilResult struct {
	Tags []string
}

func (in *NilResult) Clone() *NilResult {
	return nil
}

func Clone(in Item) Item {
	return in
}

type FixAfterClone struct {
	Items []Item
}

func (in FixAfterClone) Clone() FixAfterClone {
	out := in
	out.Items = slices.Clone(in.Items)
	for i := range out.Items {
		out.Items[i].Tags = slices.Clone(in.Items[i].Tags)
	}
	return out
}

type FixAfterAppend struct {
	Items []Item
}

func (in FixAfterAppend) Clone() FixAfterAppend {
	out := in
	out.Items = append([]Item(nil), in.Items...)
	for i := range in.Items {
		out.Items[i].Tags = slices.Clone(in.Items[i].Tags)
	}
	return out
}

type FullSliceCopy struct {
	Tags []string
}

func (in FullSliceCopy) Clone() FullSliceCopy {
	out := in
	out.Tags = append(in.Tags[:0:0], in.Tags...)
	return out
}

type ClassicFix struct {
	Items []Item
}

func (in ClassicFix) Clone() ClassicFix {
	out := in
	out.Items = slices.Clone(in.Items)
	for i := 0; i < len(out.Items); i++ {
		out.Items[i].Tags = slices.Clone(out.Items[i].Tags)
	}
	return out
}

type MapFix struct {
	ByKey map[string]Item
}

func (in MapFix) Clone() MapFix {
	out := in
	out.ByKey = maps.Clone(in.ByKey)
	for k, v := range out.ByKey {
		v.Tags = slices.Clone(v.Tags)
		out.ByKey[k] = v
	}
	return out
}

type PtrPreFix struct {
	P *Item
}

func (in PtrPreFix) Clone() PtrPreFix {
	out := in
	p := *in.P
	p.Tags = slices.Clone(p.Tags)
	out.P = &p
	return out
}

type NewPointer struct {
	Tags []string
}

func (in NewPointer) Clone() *NewPointer {
	out := new(NewPointer)
	out.Tags = slices.Clone(in.Tags)
	return out
}

type NewPointerLiteral struct {
	Tags []string
}

func (in NewPointerLiteral) Clone() *NewPointerLiteral {
	return &NewPointerLiteral{Tags: slices.Clone(in.Tags)}
}

type AppendLoopDeep struct {
	Items []Item
}

func (in AppendLoopDeep) Clone() AppendLoopDeep {
	out := in
	out.Items = make([]Item, 0, len(in.Items))
	for _, v := range in.Items {
		out.Items = append(out.Items, v.Clone())
	}
	return out
}

type PtrDeepBasic struct {
	Tags []string
	Meta map[string]string
	P    *int
}

func (in *PtrDeepBasic) Clone() *PtrDeepBasic {
	out := *in
	out.Tags = slices.Clone(out.Tags)
	out.Meta = maps.Clone(out.Meta)
	p := *in.P
	out.P = &p
	return &out
}

type ArrayDeep struct {
	Items [2]Item
}

func (in ArrayDeep) Clone() ArrayDeep {
	out := in
	for i := range in.Items {
		out.Items[i] = in.Items[i].Clone()
	}
	return out
}

type ArrayPtr struct {
	Ptrs [2]*int
}

func (in ArrayPtr) Clone() ArrayPtr {
	out := in
	for i := range in.Ptrs {
		p := *in.Ptrs[i]
		out.Ptrs[i] = &p
	}
	return out
}

// --- QC regression cases (Issue #14 round 1 blockers) ---

type QC01Node struct {
	Next *QC01Node
}

func (n *QC01Node) Clone() *QC01Node {
	if n == nil {
		return nil
	}
	out := *n
	if n.Next != nil {
		out.Next = n.Next.Clone()
	}
	return &out
}

type QC02Row[T ~[]byte] struct {
	Data T
}

type QC02Deep[T ~[]byte] struct {
	Rows []QC02Row[T]
}

func (in QC02Deep[T]) Clone() QC02Deep[T] {
	rows := make([]QC02Row[T], len(in.Rows))
	for i, row := range in.Rows {
		rows[i] = QC02Row[T]{Data: slices.Clone(row.Data)}
	}
	return QC02Deep[T]{Rows: rows}
}

type QC03Row struct {
	Bytes []byte
}

type QC03Full struct {
	Rows []QC03Row
}

func (in QC03Full) Clone() QC03Full {
	out := in
	for i := range out.Rows {
		out.Rows[i] = in.Rows[i].Clone()
	}
	return out
}

func (in QC03Row) Clone() QC03Row {
	out := in
	out.Bytes = slices.Clone(in.Bytes)
	return out
}

type QC04PointerFix struct {
	Bytes []byte
}

func (in QC04PointerFix) Clone() QC04PointerFix {
	out := in
	p := &out
	p.Bytes = slices.Clone(in.Bytes)
	return out
}

type QC04BranchFix struct {
	Bytes []byte
	Trim  bool
}

func (in QC04BranchFix) Clone() QC04BranchFix {
	out := in
	p := &out
	if in.Trim {
		p.Trim = false
	}
	p.Bytes = slices.Clone(in.Bytes)
	return out
}

type QC04AddrFix struct {
	Bytes []byte
}

func (in QC04AddrFix) Clone() *QC04AddrFix {
	out := in
	p := &out
	out.Bytes = slices.Clone(in.Bytes)
	return p
}

type QC04PointerControl struct {
	Index map[string]int
}

func (in QC04PointerControl) Clone() *QC04PointerControl {
	p := new(QC04PointerControl)
	p.Index = maps.Clone(in.Index)
	return p
}

type QC05Local struct {
	Cursor *int
}

func (in QC05Local) Clone() QC05Local {
	i := *in.Cursor
	return QC05Local{Cursor: &i}
}

type QC06Row struct {
	Bytes []byte
}

type QC06Single struct {
	Rows [1]QC06Row
}

func (in QC06Single) Clone() QC06Single {
	out := in
	row := in.Rows[0]
	row.Bytes = slices.Clone(row.Bytes)
	out.Rows[0] = row
	return out
}

type QC06Pair struct {
	Rows [2]QC06Row
}

func (in QC06Pair) Clone() QC06Pair {
	out := in
	for i := range out.Rows {
		row := in.Rows[i]
		row.Bytes = slices.Clone(row.Bytes)
		out.Rows[i] = row
	}
	return out
}

type QC07NilPtr struct {
	P *int
}

func (in QC07NilPtr) Clone() QC07NilPtr {
	out := in
	if in.P != nil {
		n := *in.P
		out.P = &n
	}
	return out
}

type QC07Row struct {
	P *int
}

type QC07Rows struct {
	Data []QC07Row
}

func (in QC07Rows) Clone() QC07Rows {
	out := QC07Rows{Data: slices.Clone(in.Data)}
	for i := range out.Data {
		if out.Data[i].P == nil {
			continue
		}
		n := *out.Data[i].P
		out.Data[i].P = &n
	}
	return out
}

type QC10Row struct {
	Data []byte
}

type QC10Deep struct {
	Rows [1][]byte
}

func (in QC10Deep) Clone() QC10Deep {
	var out QC10Deep
	copied := [1][]byte{slices.Clone(in.Rows[0])}
	copy(out.Rows[:], copied[:])
	return out
}

type QC14Details struct {
	Label string
}

type QC14Key struct {
	ID     int
	Detail *QC14Details
}

type QC14Deep struct {
	Counts map[QC14Key]int
}

func (in QC14Deep) Clone() QC14Deep {
	out := QC14Deep{Counts: make(map[QC14Key]int, len(in.Counts))}
	for key, n := range in.Counts {
		detail := *key.Detail
		key.Detail = &detail
		out.Counts[key] = n
	}
	return out
}

var qc15CloneBytes = slices.Clone[[]byte]

type QC15Value struct {
	Bytes []byte
	Index map[string]int
}

func (in QC15Value) Clone() QC15Value {
	cloneMap := maps.Clone[map[string]int]
	return QC15Value{Bytes: qc15CloneBytes(in.Bytes), Index: cloneMap(in.Index)}
}

type QC19Row struct {
	Data []byte
}

type QC19Deep struct {
	Index   map[string]QC19Row
	Payload []byte
}

func (in QC19Deep) Clone() QC19Deep {
	var v, ok = in.Index["default"]
	if !ok {
		return QC19Deep{}
	}
	return QC19Deep{Payload: slices.Clone(v.Data)}
}

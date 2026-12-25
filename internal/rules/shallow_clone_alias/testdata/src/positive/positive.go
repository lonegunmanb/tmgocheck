package positive

import (
	"maps"
	"slices"
	"time"
)

type Item struct {
	Tags  []string
	Count int
}

type BasicRef struct {
	Tags []string
	Meta map[string]string
	Ptr  *int
}

func (in BasicRef) Clone() BasicRef {
	out := in // want "shallow-copies field BasicRef\\.Tags" "shallow-copies field BasicRef\\.Meta" "shallow-copies field BasicRef\\.Ptr"
	return out
}

type SliceOnly struct {
	Tags []string
}

func (in *SliceOnly) Clone() *SliceOnly {
	out := *in // want "shallow-copies field SliceOnly\\.Tags"
	return &out
}

type DirectPointer struct {
	Tags []string
}

func (in *DirectPointer) Clone() *DirectPointer {
	return in // want "shallow-copies field DirectPointer\\.Tags"
}

type DirectValue struct {
	Tags []string
}

func (in DirectValue) Clone() DirectValue {
	return in // want "shallow-copies field DirectValue\\.Tags"
}

type PointerReturnCopy struct {
	Tags []string
}

func (in PointerReturnCopy) Clone() *PointerReturnCopy {
	out := in // want "shallow-copies field PointerReturnCopy\\.Tags"
	return &out
}

type ItemSlice struct {
	Items []Item
}

func (in ItemSlice) Clone() ItemSlice {
	out := in
	out.Items = slices.Clone(in.Items) // want "shallow-copies field ItemSlice\\.Items"
	return out
}

type NamedSlice struct {
	Items []Item
}

func (in NamedSlice) Clone() NamedSlice {
	out := in
	out.Items = append([]Item(nil), in.Items...) // want "shallow-copies field NamedSlice\\.Items"
	return out
}

type ItemMap struct {
	ByKey map[string]Item
}

func (in ItemMap) Clone() ItemMap {
	out := in
	out.ByKey = maps.Clone(in.ByKey) // want "shallow-copies field ItemMap\\.ByKey"
	return out
}

type CopyBuiltin struct {
	Items []Item
}

func (in CopyBuiltin) Clone() CopyBuiltin {
	out := in
	out.Items = make([]Item, len(in.Items))
	copy(out.Items, in.Items) // want "shallow-copies field CopyBuiltin\\.Items"
	return out
}

type PtrOnly struct {
	P *int
}

func (in PtrOnly) Clone() PtrOnly {
	out := in // want "shallow-copies field PtrOnly\\.P"
	return out
}

type PtrLiteral struct {
	P *int
}

func (in PtrLiteral) Clone() PtrLiteral {
	out := PtrLiteral{P: in.P} // want "shallow-copies field PtrLiteral\\.P"
	return out
}

type Partial struct {
	Tags []string
	Meta map[string]string
}

func (in Partial) Clone() Partial {
	out := in // want "shallow-copies field Partial\\.Meta"
	out.Tags = slices.Clone(in.Tags)
	return out
}

type StructContainer struct {
	Items []Item
}

func (in StructContainer) Clone() StructContainer {
	out := in
	out.Items = make([]Item, len(in.Items))
	for i := range in.Items {
		out.Items[i] = in.Items[i] // want "shallow-copies field StructContainer\\.Items"
	}
	return out
}

type Nested struct {
	Child Item
}

func (in Nested) Clone() Nested {
	out := in // want "shallow-copies field Nested\\.Child"
	return out
}

type MapLoop struct {
	ByKey map[string]Item
}

func (in MapLoop) Clone() MapLoop {
	out := in
	out.ByKey = make(map[string]Item, len(in.ByKey))
	for k, v := range in.ByKey {
		out.ByKey[k] = v // want "shallow-copies field MapLoop\\.ByKey"
	}
	return out
}

type PtrSlice struct {
	Ptrs []*Item
}

func (in PtrSlice) Clone() PtrSlice {
	out := in
	out.Ptrs = append([]*Item(nil), in.Ptrs...) // want "shallow-copies field PtrSlice\\.Ptrs"
	return out
}

type PtrStruct struct {
	P *Item
}

func (in PtrStruct) Clone() PtrStruct {
	out := in
	p := *in.P
	out.P = &p // want "shallow-copies field PtrStruct\\.P"
	return out
}

type Converted struct {
	Tags []string
}

func (in Converted) Clone() Converted {
	out := Converted(in) // want "shallow-copies field Converted\\.Tags"
	return out
}

type SizedBox struct {
	Tags []string
}

func (in SizedBox) Clone() SizedBox {
	out := SizedBox{Tags: in.Tags} // want "shallow-copies field SizedBox\\.Tags"
	return out
}

type NilPointer struct {
	P *Item
}

func (in *NilPointer) Clone() *NilPointer {
	return nil
}

type PtrReceiverValueReturn struct {
	Tags []string
}

func (in *PtrReceiverValueReturn) Clone() PtrReceiverValueReturn {
	out := *in // want "shallow-copies field PtrReceiverValueReturn\\.Tags"
	return out
}

type NamedResult struct {
	Tags []string
}

func (in NamedResult) Clone() (out NamedResult) {
	out = in // want "shallow-copies field NamedResult\\.Tags"
	return
}

type MapPtr struct {
	ByKey map[string]*Item
}

func (in MapPtr) Clone() MapPtr {
	out := in
	out.ByKey = maps.Clone(in.ByKey) // want "shallow-copies field MapPtr\\.ByKey"
	return out
}

type NestedSlice struct {
	Groups [][]string
}

func (in NestedSlice) Clone() NestedSlice {
	out := in
	out.Groups = slices.Clone(in.Groups) // want "shallow-copies field NestedSlice\\.Groups"
	return out
}

type MapSlice struct {
	ByKey map[string][]string
}

func (in MapSlice) Clone() MapSlice {
	out := in
	out.ByKey = maps.Clone(in.ByKey) // want "shallow-copies field MapSlice\\.ByKey"
	return out
}

type DirectField struct {
	Tags []string
}

func (in DirectField) Clone() DirectField {
	out := DirectField{}
	out.Tags = in.Tags // want "shallow-copies field DirectField\\.Tags"
	return out
}

type PartialBranch struct {
	Tags []string
}

func (in PartialBranch) Clone() PartialBranch {
	out := in // want "shallow-copies field PartialBranch\\.Tags"
	if len(in.Tags) > 0 {
		out.Tags = slices.Clone(in.Tags)
	}
	return out
}

type Child struct {
	Tags []string
	Meta map[string]string
}

type NestedPartialMissing struct {
	Child Child
}

func (in NestedPartialMissing) Clone() NestedPartialMissing {
	out := in // want "shallow-copies field NestedPartialMissing\\.Child"
	out.Child.Tags = slices.Clone(in.Child.Tags)
	return out
}

type PointerSlices struct {
	Items [][]int
}

func (in PointerSlices) Clone() PointerSlices {
	out := in
	out.Items = make([][]int, len(in.Items))
	for i := range in.Items {
		out.Items[i] = in.Items[i] // want "shallow-copies field PointerSlices\\.Items"
	}
	return out
}

type LoopPartialItem struct {
	Tags []string
	P    *int
}

type LoopPartial struct {
	Items []LoopPartialItem
}

func (in LoopPartial) Clone() LoopPartial {
	out := in
	out.Items = slices.Clone(in.Items) // want "shallow-copies field LoopPartial\\.Items"
	for i := range in.Items {
		out.Items[i].Tags = slices.Clone(in.Items[i].Tags)
	}
	return out
}

type LoopBreak struct {
	Items []Item
}

func (in LoopBreak) Clone() LoopBreak {
	out := in
	out.Items = slices.Clone(in.Items) // want "shallow-copies field LoopBreak\\.Items"
	for i := range in.Items {
		out.Items[i].Tags = slices.Clone(in.Items[i].Tags)
		break
	}
	return out
}

type LoopConditional struct {
	Items []Item
}

func (in LoopConditional) Clone() LoopConditional {
	out := in
	out.Items = slices.Clone(in.Items) // want "shallow-copies field LoopConditional\\.Items"
	for i := range in.Items {
		if i == 0 {
			continue
		}
		out.Items[i].Tags = slices.Clone(in.Items[i].Tags)
	}
	return out
}

type DerefReturn struct {
	Tags []string
}

func (in *DerefReturn) Clone() DerefReturn {
	return *in // want "shallow-copies field DerefReturn\\.Tags"
}

type PointerLiteralAlias struct {
	Tags []string
}

func (in PointerLiteralAlias) Clone() *PointerLiteralAlias {
	return &PointerLiteralAlias{Tags: in.Tags} // want "shallow-copies field PointerLiteralAlias\\.Tags"
}

type TimeAndSlice struct {
	At   time.Time
	Tags []string
}

func (in TimeAndSlice) Clone() TimeAndSlice {
	out := in // want "shallow-copies field TimeAndSlice\\.Tags"
	return out
}

func shallowCopyItems(items []Item) []Item {
	return items
}

type ShallowHelper struct {
	Items []Item
}

func (in ShallowHelper) Clone() ShallowHelper {
	out := in
	out.Items = shallowCopyItems(in.Items) // want "shallow-copies field ShallowHelper\\.Items"
	return out
}

type AppendLoopShallow struct {
	Items []Item
}

func (in AppendLoopShallow) Clone() AppendLoopShallow {
	out := in
	out.Items = make([]Item, 0, len(in.Items))
	for _, v := range in.Items {
		out.Items = append(out.Items, v) // want "shallow-copies field AppendLoopShallow\\.Items"
	}
	return out
}

type ArrayRef struct {
	Items [2]Item
}

func (in ArrayRef) Clone() ArrayRef {
	out := in // want "shallow-copies field ArrayRef\\.Items"
	return out
}

type ArrayLoopShallow struct {
	Items [2]Item
}

func (in ArrayLoopShallow) Clone() ArrayLoopShallow {
	out := in // want "shallow-copies field ArrayLoopShallow\\.Items"
	for i := range in.Items {
		out.Items[i] = in.Items[i]
	}
	return out
}

// --- QC regression cases (Issue #14 round 1 blockers) ---

type QC01Tree struct {
	Children []*QC01Tree
}

func (t QC01Tree) Clone() *QC01Tree {
	out := t // want "shallow-copies field QC01Tree\\.Children"
	return &out
}

type QC02Box[T ~[]byte] struct {
	Buf T
}

func (in QC02Box[T]) Clone() QC02Box[T] {
	out := in // want "shallow-copies field QC02Box\\.Buf"
	return out
}

type QC02Row[T ~[]byte] struct {
	Data T
}

type QC02Slice[T ~[]byte] struct {
	Rows []QC02Row[T]
}

func (in QC02Slice[T]) Clone() QC02Slice[T] {
	out := in
	out.Rows = slices.Clone(in.Rows) // want "shallow-copies field QC02Slice\\.Rows"
	return out
}

type QC02Map[T ~[]byte] struct {
	Rows map[string]QC02Row[T]
}

func (in QC02Map[T]) Clone() QC02Map[T] {
	out := in
	out.Rows = maps.Clone(in.Rows) // want "shallow-copies field QC02Map\\.Rows"
	return out
}

type QC03Row struct {
	Bytes []byte
}

type QC03Tail struct {
	Rows []QC03Row
}

func (in QC03Tail) Clone() QC03Tail {
	out := in // want "shallow-copies field QC03Tail\\.Rows"
	for i := 1; i < len(out.Rows); i++ {
		out.Rows[i].Bytes = slices.Clone(in.Rows[i].Bytes)
	}
	return out
}

type QC03Prefix struct {
	Loaded int
	Rows   []QC03Row
}

func (in QC03Prefix) Clone() QC03Prefix {
	out := in // want "shallow-copies field QC03Prefix\\.Rows"
	for i := 0; i < in.Loaded; i++ {
		out.Rows[i].Bytes = slices.Clone(in.Rows[i].Bytes)
	}
	return out
}

type QC03Selected struct {
	Active map[string]bool
	Index  map[string]QC03Row
}

func (in QC03Selected) Clone() QC03Selected {
	out := in // want "shallow-copies field QC03Selected\\.Index"
	out.Active = maps.Clone(in.Active)
	for k := range in.Active {
		row := out.Index[k]
		row.Bytes = slices.Clone(row.Bytes)
		out.Index[k] = row
	}
	return out
}

type QC03SliceView struct {
	Rows []QC03Row
}

func (in QC03SliceView) Clone() QC03SliceView {
	out := in // want "shallow-copies field QC03SliceView\\.Rows"
	for i := range in.Rows[1:] {
		out.Rows[i].Bytes = slices.Clone(in.Rows[i].Bytes)
	}
	return out
}

type QC03LastWrite struct {
	Rows []QC03Row
}

func (in QC03LastWrite) Clone() QC03LastWrite {
	out := in // want "shallow-copies field QC03LastWrite\\.Rows"
	for i := range out.Rows {
		out.Rows[i] = in.Rows[i]
	}
	out.Rows[0].Bytes = slices.Clone(in.Rows[0].Bytes)
	return out
}

type QC04Row struct {
	Data []byte
}

type QC04Backing struct {
	Bytes []QC04Row
}

func (in QC04Backing) Clone() QC04Backing {
	buf := make([]QC04Row, len(in.Bytes))
	out := QC04Backing{Bytes: buf}
	copy(buf, in.Bytes) // want "shallow-copies field QC04Backing\\.Bytes"
	return out
}

type QC04BackingMap struct {
	Index map[string]QC04Row
}

func (in QC04BackingMap) Clone() QC04BackingMap {
	index := make(map[string]QC04Row)
	out := QC04BackingMap{Index: index}
	for k, v := range in.Index {
		index[k] = v // want "shallow-copies field QC04BackingMap\\.Index"
	}
	return out
}

type QC04SameReceiver struct {
	Bytes []byte
}

func (in *QC04SameReceiver) Clone() *QC04SameReceiver {
	out := in
	out.Bytes = slices.Clone(in.Bytes)
	return out // want "shallow-copies field QC04SameReceiver\\.Bytes"
}

type QC05ArrayView struct {
	Bytes  []byte
	Cursor *byte
}

func (in QC05ArrayView) Clone() QC05ArrayView {
	out := QC05ArrayView{Bytes: append([]byte(nil), in.Bytes...)}
	if len(in.Bytes) != 0 {
		out.Cursor = &in.Bytes[0] // want "shallow-copies field QC05ArrayView\\.Cursor"
	}
	return out
}

type QC05ScalarView struct {
	Count  int
	Cursor *int
}

func (in *QC05ScalarView) Clone() *QC05ScalarView {
	return &QC05ScalarView{Count: in.Count, Cursor: &in.Count} // want "shallow-copies field QC05ScalarView\\.Cursor"
}

type QC05PointerView struct {
	Cursor *int
}

func (in QC05PointerView) Clone() QC05PointerView {
	return QC05PointerView{Cursor: &*in.Cursor} // want "shallow-copies field QC05PointerView\\.Cursor"
}

type QC06Row struct {
	Bytes []byte
}

type QC06Partial struct {
	Rows [2]QC06Row
}

func (in QC06Partial) Clone() QC06Partial {
	out := in // want "shallow-copies field QC06Partial\\.Rows"
	row := in.Rows[0]
	row.Bytes = slices.Clone(row.Bytes)
	out.Rows[0] = row
	return out
}

type QC07Bad struct {
	P    *int
	Keep bool
}

func (in QC07Bad) Clone() QC07Bad {
	out := in // want "shallow-copies field QC07Bad\\.P"
	if !in.Keep && in.P != nil {
		n := *in.P
		out.P = &n
	}
	return out
}

type QC10Array struct {
	Rows [1]QC04Row
}

func (in QC10Array) Clone() QC10Array {
	var out QC10Array
	copy(out.Rows[:], in.Rows[:]) // want "shallow-copies field QC10Array\\.Rows"
	return out
}

type QC10Slice struct {
	Rows []QC04Row
}

func (in QC10Slice) Clone() QC10Slice {
	out := QC10Slice{Rows: make([]QC04Row, len(in.Rows))}
	copy(out.Rows[:], in.Rows) // want "shallow-copies field QC10Slice\\.Rows"
	return out
}

type QC10Index struct {
	Rows map[string]QC04Row
}

func (in QC10Index) Clone() QC10Index {
	out := QC10Index{Rows: make(map[string]QC04Row, len(in.Rows))}
	maps.Copy(out.Rows, in.Rows) // want "shallow-copies field QC10Index\\.Rows"
	return out
}

type QC14Details struct {
	Label string
}

type QC14Key struct {
	ID     int
	Detail *QC14Details
}

type QC14Table struct {
	Counts map[QC14Key]int
}

func (in QC14Table) Clone() QC14Table {
	return QC14Table{Counts: maps.Clone(in.Counts)} // want "shallow-copies field QC14Table\\.Counts"
}

type QC15Row struct {
	Bytes []byte
}

type QC15Nested struct {
	Rows []QC15Row
}

func (in QC15Nested) Clone() QC15Nested {
	cloneRows := slices.Clone[[]QC15Row]
	return QC15Nested{Rows: cloneRows(in.Rows)} // want "shallow-copies field QC15Nested\\.Rows"
}

type QC19Row struct {
	Data []byte
}

type QC19Found struct {
	Index   map[string]QC19Row
	Payload []byte
}

func (in QC19Found) Clone() QC19Found {
	v, ok := in.Index["default"]
	if !ok {
		return QC19Found{}
	}
	return QC19Found{Payload: v.Data} // want "shallow-copies field QC19Found\\.Payload"
}

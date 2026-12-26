package nondeterministic_map_first

import (
	"go/ast"
	"go/types"
	"strings"
)

type valueKind uint8

const (
	valIndependent valueKind = iota
	valEntry
	valAggregate
	valCollection
)

type aggregateKind uint8

const (
	aggNone aggregateKind = iota
	aggSum
	aggCount
	aggMin
	aggMax
)

type abstractValue struct {
	kind              valueKind
	hasConst          bool
	constKey          string
	keyAlias          bool
	aggKind           aggregateKind
	unsigned          bool
	collectionUpdated bool
	aliasObj          types.Object
}

func independentValue() abstractValue {
	return abstractValue{kind: valIndependent}
}

func constValue(key string) abstractValue {
	return abstractValue{kind: valIndependent, hasConst: true, constKey: key}
}

func entryValue() abstractValue {
	return abstractValue{kind: valEntry}
}

func (v abstractValue) entryLike() bool {
	return v.kind == valEntry || v.kind == valAggregate || v.kind == valCollection
}

func (v abstractValue) dependsOnEntry() bool {
	if v.hasConst {
		return false
	}
	return v.kind == valEntry
}

func (v abstractValue) sameAs(other abstractValue) bool {
	return v.kind == other.kind &&
		v.hasConst == other.hasConst &&
		v.constKey == other.constKey &&
		v.keyAlias == other.keyAlias &&
		v.aggKind == other.aggKind &&
		v.unsigned == other.unsigned &&
		v.collectionUpdated == other.collectionUpdated &&
		v.aliasObj == other.aliasObj
}

type effectRecord struct {
	kind string
	dep  bool
	sig  string
}

type flowState struct {
	env              map[types.Object]abstractValue
	fields           map[fieldKey]abstractValue
	keyExact         string
	keyNonInvariant  bool
	keyExcluded      map[string]bool
	entryConditional bool
	effects          []effectRecord
}

func newFlowState() *flowState {
	return &flowState{
		env:         make(map[types.Object]abstractValue),
		fields:      make(map[fieldKey]abstractValue),
		keyExcluded: make(map[string]bool),
	}
}

func (s *flowState) clone() *flowState {
	if s == nil {
		return newFlowState()
	}
	out := &flowState{
		env:              make(map[types.Object]abstractValue, len(s.env)),
		fields:           make(map[fieldKey]abstractValue, len(s.fields)),
		keyExact:         s.keyExact,
		keyNonInvariant:  s.keyNonInvariant,
		keyExcluded:      make(map[string]bool, len(s.keyExcluded)),
		entryConditional: s.entryConditional,
		effects:          append([]effectRecord(nil), s.effects...),
	}
	for obj, value := range s.env {
		out.env[obj] = value
	}
	for key, value := range s.fields {
		out.fields[key] = value
	}
	for key, value := range s.keyExcluded {
		out.keyExcluded[key] = value
	}
	return out
}

func (s *flowState) signature() string {
	if s == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("k=")
	b.WriteString(s.keyExact)
	if s.keyNonInvariant {
		b.WriteString("!n")
	}
	if s.entryConditional {
		b.WriteString("!e")
	}
	for _, e := range s.effects {
		b.WriteString("|e=")
		b.WriteString(e.kind)
		b.WriteByte(':')
		b.WriteString(e.sig)
	}
	return b.String()
}

func mergeFlowStates(states []*flowState) *flowState {
	if len(states) == 0 {
		return nil
	}
	if len(states) == 1 {
		return states[0].clone()
	}
	out := states[0].clone()
	for _, next := range states[1:] {
		for obj, nextValue := range next.env {
			old, ok := out.env[obj]
			if !ok {
				out.env[obj] = nextValue
				continue
			}
			out.env[obj] = mergeAbstractValues(old, nextValue)
		}
		for key, nextValue := range next.fields {
			old, ok := out.fields[key]
			if !ok {
				out.fields[key] = nextValue
				continue
			}
			out.fields[key] = mergeAbstractValues(old, nextValue)
		}
		if out.keyExact != next.keyExact {
			out.keyExact = ""
		}
		out.keyNonInvariant = out.keyNonInvariant || next.keyNonInvariant
		out.entryConditional = out.entryConditional || next.entryConditional
		for key := range next.keyExcluded {
			out.keyExcluded[key] = true
		}
		seen := make(map[string]bool, len(out.effects))
		for _, effect := range out.effects {
			seen[effect.kind+":"+effect.sig] = true
		}
		for _, effect := range next.effects {
			key := effect.kind + ":" + effect.sig
			if !seen[key] {
				out.effects = append(out.effects, effect)
				seen[key] = true
			}
		}
	}
	return out
}

func mergeAbstractValues(left, right abstractValue) abstractValue {
	if left.sameAs(right) {
		return left
	}
	out := abstractValue{}
	if left.aliasObj != nil && left.aliasObj == right.aliasObj {
		out.aliasObj = left.aliasObj
	}
	if left.hasConst && right.hasConst && left.constKey == right.constKey {
		out.hasConst = true
		out.constKey = left.constKey
	}
	out.keyAlias = left.keyAlias && right.keyAlias
	switch {
	case left.kind == valAggregate && right.kind == valAggregate && left.aggKind == right.aggKind:
		out.kind = valAggregate
		out.aggKind = left.aggKind
		out.unsigned = left.unsigned && right.unsigned
	case left.kind == valCollection || right.kind == valCollection:
		out.kind = valCollection
		out.collectionUpdated = left.collectionUpdated || right.collectionUpdated
	case left.kind == valEntry || right.kind == valEntry || left.kind == valAggregate || right.kind == valAggregate:
		out.kind = valEntry
	default:
		out.kind = valIndependent
	}
	return out
}

type flowKind uint8

const (
	flowNormal flowKind = iota
	flowReturn
	flowBreak
	flowContinue
	flowGoto
	flowTerminate
)

type flow struct {
	state  *flowState
	kind   flowKind
	branch *ast.BranchStmt
	ret    *ast.ReturnStmt
	target ast.Node
}

type exitKind uint8

const (
	exitReturn exitKind = iota
	exitBreak
)

type exitObservation struct {
	kind              exitKind
	state             *flowState
	ret               *ast.ReturnStmt
	branch            *ast.BranchStmt
	target            ast.Node
	exactKey          string
	entryConditional  bool
	singleton         bool
	values            []abstractValue
	valueKeys         []string
	signature         string
	effects           []effectRecord
	entryDependent    bool
	aggregatePartial  bool
	collectionPartial bool
}

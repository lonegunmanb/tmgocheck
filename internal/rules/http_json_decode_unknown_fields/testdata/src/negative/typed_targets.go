package negative

import (
	"encoding/json"
	"net/http"
)

type typedPayload struct {
	Name string `json:"name"`
}

type recursivePointer *recursivePointer

func allocateRecursivePointer(next recursivePointer) recursivePointer {
	link := new(recursivePointer)
	*link = next
	return link
}

func unassignedInterfaceTarget(r *http.Request) error {
	var dst any
	return json.NewDecoder(r.Body).Decode(&dst)
}

func nilInterfaceTarget(r *http.Request) error {
	var dst any = nil
	return json.NewDecoder(r.Body).Decode(&dst)
}

func nonPointerInterfaceTarget(r *http.Request) error {
	var dst any = typedPayload{Name: "sample"}
	return json.NewDecoder(r.Body).Decode(&dst)
}

func unknownPointerInterfaceTarget(r *http.Request, ptr *typedPayload) error {
	var dst any = ptr
	return json.NewDecoder(r.Body).Decode(&dst)
}

func resetInterfaceTargetToNil(r *http.Request) error {
	var dst any = new(typedPayload)
	dst = nil
	return json.NewDecoder(r.Body).Decode(&dst)
}

func resetInterfaceTargetToValue(r *http.Request) error {
	var dst any = new(typedPayload)
	dst = typedPayload{Name: "sample"}
	return json.NewDecoder(r.Body).Decode(&dst)
}

func interfaceTargetHoldingMapStringAny(r *http.Request) error {
	var dst any = new(map[string]any)
	return json.NewDecoder(r.Body).Decode(&dst)
}

func interfaceTargetHoldingRawMessage(r *http.Request) error {
	var dst any = new(json.RawMessage)
	return json.NewDecoder(r.Body).Decode(&dst)
}

func interfaceTargetHoldingOpenInterface(r *http.Request) error {
	var dst any = new(any)
	return json.NewDecoder(r.Body).Decode(&dst)
}

func interfaceTargetFromNilPointerLocal(r *http.Request) error {
	var ptr *typedPayload
	var dst any = ptr
	return json.NewDecoder(r.Body).Decode(&dst)
}

func resetInterfaceTargetToUnknown(r *http.Request, other any) error {
	var dst any = new(typedPayload)
	dst = other
	return json.NewDecoder(r.Body).Decode(&dst)
}

func resetInterfaceTargetOnBothBranches(r *http.Request, cond bool) error {
	var dst any = new(typedPayload)
	if cond {
		dst = nil
	} else {
		dst = nil
	}
	return json.NewDecoder(r.Body).Decode(&dst)
}

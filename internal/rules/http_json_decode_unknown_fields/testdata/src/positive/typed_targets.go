package positive

import (
	"encoding/json"
	"net/http"
)

type typedPayload struct {
	Name string `json:"name"`
}

type recursivePointer *recursivePointer

func recursivePointerTarget(r *http.Request) error {
	var link recursivePointer
	return json.NewDecoder(r.Body).Decode(&link) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func genericDecodeTarget[T any](r *http.Request) error {
	var dst T
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func instantiateGenericDecodeTarget(r *http.Request) error {
	return genericDecodeTarget[typedPayload](r)
}

func initializedInterfaceTarget(r *http.Request) error {
	var dst any = new(typedPayload)
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func assignedInterfaceTarget(r *http.Request) error {
	var dst any
	dst = new(typedPayload)
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func interfaceTargetAlias(r *http.Request) error {
	var dst any = new(typedPayload)
	alias := dst
	return json.NewDecoder(r.Body).Decode(&alias) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func interfaceTargetFromPointerLocal(r *http.Request) error {
	ptr := new(typedPayload)
	var dst any = ptr
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func compositePointerInterfaceTarget(r *http.Request) error {
	var dst any = &typedPayload{Name: "sample"}
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func interfaceTargetMapOfStruct(r *http.Request) error {
	var dst any = new(map[string]typedPayload)
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func interfaceTargetPassedDirectly(r *http.Request) error {
	var dst any = new(typedPayload)
	return json.NewDecoder(r.Body).Decode(dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func interfaceTargetAssignedOnBranch(r *http.Request, useConcrete bool) error {
	var dst any
	if useConcrete {
		dst = new(typedPayload)
	}
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

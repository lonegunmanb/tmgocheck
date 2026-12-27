package positive

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
)

type flowPayload struct {
	Name string `json:"name"`
}

func conditionalDisallow(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	if cond {
		dec.DisallowUnknownFields()
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func switchMissingBranch(w http.ResponseWriter, r *http.Request, mode int) {
	dec := json.NewDecoder(r.Body)
	switch mode {
	case 1:
		dec.DisallowUnknownFields()
	default:
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func switchWithoutDefault(w http.ResponseWriter, r *http.Request, mode int) {
	dec := json.NewDecoder(r.Body)
	switch mode {
	case 1:
		dec.DisallowUnknownFields()
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func loopDisallowAfterDecode(w http.ResponseWriter, r *http.Request, n int) {
	dec := json.NewDecoder(r.Body)
	for i := 0; i < n; i++ {
		var req flowPayload
		_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
		dec.DisallowUnknownFields()
	}
}

func rangeLoopDisallowAfterDecode(w http.ResponseWriter, r *http.Request, items []int) {
	dec := json.NewDecoder(r.Body)
	for range items {
		var req flowPayload
		_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
		dec.DisallowUnknownFields()
	}
}

func loopReassignsDecoder(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	for i := 0; i < 2; i++ {
		var req flowPayload
		_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
		if cond {
			dec = json.NewDecoder(r.Body)
		}
	}
}

func loopDisallowNotGuaranteedAfterLoop(w http.ResponseWriter, r *http.Request, n int) {
	dec := json.NewDecoder(r.Body)
	for i := 0; i < n; i++ {
		dec.DisallowUnknownFields()
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func branchDisallow(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	if cond {
		_ = dec.Decode(&flowPayload{}) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
		dec.DisallowUnknownFields()
	}
	_ = dec.Decode(&flowPayload{}) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func reassignedAfterDisallow(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	dec = json.NewDecoder(r.Body)
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func aliasDisallowThenReassign(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	alias := dec
	alias.DisallowUnknownFields()
	dec = json.NewDecoder(r.Body)
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func aliasKeepsOriginalDecoder(w http.ResponseWriter, r *http.Request, data []byte) {
	dec := json.NewDecoder(r.Body)
	alias := dec
	dec = json.NewDecoder(bytes.NewReader(data))
	var req flowPayload
	_ = alias.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
	_ = dec.Decode(&req)
}

func selectCaseDecode(w http.ResponseWriter, r *http.Request, ch <-chan struct{}) {
	dec := json.NewDecoder(r.Body)
	select {
	case <-ch:
		var req flowPayload
		_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
	default:
	}
}

func selectMissingCaseDisallow(w http.ResponseWriter, r *http.Request, ch <-chan struct{}) {
	dec := json.NewDecoder(r.Body)
	select {
	case <-ch:
		dec.DisallowUnknownFields()
	default:
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func loopContinuePostReassignsDecoder(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	for i := 0; i < 2; i, dec = i+1, json.NewDecoder(r.Body) {
		var req flowPayload
		_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
		continue
	}
}

func shadowedTrueLoopMayNotRun(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	true := cond
	for true {
		dec.DisallowUnknownFields()
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func shadowedFalseLoopMayRun(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	false := cond
	for false {
		var req flowPayload
		_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
	}
}

func rangeContinueReassignsDecoder(w http.ResponseWriter, r *http.Request, items []int) {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	for range items {
		var req flowPayload
		_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
		dec = json.NewDecoder(r.Body)
		continue
	}
}

func conditionalDecoderReassignedToOtherReader(w http.ResponseWriter, r *http.Request, resp *http.Response, cond bool) {
	dec := json.NewDecoder(r.Body)
	if cond {
		dec = json.NewDecoder(resp.Body)
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func conditionalDecoderFromOtherReader(w http.ResponseWriter, r *http.Request, resp *http.Response, cond bool) {
	dec := json.NewDecoder(resp.Body)
	if cond {
		dec = json.NewDecoder(r.Body)
	}
	var req flowPayload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func conditionalRequestBodyReassigned(w http.ResponseWriter, r *http.Request, cond bool, data []byte) {
	body := r.Body
	if cond {
		body = io.NopCloser(bytes.NewReader(data))
	}
	var req flowPayload
	_ = json.NewDecoder(body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

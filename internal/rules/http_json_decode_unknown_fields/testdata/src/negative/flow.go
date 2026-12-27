package negative

import (
	"encoding/json"
	"net/http"
)

type flowPayload struct {
	Name string `json:"name"`
}

func ifElseDisallow(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	if cond {
		dec.DisallowUnknownFields()
	} else {
		dec.DisallowUnknownFields()
	}
	var req flowPayload
	_ = dec.Decode(&req)
}

func disallowBeforeDecodeAfterGuard(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	if !cond {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	dec.DisallowUnknownFields()
	var req flowPayload
	_ = dec.Decode(&req)
}

func disallowInIfInit(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	if dec.DisallowUnknownFields(); cond {
		var req flowPayload
		_ = dec.Decode(&req)
	}
}

func disallowInSwitchInit(w http.ResponseWriter, r *http.Request, mode int) {
	dec := json.NewDecoder(r.Body)
	switch dec.DisallowUnknownFields(); mode {
	case 1:
		var req flowPayload
		_ = dec.Decode(&req)
	default:
		var req flowPayload
		_ = dec.Decode(&req)
	}
}

func disallowInForInit(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	for dec.DisallowUnknownFields(); cond; {
		var req flowPayload
		_ = dec.Decode(&req)
	}
}

func disallowInLoopBeforeDecode(w http.ResponseWriter, r *http.Request, n int) {
	dec := json.NewDecoder(r.Body)
	for i := 0; i < n; i++ {
		dec.DisallowUnknownFields()
		var req flowPayload
		_ = dec.Decode(&req)
	}
}

func rangeLoopDisallowBeforeDecode(w http.ResponseWriter, r *http.Request, items []int) {
	dec := json.NewDecoder(r.Body)
	for range items {
		dec.DisallowUnknownFields()
		var req flowPayload
		_ = dec.Decode(&req)
	}
}

func unconditionalLoopDisallowBeforeBreak(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	for {
		dec.DisallowUnknownFields()
		if cond {
			break
		}
	}
	var req flowPayload
	_ = dec.Decode(&req)
}

func constantTrueLoopDisallowBeforeBreak(w http.ResponseWriter, r *http.Request, cond bool) {
	dec := json.NewDecoder(r.Body)
	for true {
		dec.DisallowUnknownFields()
		if cond {
			break
		}
	}
	var req flowPayload
	_ = dec.Decode(&req)
}

func constantFalseLoopNeverDecodes(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for false {
		var req flowPayload
		_ = dec.Decode(&req)
	}
	_ = dec
}

func switchAllBranchesDisallow(w http.ResponseWriter, r *http.Request, mode int) {
	dec := json.NewDecoder(r.Body)
	switch mode {
	case 1:
		dec.DisallowUnknownFields()
	default:
		dec.DisallowUnknownFields()
	}
	var req flowPayload
	_ = dec.Decode(&req)
}

func selectAllCasesDisallow(w http.ResponseWriter, r *http.Request, ch <-chan struct{}) {
	dec := json.NewDecoder(r.Body)
	select {
	case <-ch:
		dec.DisallowUnknownFields()
	default:
		dec.DisallowUnknownFields()
	}
	var req flowPayload
	_ = dec.Decode(&req)
}

func rangeContinueDisallowBeforeDecode(w http.ResponseWriter, r *http.Request, items []int) {
	dec := json.NewDecoder(r.Body)
	for range items {
		dec.DisallowUnknownFields()
		var req flowPayload
		_ = dec.Decode(&req)
		continue
	}
}

func conditionalDecoderReassignedThenDisallow(w http.ResponseWriter, r *http.Request, resp *http.Response, cond bool) {
	dec := json.NewDecoder(r.Body)
	if cond {
		dec = json.NewDecoder(resp.Body)
	}
	dec.DisallowUnknownFields()
	var req flowPayload
	_ = dec.Decode(&req)
}

func conditionalDecoderReassignedSafe(w http.ResponseWriter, r *http.Request, resp *http.Response, cond bool) {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if cond {
		dec = json.NewDecoder(resp.Body)
	}
	var req flowPayload
	_ = dec.Decode(&req)
}

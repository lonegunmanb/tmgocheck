package positive

import (
	"encoding/json"
	"net/http"
)

type payload struct {
	Name string `json:"name"`
}

func directInline(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = json.NewDecoder(r.Body).Decode(&req) // want "json\\.Decoder\\.Decode on an HTTP request body accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func assignedDecoder(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func varDeclaredDecoder(w http.ResponseWriter, r *http.Request) {
	var req payload
	var dec = json.NewDecoder(r.Body)
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func reassignedDecoder(w http.ResponseWriter, r *http.Request) {
	var req payload
	var dec *json.Decoder
	dec = json.NewDecoder(r.Body)
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func decoderAlias(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	alias := dec
	_ = alias.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func requestBodyAlias(w http.ResponseWriter, r *http.Request) {
	var req payload
	body := r.Body
	dec := json.NewDecoder(body)
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func requestOnlyHelper(r *http.Request) {
	var req payload
	_ = json.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

type server struct{}

func (server) Handle(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = json.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func registerLiteralHandler() {
	http.HandleFunc("/literal", func(w http.ResponseWriter, r *http.Request) {
		var req payload
		_ = json.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
	})
}

func closureUsesOuterRequest(w http.ResponseWriter, r *http.Request) {
	fn := func() {
		var req payload
		_ = json.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
	}
	fn()
}

func decodeInIfInit(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	var req payload
	if err := dec.Decode(&req); err != nil { // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func decodeInDefer(w http.ResponseWriter, r *http.Request) {
	var req payload
	defer json.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func decodeInGo(w http.ResponseWriter, r *http.Request) {
	var req payload
	go json.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func decodeIntoMapOfStruct(w http.ResponseWriter, r *http.Request) {
	var dst map[string]payload
	_ = json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

type envelope struct {
	Data json.RawMessage `json:"data"`
}

func decodeIntoEnvelope(w http.ResponseWriter, r *http.Request) {
	var dst envelope
	_ = json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func decodeIntoSlice(w http.ResponseWriter, r *http.Request) {
	var dst []payload
	_ = json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func decodeIntoPointerToPayload(w http.ResponseWriter, r *http.Request) {
	var dst *payload
	_ = json.NewDecoder(r.Body).Decode(&dst) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func disallowOnDifferentDecoder(w http.ResponseWriter, r *http.Request) {
	first := json.NewDecoder(r.Body)
	second := json.NewDecoder(r.Body)
	second.DisallowUnknownFields()
	var req payload
	_ = first.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func disallowAfterDecode(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	var req payload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
	dec.DisallowUnknownFields()
}

func disallowInGo(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	go dec.DisallowUnknownFields()
	var req payload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func disallowInDefer(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	defer dec.DisallowUnknownFields()
	var req payload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

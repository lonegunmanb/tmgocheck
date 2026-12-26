package positive

import (
	"encoding/json"
	"io"
	"net/http"
)

type payload struct {
	Name string `json:"name"`
}

type responseWriterAlias = http.ResponseWriter

type requestAlias = http.Request

type server struct{}

func directInline(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = json.NewDecoder(r.Body).Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

func assignedDecoder(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil { // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func firstDecodeComparedToEOF(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != io.EOF { // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
		http.Error(w, "invalid body", http.StatusBadRequest)
	}
}

func secondDecodeOnlyChecksNil(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil { // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); err != nil { // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func retryLoopIsNotStreaming(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	for attempt := 0; attempt < 2; attempt++ {
		if err := dec.Decode(&req); err != nil { // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
	}
}

func multipleDecoders(w http.ResponseWriter, r *http.Request) {
	var req payload
	first := json.NewDecoder(r.Body)
	second := json.NewDecoder(r.Body)
	_ = first.Decode(&req)  // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
	_ = second.Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

func decoderAlias(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	alias := dec
	_ = alias.Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

func varDeclaredDecoder(w http.ResponseWriter, r *http.Request) {
	var req payload
	var dec = json.NewDecoder(r.Body)
	_ = dec.Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

func reassignedDecoder(w http.ResponseWriter, r *http.Request) {
	var req payload
	var dec *json.Decoder
	dec = json.NewDecoder(r.Body)
	_ = dec.Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

func (server) Handle(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = json.NewDecoder(r.Body).Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

func aliasedTypes(w responseWriterAlias, r *requestAlias) {
	var req payload
	_ = json.NewDecoder(r.Body).Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

func extraParameter(w http.ResponseWriter, r *http.Request, label string) {
	var req payload
	_ = json.NewDecoder(r.Body).Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
	_ = label
}

func registerLiteralHandler() {
	http.HandleFunc("/literal", func(w http.ResponseWriter, r *http.Request) {
		var req payload
		_ = json.NewDecoder(r.Body).Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
	})
}

func discardedMore(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	_ = dec.Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
	_ = dec.More()
}

func moreBeforeDecode(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if dec.More() {
		http.Error(w, "unexpected data", http.StatusBadRequest)
		return
	}
	_ = dec.Decode(&req) // want "json\\.Decoder\\.Decode in an HTTP handler accepts trailing JSON data; decode once more and require io\\.EOF \\(or reject dec\\.More\\(\\)\\)"
}

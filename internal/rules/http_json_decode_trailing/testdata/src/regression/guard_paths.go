package regression

import (
	"encoding/json"
	"io"
	"net/http"
)

func optionalEOFOnlyInStrictMode(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("mode") == "strict" {
		if dec.Decode(&struct{}{}) != io.EOF {
			http.Error(w, "trailing JSON", http.StatusBadRequest)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func shortCircuitedMoreGuard(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("mode") == "strict" && dec.More() {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func deferredMoreAfterSuccess(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer func() {
		if dec.More() {
			w.WriteHeader(http.StatusBadRequest)
		}
	}()
	w.WriteHeader(http.StatusNoContent)
}

func siblingPreviewAndSubmit(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if r.URL.Query().Has("preview") {
		if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func unconditionalEOFGuard(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func unconditionalStoredMoreGuard(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	extra := dec.More()
	if extra {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

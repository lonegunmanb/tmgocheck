package regression

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func telemetryOnlyMore(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	extra := dec.More()
	observe(extra)
	w.WriteHeader(http.StatusNoContent)
}

func telemetryOnlySecondDecode(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	observe(dec.Decode(&struct{}{}) != io.EOF) // want "accepts trailing JSON data"
	w.WriteHeader(http.StatusNoContent)
}

func secondDecodeRejectsOnlyOtherErrors(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); err != nil && err != io.EOF { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func switchObservesBothArms(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch dec.Decode(&struct{}{}) { // want "accepts trailing JSON data"
	case io.EOF:
		observe(false)
	default:
		observe(true)
	}
	w.WriteHeader(http.StatusNoContent)
}

func storedMoreRejectsTrailing(w http.ResponseWriter, r *http.Request) {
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

func directSecondDecodeRejectsTrailing(w http.ResponseWriter, r *http.Request) {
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

func storedErrorRejectsTrailing(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	end := dec.Decode(&struct{}{})
	if !errors.Is(end, io.EOF) {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func switchRejectsTrailing(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	end := dec.Decode(&struct{}{})
	switch end {
	case io.EOF:
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
}

func returningUncheckedDecodeError(w http.ResponseWriter, r *http.Request) error {
	dec := json.NewDecoder(r.Body)
	err := dec.Decode(&payload{}) // want "accepts trailing JSON data"
	return err
}

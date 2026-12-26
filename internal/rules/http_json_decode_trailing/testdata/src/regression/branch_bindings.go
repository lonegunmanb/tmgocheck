package regression

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func branchInitializedDecoder(w http.ResponseWriter, r *http.Request) {
	var dec *json.Decoder
	if r.Header.Get("Content-Encoding") == "gzip" {
		body, err := gzip.NewReader(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer body.Close()
		dec = json.NewDecoder(body)
	} else {
		dec = json.NewDecoder(r.Body)
	}
	if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func blockAssignedTrailingError(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var end error
	{
		end = dec.Decode(&struct{}{})
	}
	if end != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func branchAssignedTrailingError(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var end error
	if r.URL.Query().Has("strict") {
		end = dec.Decode(&struct{}{})
	} else {
		end = dec.Decode(&struct{}{})
	}
	if end != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parallelDecoderSwap(w http.ResponseWriter, r *http.Request) {
	primary, secondary := json.NewDecoder(r.Body), json.NewDecoder(strings.NewReader("{}"))
	primary, secondary = secondary, primary
	if err := secondary.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := primary.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if primary.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

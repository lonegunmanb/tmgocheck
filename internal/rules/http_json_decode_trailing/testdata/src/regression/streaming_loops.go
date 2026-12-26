package regression

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func conditionLoopOneShot(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for dec.Decode(&payload{}) == nil { // want "accepts trailing JSON data"
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Error(w, "invalid JSON", http.StatusBadRequest)
}

func fixedLoopWithUnrelatedReaderEOF(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	meta := strings.NewReader(r.Header.Get("X-Meta"))
	for attempt := 0; attempt < 1; attempt++ {
		if err := dec.Decode(&payload{}); err != nil { // want "accepts trailing JSON data"
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, err := meta.ReadByte(); err != nil && err != io.EOF {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func loopLocalAliasStream(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for {
		stream := dec
		if err := stream.Decode(&payload{}); err != nil {
			if err == io.EOF {
				break
			}
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func loopDelegatedErrorExit(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for {
		if err := dec.Decode(&payload{}); err != nil {
			finishStream(w, err)
			return
		}
	}
}

func finishStream(w http.ResponseWriter, err error) {
	if err == io.EOF {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

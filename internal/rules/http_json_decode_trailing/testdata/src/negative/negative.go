package negative

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

type payload struct {
	Name string `json:"name"`
}

func trailingDecodeComparedToEOF(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
	}
}

func directTrailingComparison(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	_ = dec.Decode(&req)
	if dec.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
	}
}

func trailingDecodeCheckedWithErrorsIs(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
	}
}

func reversedEOFComparison(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	_ = dec.Decode(&req)
	if io.EOF != dec.Decode(&struct{}{}) {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
	}
}

func switchEOFCheck(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	err := dec.Decode(&struct{}{})
	switch err {
	case io.EOF:
		return
	default:
		http.Error(w, "trailing JSON", http.StatusBadRequest)
	}
}

func moreRejectsTrailingData(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if dec.More() {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
	}
}

func storedMoreCheck(w http.ResponseWriter, r *http.Request) {
	var req payload
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	hasMore := dec.More()
	if hasMore {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
	}
}

func streamingMoreLoop(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for dec.More() {
		var item payload
		if err := dec.Decode(&item); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
}

func streamingDecodeCondition(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for dec.Decode(&payload{}) == nil {
	}
}

func streamingInitAndPost(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for err := dec.Decode(&payload{}); err == nil; err = dec.Decode(&payload{}) {
	}
}

func streamingWithEOFBreak(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for {
		var item payload
		if err := dec.Decode(&item); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
}

func streamingWithMoreBreak(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	for {
		if !dec.More() {
			break
		}
		var item payload
		if err := dec.Decode(&item); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
}

func centralizedHandlerHelper(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func handlerUsingCentralizedHelper(w http.ResponseWriter, r *http.Request) {
	var req payload
	if err := centralizedHandlerHelper(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func decodeFromRequestOnly(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}

func handlerUsingRequestOnlyHelper(w http.ResponseWriter, r *http.Request) {
	var req payload
	if err := decodeFromRequestOnly(r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func nonHandlerRequestFunction(r *http.Request) {
	_ = json.NewDecoder(r.Body).Decode(&payload{})
}

func wrongResponseWriterType(w any, r *http.Request) {
	_ = json.NewDecoder(r.Body).Decode(&payload{})
	_ = w
}

func valueRequest(w http.ResponseWriter, r http.Request) {
	_ = json.NewDecoder(r.Body).Decode(&payload{})
}

func requestWithoutResponseWriter(r *http.Request, dst any) {
	_ = json.NewDecoder(r.Body).Decode(dst)
}

type customDecoder struct{}

func (*customDecoder) Decode(any) error { return nil }

func customDecoderType(w http.ResponseWriter, r *http.Request) {
	var dec customDecoder
	_ = dec.Decode(&payload{})
	_ = r
}

func decoderParameter(w http.ResponseWriter, r *http.Request, dec *json.Decoder) {
	_ = dec.Decode(&payload{})
	_ = w
	_ = r
}

func allocatedDecoder(w http.ResponseWriter, r *http.Request) {
	dec := new(json.Decoder)
	_ = dec.Decode(&payload{})
	_ = w
	_ = r
}

func decodeVerifiedInAnotherHelper(dec *json.Decoder, dst any) error {
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func delegatedVerification(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := decodeVerifiedInAnotherHelper(dec, &payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func onlyReadsRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(r.URL.Query().Get("value")))
}

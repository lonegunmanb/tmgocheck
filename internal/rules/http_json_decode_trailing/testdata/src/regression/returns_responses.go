package regression

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func returningInlineUncheckedDecodeError(w http.ResponseWriter, r *http.Request) error {
	var dst payload
	return json.NewDecoder(r.Body).Decode(&dst) // want "accepts trailing JSON data"
}

func returningAssignedUncheckedDecodeError(w http.ResponseWriter, r *http.Request) error {
	var dst payload
	err := json.NewDecoder(r.Body).Decode(&dst) // want "accepts trailing JSON data"
	return err
}

func returningVerifiedDecodeError(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func returningVerifiedDecodeWithConcreteError(w http.ResponseWriter, r *http.Request) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		return err
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return invalidJSON("expected one JSON value")
	}
	return nil
}

type badRequest struct {
	message string
}

func (e badRequest) Error() string {
	return e.message
}

func (e badRequest) StatusCode() int {
	return http.StatusBadRequest
}

func invalidJSON(message string) badRequest {
	return badRequest{message: message}
}

func earlyHintsBeforeUncheckedDecode(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Link", "</assets/app.css>; rel=preload; as=style")
	w.WriteHeader(http.StatusEarlyHints)
	dec := json.NewDecoder(r.Body)
	var dst payload
	if err := dec.Decode(&dst); err != nil { // want "accepts trailing JSON data"
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func earlyHintsBeforeEOFGuard(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&payload{}); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusEarlyHints)
	if dec.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "trailing JSON", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

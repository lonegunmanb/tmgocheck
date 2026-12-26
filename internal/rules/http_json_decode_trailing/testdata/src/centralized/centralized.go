package centralized

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

type payload struct {
	Name string `json:"name"`
}

func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func DecodeWithMore(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing JSON")
	}
	return nil
}

func Handler(w http.ResponseWriter, r *http.Request) {
	var req payload
	if err := Decode(w, r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

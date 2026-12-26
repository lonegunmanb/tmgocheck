package negative

import (
	jsonalias "encoding/json"
	"errors"
	ioalias "io"
	nhttp "net/http"
)

func aliasedImportsCheckEOF(w nhttp.ResponseWriter, r *nhttp.Request) {
	var req payload
	dec := jsonalias.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		nhttp.Error(w, err.Error(), nhttp.StatusBadRequest)
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, ioalias.EOF) {
		nhttp.Error(w, "trailing JSON", nhttp.StatusBadRequest)
	}
}

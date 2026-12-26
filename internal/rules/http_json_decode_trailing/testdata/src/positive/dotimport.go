package positive

import (
	. "encoding/json"
	"net/http"
)

func dotImportedNewDecoder(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = NewDecoder(r.Body).Decode(&req) // want "accepts trailing JSON data"
}

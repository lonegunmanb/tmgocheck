package positive

import (
	. "encoding/json"
	nhttp "net/http"
)

func dotImport(w nhttp.ResponseWriter, r *nhttp.Request) {
	var req payload
	_ = NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

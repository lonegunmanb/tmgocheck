package positive

import (
	jsonalias "encoding/json"
	"io"
	nhttp "net/http"
)

func aliasedImports(w nhttp.ResponseWriter, r *nhttp.Request) {
	var req payload
	_ = jsonalias.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func methodExpressionDecode(w nhttp.ResponseWriter, r *nhttp.Request) {
	dec := jsonalias.NewDecoder(r.Body)
	var req payload
	_ = (*jsonalias.Decoder).Decode(dec, &req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

type wrappedRequest struct {
	*nhttp.Request
}

func embeddedRequest(w nhttp.ResponseWriter, r *wrappedRequest) {
	var req payload
	_ = jsonalias.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func valueRequest(w nhttp.ResponseWriter, r nhttp.Request) {
	var req payload
	_ = jsonalias.NewDecoder(r.Body).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func bodyConversion(w nhttp.ResponseWriter, r *nhttp.Request) {
	body := io.ReadCloser(r.Body)
	dec := jsonalias.NewDecoder(body)
	var req payload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func parenthesizedBodyConversion(w nhttp.ResponseWriter, r *nhttp.Request) {
	body := (io.ReadCloser)(r.Body)
	dec := jsonalias.NewDecoder(body)
	var req payload
	_ = dec.Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func parenthesizedInline(w nhttp.ResponseWriter, r *nhttp.Request) {
	var req payload
	_ = (jsonalias.NewDecoder(r.Body)).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

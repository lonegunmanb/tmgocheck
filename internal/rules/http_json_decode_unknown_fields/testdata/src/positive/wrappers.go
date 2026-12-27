package positive

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
)

func maxBytesReaderDecode(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func nestedReaderWrappersDecode(w http.ResponseWriter, r *http.Request) {
	var req payload
	body := io.TeeReader(io.LimitReader(r.Body, 1024), io.Discard)
	_ = json.NewDecoder(bufio.NewReader(body)).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func readerSizeWrapperDecode(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = json.NewDecoder(bufio.NewReaderSize(r.Body, 4096)).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

func nopCloserWrapperDecode(w http.ResponseWriter, r *http.Request) {
	var req payload
	_ = json.NewDecoder(io.NopCloser(r.Body)).Decode(&req) // want "accepts unknown JSON fields; call dec\\.DisallowUnknownFields\\(\\) before decoding"
}

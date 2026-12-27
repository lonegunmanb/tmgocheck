package negative

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func maxBytesReaderDisallowBeforeDecode(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	var req payload
	_ = dec.Decode(&req)
}

func nonRequestReaderWrappers(w http.ResponseWriter, r *http.Request, resp *http.Response, data []byte) {
	var req payload
	_ = json.NewDecoder(bufio.NewReader(bytes.NewReader(data))).Decode(&req)
	_ = json.NewDecoder(io.LimitReader(strings.NewReader("{}"), 10)).Decode(&req)
	_ = json.NewDecoder(io.TeeReader(bytes.NewReader(data), io.Discard)).Decode(&req)
	_ = json.NewDecoder(http.MaxBytesReader(w, resp.Body, 1024)).Decode(&req)
	_ = r
}

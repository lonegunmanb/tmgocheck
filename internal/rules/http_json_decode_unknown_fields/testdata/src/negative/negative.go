package negative

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
)

type payload struct {
	Name string `json:"name"`
}

func disallowBeforeDecode(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req payload
	_ = dec.Decode(&req)
}

func disallowOnAliasBeforeDecode(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	alias := dec
	alias.DisallowUnknownFields()
	var req payload
	_ = dec.Decode(&req)
}

func disallowViaMethodExpression(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	(*json.Decoder).DisallowUnknownFields(dec)
	var req payload
	_ = dec.Decode(&req)
}

func otherReaders(w http.ResponseWriter, r *http.Request, resp *http.Response, f *os.File, data []byte) {
	var req payload
	_ = json.NewDecoder(bytes.NewReader(data)).Decode(&req)
	_ = json.NewDecoder(strings.NewReader("{}")).Decode(&req)
	_ = json.NewDecoder(f).Decode(&req)
	_ = json.NewDecoder(os.Stdin).Decode(&req)
	_ = json.NewDecoder(resp.Body).Decode(&req)
	_ = json.NewDecoder(io.NopCloser(bytes.NewReader(data))).Decode(&req)
	_ = w
	_ = r
}

func responseBodyAlias(resp *http.Response) {
	var req payload
	body := resp.Body
	_ = json.NewDecoder(body).Decode(&req)
}

func decoderReassignedToOtherReader(w http.ResponseWriter, r *http.Request, resp *http.Response) {
	dec := json.NewDecoder(r.Body)
	dec = json.NewDecoder(resp.Body)
	var req payload
	_ = dec.Decode(&req)
}

func requestBodyReassigned(w http.ResponseWriter, r *http.Request, data []byte) {
	body := r.Body
	body = io.NopCloser(bytes.NewReader(data))
	var req payload
	_ = json.NewDecoder(body).Decode(&req)
}

func decodeIntoAny(w http.ResponseWriter, r *http.Request) {
	var dst any
	_ = json.NewDecoder(r.Body).Decode(&dst)
}

func decodeIntoEmptyInterface(w http.ResponseWriter, r *http.Request) {
	var dst interface{}
	_ = json.NewDecoder(r.Body).Decode(&dst)
}

func decodeIntoMapStringAny(w http.ResponseWriter, r *http.Request) {
	var dst map[string]any
	_ = json.NewDecoder(r.Body).Decode(&dst)
}

func decodeIntoRawMessage(w http.ResponseWriter, r *http.Request) {
	var dst json.RawMessage
	_ = json.NewDecoder(r.Body).Decode(&dst)
}

func decodeIntoRawMessagePointer(w http.ResponseWriter, r *http.Request) {
	var dst *json.RawMessage
	_ = json.NewDecoder(r.Body).Decode(&dst)
}

type openPayload = any
type openMap = map[string]any
type rawPayload = json.RawMessage

func decodeIntoAliases(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	var a openPayload
	var m openMap
	var raw rawPayload
	_ = dec.Decode(&a)
	_ = dec.Decode(&m)
	_ = dec.Decode(&raw)
}

type definedEmpty any
type definedMap map[string]any

func decodeIntoDefinedOpenTypes(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(r.Body)
	var a definedEmpty
	var m definedMap
	_ = dec.Decode(&a)
	_ = dec.Decode(&m)
}

type customRequest struct {
	Body io.ReadCloser
}

func customRequestBody(req *customRequest) {
	var dst payload
	_ = json.NewDecoder(req.Body).Decode(&dst)
}

type bodyCarrier interface {
	Body() io.ReadCloser
}

func interfaceBody(c bodyCarrier) {
	var dst payload
	_ = json.NewDecoder(c.Body()).Decode(&dst)
}

type customDecoder struct{}

func (*customDecoder) Decode(any) error       { return nil }
func (*customDecoder) DisallowUnknownFields() {}

func customDecoderUse(w http.ResponseWriter, r *http.Request) {
	var dec customDecoder
	var req payload
	_ = dec.Decode(&req)
	dec.DisallowUnknownFields()
	_ = w
	_ = r
}

func decoderParameter(w http.ResponseWriter, r *http.Request, dec *json.Decoder) {
	var req payload
	_ = dec.Decode(&req)
	_ = w
	_ = r
}

func allocatedDecoder(w http.ResponseWriter, r *http.Request) {
	dec := new(json.Decoder)
	var req payload
	_ = dec.Decode(&req)
	_ = w
	_ = r
}

func decoderFromResponseBodyOnly(resp *http.Response) {
	dec := json.NewDecoder(resp.Body)
	var req payload
	_ = dec.Decode(&req)
}

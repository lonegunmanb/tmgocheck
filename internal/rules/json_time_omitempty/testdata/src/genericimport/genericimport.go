package genericimport

import (
	"encoding/json"
	"io"
	"time"

	"dto"
)

var value dto.Response[time.Time] // want `field Response\.Next has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps.*imported field dto\.Response\.Next`
var pointer dto.Response[*time.Time]

func writeValue() {
	_ = dto.Write(io.Discard, time.Time{}) // want `field Entry\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps.*imported field dto\.Entry\.At`
	_ = dto.Write(io.Discard, (*time.Time)(nil))
}

func factoryValue() {
	_, _ = json.Marshal(dto.Factory(time.Time{})()) // want `field Entry\.At has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps.*imported field dto\.Entry\.At`
	_, _ = json.Marshal(dto.Factory((*time.Time)(nil))())
}

func makeValue() {
	_, _ = json.Marshal(dto.Make(dto.Settings{}, "patch")()) // want `field State\.UpdatedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps.*imported field dto\.State\.UpdatedAt`
	_, _ = json.Marshal(dto.MakeControl("patch")())          // want `field State\.UpdatedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps.*imported field dto\.State\.UpdatedAt`
}

func refreshValue() {
	_, _ = json.Marshal(dto.Refresh(dto.Request{}, "patch")) // want `field State\.UpdatedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps.*imported field dto\.State\.UpdatedAt`
	_, _ = json.Marshal(dto.RefreshControl("patch"))         // want `field State\.UpdatedAt has type time\.Time with json "omitempty"; omitempty does not omit zero timestamps.*imported field dto\.State\.UpdatedAt`
}

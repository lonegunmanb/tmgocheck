package importcollision

import (
	"time"

	v1dto "v1/dto"
	v2dto "v2/dto"
)

type Page[T any] struct {
	Left  v1dto.Item[T] `json:"left"`
	Right v2dto.Item[T] `json:"right"`
}

var value Page[time.Time] // want `imported field v1/dto\.Item\.At` `imported field v2/dto\.Item\.At`
var pointer Page[*time.Time]

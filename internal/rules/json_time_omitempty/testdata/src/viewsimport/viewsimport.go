package viewsimport

import (
	"time"

	"views"
)

var current, archived = views.Build(time.Time{}) // want `field Current\.At.*imported field views\.Current\.At` `field Archived\.At.*imported field views\.Archived\.At`
var pointerCurrent, pointerArchived = views.Build((*time.Time)(nil))

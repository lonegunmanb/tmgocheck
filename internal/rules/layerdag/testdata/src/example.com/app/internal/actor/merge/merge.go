package merge

import (
	"example.com/app/internal/actor/run" // want `layerdag: package "example.com/app/internal/actor/merge" \(layer 2\) must not import "example.com/app/internal/actor/run" \(layer 1\); use asynchronous Outbox/PubSub notifications for upward layer communication`
	"example.com/app/nib/actor/task"
)

func Merge() {
	run.Execute() // want `layerdag: package "example.com/app/internal/actor/merge" \(layer 2\) must not synchronously invoke Execute from "example.com/app/internal/actor/run" \(layer 1\); use asynchronous Outbox/PubSub notifications for upward layer communication`
	task.Handle()
}

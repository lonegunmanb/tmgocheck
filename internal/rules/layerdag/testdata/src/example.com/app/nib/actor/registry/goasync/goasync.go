package goasync

import "example.com/app/internal/actor/run" // want `layerdag: package "example.com/app/nib/actor/registry/goasync" \(layer 3\) must not import "example.com/app/internal/actor/run" \(layer 1\); use asynchronous Outbox/PubSub notifications for upward layer communication`

func Launch() {
	go run.SyncExecute()
}

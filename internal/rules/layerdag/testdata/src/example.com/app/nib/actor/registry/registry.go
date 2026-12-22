package registry

import (
	"example.com/app/internal/actor/operator" // want `layerdag: package "example.com/app/nib/actor/registry" \(layer 3\) must not import "example.com/app/internal/actor/operator" \(layer 0\); use asynchronous Outbox/PubSub notifications for upward layer communication`
	"example.com/app/internal/outbox"
)

func Lookup() {}

func Dispatch() {
	operator.Sync()                // want `layerdag: package "example.com/app/nib/actor/registry" \(layer 3\) must not synchronously invoke Sync from "example.com/app/internal/actor/operator" \(layer 0\); use asynchronous Outbox/PubSub notifications for upward layer communication`
	syncer := operator.NewSyncer() // want `layerdag: package "example.com/app/nib/actor/registry" \(layer 3\) must not synchronously invoke NewSyncer from "example.com/app/internal/actor/operator" \(layer 0\); use asynchronous Outbox/PubSub notifications for upward layer communication`
	syncer.Apply()                 // want `layerdag: package "example.com/app/nib/actor/registry" \(layer 3\) must not synchronously invoke Syncer.Apply from "example.com/app/internal/actor/operator" \(layer 0\); use asynchronous Outbox/PubSub notifications for upward layer communication`
	outbox.Publish("event")
}

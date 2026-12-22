package samemethod

import "example.com/app/internal/actor/run" // want `layerdag: package "example.com/app/nib/actor/registry/samemethod" \(layer 3\) must not import "example.com/app/internal/actor/run" \(layer 1\); use asynchronous Outbox/PubSub notifications for upward layer communication`

func Handle() {
	run.Publish()
	var client run.WebhookClient
	client.Publish() // want `layerdag: package "example.com/app/nib/actor/registry/samemethod" \(layer 3\) must not synchronously invoke WebhookClient.Publish from "example.com/app/internal/actor/run" \(layer 1\); use asynchronous Outbox/PubSub notifications for upward layer communication`
}

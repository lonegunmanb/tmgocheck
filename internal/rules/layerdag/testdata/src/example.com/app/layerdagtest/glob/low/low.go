package low

import "example.com/app/layerdagtest/glob/high" // want `layerdag: package "example.com/app/layerdagtest/glob/low" \(layer 1\) must not import "example.com/app/layerdagtest/glob/high" \(layer 0\); use asynchronous Outbox/PubSub notifications for upward layer communication`

func Run() {
	high.Sync() // want `layerdag: package "example.com/app/layerdagtest/glob/low" \(layer 1\) must not synchronously invoke Sync from "example.com/app/layerdagtest/glob/high" \(layer 0\); use asynchronous Outbox/PubSub notifications for upward layer communication`
}

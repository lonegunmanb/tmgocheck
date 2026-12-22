package asyncpkg

import "example.com/app/internal/outbox"

func Notify() {
	outbox.Publish("event")
}

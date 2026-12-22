package noop

import "example.com/app/internal/actor/operator"

func Notify() {
	operator.Sync()
}

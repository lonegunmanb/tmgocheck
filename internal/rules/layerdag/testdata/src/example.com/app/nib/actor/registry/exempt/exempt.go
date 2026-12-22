package exempt

import "example.com/app/internal/actor/run"

func Notify() {
	run.AsyncNotify()
}

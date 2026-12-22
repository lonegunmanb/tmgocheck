package operator

import "example.com/app/internal/actor/run"

type Syncer struct{}

func (Syncer) Apply() {}

func Sync() {}

func NewSyncer() Syncer {
	return Syncer{}
}

func Downward() {
	run.SyncExecute()
}

package methodexempt

import "example.com/app/internal/actor/run"

func Handle() {
	run.Publish()
	run.Webhook().Publish()
}

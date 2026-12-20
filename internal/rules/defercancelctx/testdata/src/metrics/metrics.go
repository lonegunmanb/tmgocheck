package metrics

import "context"

type Lease interface {
	Release(ctx context.Context)
}

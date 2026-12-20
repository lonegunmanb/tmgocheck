package trace

import "context"

type Provider interface {
	Shutdown(ctx context.Context)
}

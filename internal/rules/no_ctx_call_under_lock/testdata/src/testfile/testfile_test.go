package testfile

import (
	"context"
	"sync"
	"testing"
)

type Repository interface {
	Get(ctx context.Context) error
}

func TestCallsUnderLock(t *testing.T) {
	var mu sync.Mutex
	var repo Repository

	mu.Lock()
	defer mu.Unlock()
	_ = repo.Get(context.Background())
}

package external

import "context"

type Store interface {
	Get(ctx context.Context, key string) (string, error)
	NoContext(key string) (string, error)
	ContextSecond(key string, ctx context.Context) (string, error)
}

type Client struct{}

func (Client) Fetch(ctx context.Context, url string) error { return nil }

func (Client) FetchNoContext(url string) error { return nil }

func Query(ctx context.Context, query string) error { return nil }

func QueryNoContext(query string) error { return nil }

func QueryContextSecond(query string, ctx context.Context) error { return nil }

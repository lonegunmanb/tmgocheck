package trace

import "context"

type Span interface {
	End()
}

type Tracer interface {
	Start(ctx context.Context, name string) (Span, context.Context)
}

type noopSpan struct{}

func (noopSpan) End() {}

type noopTracer struct{}

func (noopTracer) Start(ctx context.Context, _ string) (Span, context.Context) {
	return noopSpan{}, ctx
}

func NewTracer() Tracer { return noopTracer{} }

func SpanFromContext(_ context.Context) Span { return noopSpan{} }

.PHONY: build fmt lint test verify

build:
	go build ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*' -not -path '*/testdata/*')

lint:
	golangci-lint run

test:
	go test -race ./...

verify:
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*' -not -path '*/testdata/*'))" || \
		(gofmt -l $$(find . -name '*.go' -not -path './vendor/*' -not -path '*/testdata/*'); exit 1)
	go mod tidy -diff
	go vet ./...
	go test -race ./...

.PHONY: build test run fmt
build:
	go build -o bin/quest ./cmd/quest
run:
	go run ./cmd/quest
test:
	go test ./...
fmt:
	gofmt -w ./cmd ./internal

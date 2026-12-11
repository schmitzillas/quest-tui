.PHONY: build windows test run fmt
build:
	go build -o bin/quest ./cmd/quest
windows:
	GOOS=windows GOARCH=amd64 go build -o bin/quest.exe ./cmd/quest
run:
	go run ./cmd/quest
test:
	go test ./...
fmt:
	gofmt -w ./cmd ./internal

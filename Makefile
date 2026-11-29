BIN := guaranalink

.PHONY: build test fmt clean

build:
	go build -trimpath -ldflags "-s -w" -o $(BIN) .

test:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test -race ./...

fmt:
	gofmt -w .

clean:
	rm -f $(BIN)

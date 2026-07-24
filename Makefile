.PHONY: build test web clean

web:
	npm ci
	npm run build

test:
	npm run test:web
	go test ./...

build: web
	go build -trimpath -ldflags "-s -w" -o bin/soso ./cmd/soso

clean:
	go clean

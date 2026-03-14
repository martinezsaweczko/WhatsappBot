.PHONY: build check clean

build:
	go build -o build/main cmd/main.go

check:
	go vet ./...
	go fmt ./...
	govulncheck ./...
	go mod tidy

clean:
	rm -rf build

run: build
	./build/main

vulncheck:
	govulncheck ./...

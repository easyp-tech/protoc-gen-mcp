.PHONY: generate lint test run-stdio run-http

generate:
	easyp mod download
	easyp generate

lint:
	easyp mod download
	easyp lint

test:
	go test -count=1 ./...

run-stdio:
	go run . -transport=stdio

run-http:
	go run . -transport=http -addr=127.0.0.1:8080 -demo-auth

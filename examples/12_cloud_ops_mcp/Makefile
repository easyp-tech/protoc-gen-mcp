.PHONY: generate lint test run-stdio run-http

generate:
	easyp --cfg easyp.yaml mod download
	easyp --cfg easyp.yaml generate -p . -r .

lint:
	easyp --cfg easyp.yaml mod download
	easyp --cfg easyp.yaml lint -p . -r proto

test:
	go test -count=1 ./...

run-stdio:
	go run . -transport=stdio

run-http:
	go run . -transport=http -addr=127.0.0.1:8080 -demo-auth

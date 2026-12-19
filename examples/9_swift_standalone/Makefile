.PHONY: generate lint build run clean

generate:
	easyp mod download
	easyp generate
	rm -rf google

lint:
	easyp mod download
	easyp lint

build:
	swift build

run: build
	swift run NotebookServer

clean:
	rm -rf .build google

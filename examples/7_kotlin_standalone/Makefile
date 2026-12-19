.PHONY: build clean generate lint run

generate:
	easyp mod download
	easyp generate
	rm -rf google src/generated/main/java/com/google

lint:
	easyp mod download
	easyp lint

build:
	gradle --no-daemon build

run:
	gradle --no-daemon run

clean:
	rm -rf .gradle build src/generated google

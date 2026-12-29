#!/bin/bash

set -eu

protos() {
	./setup/scripts/build-protos.sh
}

test() {
	go test ./...
}

cover() {
	dir="$$TMPDIR"
	go test -coverpkg=./... -coverprofile="$$dir"/coverage.out ./...
	go tool cover -html="$$dir"/coverage.out
}

generate() {
	go generate ./cmd/sass
	go generate ./...
}

dev() {
	go run ./cmd/dev "$@"
}

build() {
	./setup/scripts/build-editor.sh
	./setup/scripts/cross-build.sh
}

build-image() {
	./setup/scripts/build-image.sh
}

push-image() {
	docker push taocker/taoblog:amd64-latest
}

while [ "$#" -gt 0 ]; do
	case "$1" in
		dev)
			shift
			dev "$@"
			exit $?
			;;
		*)
			"$1"
			shift
			;;
	esac
done

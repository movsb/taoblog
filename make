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
	go generate ./...
}

dev() (
	./setup/scripts/build-editor.sh --watch --no-clear-screen <&0 &
	local editor_watch_pid=$!
	trap 'kill "$editor_watch_pid" 2>/dev/null || :; wait "$editor_watch_pid" 2>/dev/null || :' EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	bun ./setup/scripts/dev-server.mjs "$@"
)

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

tools() {
	go install \
		github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway \
		github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2 \
		google.golang.org/protobuf/cmd/protoc-gen-go \
		google.golang.org/grpc/cmd/protoc-gen-go-grpc \
		github.com/grpc-ecosystem/grpc-gateway/protoc-gen-swagger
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

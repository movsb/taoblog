#!/bin/bash

set -eu

protos() {
	./setup/scripts/build-protos.sh
}

test() {
	typecheck
	go test ./...
}

typecheck() {
	./setup/scripts/check-typescript.sh
}

cover() {
	dir="$$TMPDIR"
	go test -coverpkg=./... -coverprofile="$$dir"/coverage.out ./...
	go tool cover -html="$$dir"/coverage.out
}

generate() {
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

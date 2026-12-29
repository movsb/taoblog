#!/bin/bash

set -eu

cd "$(dirname "$0")/../.."

GOMODCACHE=$(go env GOMODCACHE)
# protoc 在调用插件前需要读取 grpc-gateway 提供的 .proto 文件。
go mod download github.com/grpc-ecosystem/grpc-gateway

cd protocols

go tool protoc \
	--go_prefix "go tool" \
	--go-grpc_prefix "go tool" \
	--grpc-gateway_prefix "go tool" \
	--swagger_prefix "go tool" \
	-I. \
	-I"$GOMODCACHE" \
	-I"$GOMODCACHE/github.com/grpc-ecosystem/grpc-gateway@v1.16.0/third_party/googleapis" \
	-I"$GOMODCACHE/github.com/grpc-ecosystem/grpc-gateway@v1.16.0" \
	--go_out=paths=source_relative:go/proto \
	--go-grpc_out=paths=source_relative:go/proto \
	--grpc-gateway_out=paths=source_relative:go/proto \
	--swagger_out=allow_merge=true,merge_file_name="docs/taoblog",logtostderr=true:. \
	utils.proto \
	notify.proto \
	auth.proto \
	backup.proto \
	service.proto \
	comment.proto \
	post.proto \
	tag.proto \
	search.proto \
	config.proto

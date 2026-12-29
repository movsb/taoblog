#!/bin/bash

set -eu

cd "$(dirname "$0")/../.."

# protoc 在调用插件前需要读取 grpc-gateway 提供的 .proto 文件。
go mod download github.com/grpc-ecosystem/grpc-gateway/v2
GRPC_GATEWAY_DIR=$(go list -m -f '{{.Dir}}' github.com/grpc-ecosystem/grpc-gateway/v2)

cd protocols

go tool protoc \
	--go_prefix "go tool" \
	--go-grpc_prefix "go tool" \
	--grpc-gateway_prefix "go tool" \
	--openapiv2_prefix "go tool" \
	-I. \
	-Ithird_party/googleapis \
	-I"$GRPC_GATEWAY_DIR" \
	--go_out=paths=source_relative:go/proto \
	--go-grpc_out=paths=source_relative:go/proto \
	--grpc-gateway_out=paths=source_relative:go/proto \
	--openapiv2_out=allow_merge=true,merge_file_name="docs/taoblog",json_names_for_fields=false:. \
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

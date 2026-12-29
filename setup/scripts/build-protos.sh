#!/bin/bash

set -eu

cd "$(dirname "$0")/../.."

GOMODCACHE=$(go env GOMODCACHE)
# protoc 在调用插件前需要读取 grpc-gateway 提供的 .proto 文件。
go mod download github.com/grpc-ecosystem/grpc-gateway

PLUGIN_DIR=$(mktemp -d)
trap 'rm -rf "$PLUGIN_DIR"' EXIT

# protoc 要求插件是可执行文件，通过临时包装脚本调用项目声明的 Go 工具。
for plugin in protoc-gen-go protoc-gen-go-grpc protoc-gen-grpc-gateway protoc-gen-swagger; do
	printf '#!/bin/sh\nexec go tool %s "$@"\n' "$plugin" > "$PLUGIN_DIR/$plugin"
	chmod +x "$PLUGIN_DIR/$plugin"
done

cd protocols

protoc \
	--plugin="protoc-gen-go=$PLUGIN_DIR/protoc-gen-go" \
	--plugin="protoc-gen-go-grpc=$PLUGIN_DIR/protoc-gen-go-grpc" \
	--plugin="protoc-gen-grpc-gateway=$PLUGIN_DIR/protoc-gen-grpc-gateway" \
	--plugin="protoc-gen-swagger=$PLUGIN_DIR/protoc-gen-swagger" \
	-I. \
	-I/usr/local/include \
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

#!/bin/bash

set -eu

if [ "$#" -eq 0 ]; then
	printf '用法：%s <源文件.ts> [...]\n' "$0" >&2
	exit 1
fi

build_script() {
	local source="$1"
	local output="${source%.ts}.js"
	local temporary
	temporary="$(mktemp -d)"
	trap 'rm -rf "$temporary"' EXIT
	# 只压缩空白；这些脚本通过全局函数、原型扩展和 HTML 事件互相调用。
	bun build "$source" --target=browser --no-bundle --minify-whitespace \
		--outfile="$temporary/body.js"
	printf '// Code generated from %s by build-typescript.sh. DO NOT EDIT.\n' "${source##*/}" > "$temporary/output.js"
	cat "$temporary/body.js" >> "$temporary/output.js"
	mv "$temporary/output.js" "$output"
	rm -rf "$temporary"
	trap - EXIT
}

for source in "$@"; do
	build_script "$source"
done

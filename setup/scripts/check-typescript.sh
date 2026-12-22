#!/bin/bash

set -eu

cd "$(dirname "$0")/../.."
for project in tsconfig.json admin/tldraw/tsconfig.json; do
	bunx --package typescript@5.9.3 tsc --project "$project"
done

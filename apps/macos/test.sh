#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
notebook_checks="$(mktemp -d "${TMPDIR:-/tmp}/taoblog-notebook-checks.XXXXXX")"
trap 'rm -rf "$notebook_checks"' EXIT
swiftc Sources/NotebookApp/SiteAddress.swift Sources/NotebookApp/NotebookFolder.swift Tests/SiteAddressChecks.swift -o "$notebook_checks/checks"
"$notebook_checks/checks"

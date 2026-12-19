#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

../../setup/scripts/build-editor.sh
mkdir -p .build
go build -trimpath -o .build/NotebookServer ./server
# 显式使用原生构建系统，支持只有 Command Line Tools 的机器。
swift build --build-system native --configuration release
notebook_bin="$(swift build --build-system native --configuration release --show-bin-path)"
notebook_app="${NOTEBOOK_APP_OUTPUT:-$PWD/dist/笔记本.app}"
mkdir -p "$notebook_app/Contents/MacOS" "$notebook_app/Contents/Resources"
cp "$notebook_bin/TaoBlogNotebook" "$notebook_app/Contents/MacOS/"
cp .build/NotebookServer "$notebook_app/Contents/MacOS/"
cp Info.plist "$notebook_app/Contents/"
# .app 使用标准资源目录，SwiftPM 资源仅供 swift run 开发使用。
rm -rf "$notebook_app/Contents/MacOS/TaoBlogNotebook_NotebookApp.bundle"
cp Sources/NotebookApp/Resources/Bridge.js "$notebook_app/Contents/Resources/"
cp Assets/AppIcon.icns "$notebook_app/Contents/Resources/"
codesign --force --sign - "$notebook_app/Contents/MacOS/NotebookServer"
xattr -cr "$notebook_app"
codesign --force --sign - "$notebook_app"
swift Assets/SetAppIcon.swift "$PWD/Assets/AppIcon.icns" "$notebook_app"
touch "$notebook_app"
printf '\n已构建：%s\n' "$notebook_app"

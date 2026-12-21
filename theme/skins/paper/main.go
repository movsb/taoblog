package paper

import (
	"embed"

	"github.com/movsb/taoblog/modules/utils/dir"
)

//go:embed statics templates/*
var Root embed.FS

var SourceRelativeDir = dir.SourceRelativeDir()

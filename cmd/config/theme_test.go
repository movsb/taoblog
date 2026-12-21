package config_test

import (
	"testing"

	"github.com/movsb/taoblog/cmd/config"
)

func TestThemeNameUpdate(t *testing.T) {
	c := config.DefaultConfig()
	if c.Theme.Name != "blog" {
		t.Fatal("默认主题应为 blog")
	}
	var savedPath, savedValue string
	config.NewUpdater(c).MustApply("theme.name", "paper", func(path, value string) {
		savedPath, savedValue = path, value
	})
	if c.Theme.Name != "paper" || savedPath != "theme.name" || savedValue != "paper" {
		t.Fatalf("主题配置未保存：%s %s", savedPath, savedValue)
	}
	defer func() {
		if recover() == nil {
			t.Error("未知主题应被拒绝")
		}
		if c.Theme.Name != "paper" {
			t.Error("拒绝后不应改变当前主题")
		}
	}()
	config.NewUpdater(c).MustApply("theme.name", "missing", nil)
}

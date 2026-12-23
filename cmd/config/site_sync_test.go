package config_test

import (
	"reflect"
	"testing"

	"github.com/movsb/taoblog/cmd/config"
)

func TestSiteSyncSaveAndReload(t *testing.T) {
	for _, provider := range []string{"r2", "cos", "aliyun"} {
		t.Run(provider, func(t *testing.T) {
			original, reloaded := config.DefaultConfig(), config.DefaultConfig()
			updater := config.NewUpdater(original)
			path := "site.sync." + provider
			for _, enabled := range []string{"true", "false"} {
				// 与前端一致的完整配置；持久化后重新加载时不能丢失凭据或开关。
				updater.MustApply(path, `{"Enabled":`+enabled+`,"Endpoint":"https://example.com","Region":"auto","AccessKeyID":"test-id","AccessKeySecret":" secret<&\" ","BucketName":"test-bucket"}`, func(savedPath, value string) {
					if savedPath != path {
						t.Fatalf("saved path = %s, want %s", savedPath, path)
					}
					config.NewUpdater(reloaded).MustApply(savedPath, value, func(string, string) {})
				})
				if !reflect.DeepEqual(original.Site.Sync, reloaded.Site.Sync) {
					t.Fatal("文件镜像配置保存后重新加载不一致")
				}
			}
		})
	}
}

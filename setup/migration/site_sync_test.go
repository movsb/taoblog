package migration

import (
	"testing"

	"github.com/movsb/taorm"
)

func TestRemoveObsoleteFileSync(t *testing.T) {
	posts, files, cache := InitPosts("", false), InitFiles(""), InitCache("")
	t.Cleanup(func() { posts.Close(); files.Close(); cache.Close() })
	db := taorm.NewDB(posts)
	removed := []string{"config:site.sync.minio", "config:site.sync.minio.enabled", "site.sync.minio:last"}
	preserved := []string{"config:site.sync.r2", "config:site.sync.cos", "config:site.sync.aliyun", "config:maintenance.backups.r2"}
	for _, names := range [][]string{removed, preserved} {
		for _, name := range names {
			db.MustExec(`INSERT INTO options(name,value) VALUES(?,?)`, name, "preserve-value")
		}
	}
	db.MustExec(`UPDATE options SET value='77' WHERE name='db_ver'`)
	Migrate(posts, files, cache)
	for _, name := range removed {
		var count int
		if err := db.Raw(`SELECT count(*) FROM options WHERE name=?`, name).Find(&count); err != nil || count != 0 {
			t.Fatalf("obsolete option %s: count=%d, error=%v", name, count, err)
		}
	}
	for _, name := range preserved {
		var value string
		if err := db.Raw(`SELECT value FROM options WHERE name=?`, name).Find(&value); err != nil || value != "preserve-value" {
			t.Fatalf("preserved option %s: value=%q, error=%v", name, value, err)
		}
	}
	Migrate(posts, files, cache)
}

package migration

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/movsb/taorm"
)

// 比较新建数据库与升级数据库的实际列、约束和索引。
func caldavSchema(t *testing.T, db *sql.DB) string {
	t.Helper()
	var out []string
	for _, table := range []string{"caldav_calendars", "caldav_objects", "caldav_changes"} {
		for _, query := range []string{
			`SELECT json_group_array(json_array(name,type,"notnull",dflt_value,pk)) FROM pragma_table_info(?)`,
			`SELECT json_group_array(json_array(name,"unique",origin,partial)) FROM (SELECT * FROM pragma_index_list(?) ORDER BY name)`,
			`SELECT json_group_array(json_array("table","from","to",on_update,on_delete)) FROM pragma_foreign_key_list(?)`,
		} {
			var value string
			if err := db.QueryRow(query, table).Scan(&value); err != nil {
				t.Fatal(err)
			}
			out = append(out, value)
		}
	}
	return strings.Join(out, "\n")
}

func TestCalDAVMigration(t *testing.T) {
	posts, files, cache := InitPosts("", false), InitFiles(""), InitCache("")
	t.Cleanup(func() { posts.Close(); files.Close(); cache.Close() })
	tdb := taorm.NewDB(posts)
	fresh := caldavSchema(t, posts)
	if MaxVersionNumber() != 78 {
		t.Fatalf("unexpected migration version: %d", MaxVersionNumber())
	}
	var version string
	if err := tdb.Raw(`SELECT value FROM options WHERE name='db_ver'`).Find(&version); err != nil || version != fmt.Sprint(MaxVersionNumber()) {
		t.Fatal(version, err)
	}
	Migrate(posts, files, cache) // 新建数据库已是最新版本，不应再次执行 CalDAV 建表。
	tdb.MustTxCall(func(tx *taorm.DB) {
		for _, table := range []string{`caldav_changes`, `caldav_objects`, `caldav_calendars`} {
			tx.MustExec(`DROP TABLE ` + table)
		}
		tx.MustExec(`UPDATE options SET value='76' WHERE name='db_ver'`)
		tx.MustExec(`INSERT INTO options(name,value) VALUES('caldav-test:preserve','existing data')`)
	})
	Migrate(posts, files, cache)
	if got := caldavSchema(t, posts); got != fresh {
		t.Fatalf("upgraded schema differs\n%s\n%s", got, fresh)
	}
	if err := tdb.Raw(`SELECT value FROM options WHERE name='db_ver'`).Find(&version); err != nil || version != fmt.Sprint(MaxVersionNumber()) {
		t.Fatal(version, err)
	}
	var preserved string
	if err := tdb.Raw(`SELECT value FROM options WHERE name='caldav-test:preserve'`).Find(&preserved); err != nil || preserved != "existing data" {
		t.Fatal(preserved, err)
	}
	Migrate(posts, files, cache) // 升级后再次启动也不能重复建表。
}

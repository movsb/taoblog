package caldav

import (
	"database/sql/driver"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/movsb/taorm"
)

type property struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	ValueXML  string `json:"value_xml"`
}

func (p property) key() xml.Name { return xml.Name{Space: p.Namespace, Local: p.Name} }

type propertyList []property

func (p propertyList) Value() (driver.Value, error) {
	data, err := json.Marshal(p)
	return string(data), err
}

func (p *propertyList) Scan(value any) error {
	var data []byte
	switch value := value.(type) {
	case string:
		data = []byte(value)
	case []byte:
		data = value
	default:
		return fmt.Errorf("不支持的 CalDAV 属性类型：%T", value)
	}
	// taorm 扫描结构体切片时复用接收值；每行分配独立属性，避免共用底层数组。
	var next propertyList
	if err := json.Unmarshal(data, &next); err != nil {
		return err
	}
	*p = next
	return nil
}

type calendar struct {
	ID          int64
	UserID      int64
	Path        string
	DisplayName string
	Revision    int64
	SyncID      string
	Properties  propertyList
	CreatedAt   int64
	UpdatedAt   int64
}

func (calendar) TableName() string { return "caldav_calendars" }

type object struct {
	ID         int64
	CalendarID int64
	Filename   string
	UID        string
	ICal       string `taorm:"name:ical"`
	ETag       string `taorm:"name:etag"`
	Revision   int64
	CreatedAt  int64
	UpdatedAt  int64
}

func (object) TableName() string { return "caldav_objects" }

type store struct {
	tx *taorm.DB
}

func (s store) calendars(userID int64) ([]calendar, error) {
	var all []calendar
	err := s.tx.Where(`user_id=?`, userID).OrderBy(`id`).Find(&all)
	return all, err
}

func (s store) getCalendar(userID int64, name string) (*calendar, error) {
	var c calendar
	if err := s.tx.Where(`user_id=? AND path=?`, userID, name).Find(&c); err != nil {
		if taorm.IsNotFoundError(err) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (s store) saveCalendar(c *calendar) error {
	c.UpdatedAt = time.Now().Unix()
	if c.ID == 0 {
		c.Revision = 1
		c.SyncID = uuid.NewString()
		c.CreatedAt = c.UpdatedAt
		return s.tx.Model(c).Create()
	}
	_, err := s.tx.Model(c).Where(`user_id=?`, c.UserID).UpdateMap(taorm.M{
		`display_name`: c.DisplayName,
		`properties`:   c.Properties,
		`revision`:     taorm.Expr(`revision+1`),
		`updated_at`:   c.UpdatedAt,
	})
	if err == nil {
		c.Revision++
	}
	return err
}

func (s store) objects(c *calendar) ([]object, error) {
	var all []object
	err := s.tx.Where(`calendar_id=?`, c.ID).OrderBy(`filename`).Find(&all)
	return all, err
}

func (s store) getObject(c *calendar, name string) (*object, error) {
	var o object
	if err := s.tx.Where(`calendar_id=? AND filename=?`, c.ID, name).Find(&o); err != nil {
		if taorm.IsNotFoundError(err) {
			return nil, nil
		}
		return nil, err
	}
	return &o, nil
}

func (s store) put(c *calendar, o *object) error {
	if err := s.saveCalendar(c); err != nil {
		return err
	}
	o.CalendarID = c.ID
	o.Revision = c.Revision
	o.UpdatedAt = time.Now().Unix()
	if o.ID == 0 {
		o.CreatedAt = o.UpdatedAt
		if err := s.tx.Model(o).Create(); err != nil {
			return err
		}
	} else {
		_, err := s.tx.Model(o).Where(`calendar_id=?`, c.ID).UpdateMap(taorm.M{
			`ical`:       o.ICal,
			`etag`:       o.ETag,
			`revision`:   o.Revision,
			`updated_at`: o.UpdatedAt,
		})
		if err != nil {
			return err
		}
	}
	return s.recordChange(c, o.Filename, false)
}

func (s store) delete(c *calendar, o *object) error {
	if o != nil {
		if err := s.tx.Model(o).Where(`calendar_id=?`, c.ID).Delete(); err != nil {
			return err
		}
		if err := s.saveCalendar(c); err != nil {
			return err
		}
		return s.recordChange(c, o.Filename, true)
	}
	// 不依赖连接的 foreign_keys 设置，事务内明确清理子资源。
	if err := s.tx.From(object{}).Where(`calendar_id=?`, c.ID).Delete(); err != nil {
		return err
	}
	if err := s.tx.From(change{}).Where(`calendar_id=?`, c.ID).Delete(); err != nil {
		return err
	}
	return s.tx.Model(c).Where(`user_id=?`, c.UserID).Delete()
}

func (s store) recordChange(c *calendar, filename string, deleted bool) error {
	// changes 使用复合主键，taorm 的 Model.Create 要求单列 id。
	_, err := s.tx.Exec(`INSERT INTO caldav_changes(calendar_id,revision,filename,deleted) VALUES(?,?,?,?)`, c.ID, c.Revision, filename, deleted)
	return err
}

type change struct {
	Filename string
	Deleted  bool
}

func (change) TableName() string { return "caldav_changes" }

// 同一个 URI 只返回区间内最后一次变更，删除后重建应报告现存资源。
func (s store) changes(c *calendar, after int64) ([]change, error) {
	var all []change
	err := s.tx.Raw(`SELECT ch.filename,ch.deleted FROM caldav_changes ch
	JOIN (SELECT filename,MAX(revision) AS revision FROM caldav_changes
		WHERE calendar_id=? AND revision>? AND revision<=? GROUP BY filename) latest
	ON ch.calendar_id=? AND ch.filename=latest.filename AND ch.revision=latest.revision
	ORDER BY ch.filename`, c.ID, after, c.Revision, c.ID).Find(&all)
	return all, err
}

CREATE TABLE caldav_calendars (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL,
	path TEXT NOT NULL,
	display_name TEXT NOT NULL,
	properties TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(properties)),
	revision INTEGER NOT NULL DEFAULT 1,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	sync_id TEXT NOT NULL DEFAULT '',
	UNIQUE(user_id, path)
);

CREATE UNIQUE INDEX caldav_calendars_sync_id ON caldav_calendars(sync_id);

CREATE TABLE caldav_objects (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	calendar_id INTEGER NOT NULL REFERENCES caldav_calendars(id) ON DELETE CASCADE,
	filename TEXT NOT NULL,
	uid TEXT NOT NULL,
	ical TEXT NOT NULL,
	etag TEXT NOT NULL,
	revision INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	UNIQUE(calendar_id, filename),
	UNIQUE(calendar_id, uid)
);

CREATE TABLE caldav_changes (
	calendar_id INTEGER NOT NULL REFERENCES caldav_calendars(id) ON DELETE CASCADE,
	revision INTEGER NOT NULL,
	filename TEXT NOT NULL,
	deleted INTEGER NOT NULL CHECK(deleted IN (0, 1)),
	PRIMARY KEY(calendar_id, revision, filename)
);

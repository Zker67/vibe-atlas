// Package store keeps the projects, modules and items of Vibe Atlas in a
// SQLite database on the user's machine.
//
// Every change is written in a transaction before the call returns, so an
// app that is killed keeps everything it reported as saved.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite" // the database/sql driver, in pure Go
)

// Store is the database of one user.
type Store struct {
	// db is the pool, nil in the Store an Atomic call hands its function:
	// that one runs every query on tx, and one that reached for the pool
	// would wait for the connection tx holds.
	db  *sql.DB
	tx  *sql.Tx
	now func() time.Time
}

// handle is what queries run on: the pool, or the transaction of Atomic.
type handle interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// conn is what the queries of s run on: the transaction of the Atomic call
// that made s, else the pool. Methods query through it, never s.db.
func (s *Store) conn() handle {
	if s.tx != nil {
		return s.tx
	}
	return s.db
}

// Error is a problem the user can fix. Its message is written for the user
// and the pages show it as it is.
type Error struct{ msg string }

func (e *Error) Error() string { return e.msg }

func userErr(format string, args ...any) error {
	return &Error{msg: fmt.Sprintf(format, args...)}
}

// ErrNotFound is returned for a project, module or item that does not exist,
// for example one deleted in another window.
var ErrNotFound = &Error{msg: "找不到这条记录，它可能已经被删除"}

// Open opens the database at path, creating it when missing, and brings
// its structure up to date.
func Open(path string) (*Store, error) {
	dsn := path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// One connection serializes the writes of concurrent calls; SQLite
	// allows one writer anyway, and the data of one user is small.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("打开数据文件失败：%w", err)
	}
	s := &Store{db: db, now: time.Now}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.once(keyDoingByStart, s.OrderDoingByStart); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.once(keyNoMovingBackground, s.dropMovingBackground); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.once(keyRepeatRules, s.rewriteRepeats); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// keyRepeatRules marks a database whose repeats of 0.14.0 were rewritten
// as RRULE, once.
const keyRepeatRules = "repeatRulesRewritten"

// rewriteRepeats rewrites the repeats kept in another form than RRULE, of
// items and of the trash, starting when they are due (or now).
func (s *Store) rewriteRepeats() error {
	return s.inTx(func(tx *sql.Tx) error {
		for _, table := range []string{"items", "trash"} {
			rows, err := tx.Query(`SELECT id, repeat_rule, COALESCE(scheduled_at, 0) FROM ` + table + `
				WHERE repeat_rule IS NOT NULL AND repeat_rule NOT LIKE 'FREQ=%'`)
			if err != nil {
				return err
			}
			type old struct {
				id   int64
				rule string
				at   int64
			}
			var olds []old
			for rows.Next() {
				var o old
				if err := rows.Scan(&o.id, &o.rule, &o.at); err != nil {
					rows.Close()
					return err
				}
				olds = append(olds, o)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			for _, o := range olds {
				at := time.UnixMilli(o.at)
				if o.at == 0 {
					at = s.now()
				}
				var rule any // one it cannot read goes: the item is due once
				if r, err := ParseRepeat(o.rule, at); err == nil {
					rule = r.String()
				}
				if _, err := tx.Exec(`UPDATE `+table+` SET repeat_rule = ? WHERE id = ?`, rule, o.id); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// keyDoingByStart marks a database whose trees doing were put in the order
// they started, once, when 进行中 became an order the user drags.
const keyDoingByStart = "doingOrderedByStart"

// keyNoMovingBackground marks a database whose settings of the moving
// background, which the app no longer has, were deleted, once.
const keyNoMovingBackground = "movingBackgroundDropped"

// dropMovingBackground deletes the settings of the moving background:
// whether it was on ("effects") and which one ("background").
func (s *Store) dropMovingBackground() error {
	_, err := s.conn().Exec(`DELETE FROM settings WHERE key IN ('effects', 'background')`)
	return err
}

// once runs fn unless the setting key says it ran already, and records
// that it did. Unlike a migration, it leaves the structure version alone,
// so older versions of the app still open the database.
func (s *Store) once(key string, fn func() error) error {
	if _, done, err := s.Setting(key); err != nil || done {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	return s.SetSetting(key, "1")
}

// OrderDoingByStart puts the top-level items whose tree has an item doing
// in the order their earliest such item started, in the places they take
// among the top-level items of their project; the others keep theirs.
func (s *Store) OrderDoingByStart() error {
	return s.inTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`
WITH RECURSIVE tree(root, id) AS (
	SELECT id, id FROM items WHERE parent_id IS NULL
	UNION ALL
	SELECT tree.root, i.id FROM items i JOIN tree ON i.parent_id = tree.id
),
doing(root, started) AS (
	SELECT tree.root, MIN(COALESCE(i.started_at, 0)) FROM tree JOIN items i ON i.id = tree.id
	WHERE i.status = 'doing' GROUP BY tree.root
),
slots(project_id, n, sort_order) AS (
	SELECT r.project_id, ROW_NUMBER() OVER (PARTITION BY r.project_id ORDER BY r.sort_order, r.id), r.sort_order
	FROM items r JOIN doing d ON d.root = r.id
),
wanted(id, project_id, n) AS (
	SELECT r.id, r.project_id, ROW_NUMBER() OVER (PARTITION BY r.project_id ORDER BY d.started, r.id)
	FROM items r JOIN doing d ON d.root = r.id
)
UPDATE items SET sort_order = (
	SELECT slots.sort_order FROM wanted JOIN slots ON slots.project_id = wanted.project_id AND slots.n = wanted.n
	WHERE wanted.id = items.id
)
WHERE id IN (SELECT root FROM doing)`)
		return err
	})
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// SetClock replaces the clock that stamps changes, for tests.
func (s *Store) SetClock(now func() time.Time) { s.now = now }

func (s *Store) millis() int64 { return s.now().UnixMilli() }

// schemaVersion is the structure this code reads and writes, kept in the
// database's user_version.
const schemaVersion = 16

// migrations[v] brings a database from version v to v+1.
var migrations = []string{
	0: `
CREATE TABLE projects (
	id          INTEGER PRIMARY KEY,
	name        TEXT    NOT NULL COLLATE NOCASE UNIQUE,
	description TEXT    NOT NULL DEFAULT '',
	folder_path TEXT    NOT NULL DEFAULT '',
	sort_order  INTEGER NOT NULL,
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);
CREATE TABLE modules (
	id         INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
	name       TEXT    NOT NULL COLLATE NOCASE,
	sort_order INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	UNIQUE (project_id, name)
);
CREATE TABLE items (
	id         INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
	module_id  INTEGER REFERENCES modules (id) ON DELETE SET NULL,
	type       TEXT    NOT NULL CHECK (type IN ('improve', 'bug', 'feature')),
	status     TEXT    NOT NULL CHECK (status IN ('todo', 'doing', 'done')),
	title      TEXT    NOT NULL,
	note       TEXT    NOT NULL DEFAULT '',
	deeplink   TEXT    NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	started_at INTEGER,
	done_at    INTEGER,
	updated_at INTEGER NOT NULL
);
CREATE INDEX items_by_project ON items (project_id, status);
CREATE INDEX items_by_module ON items (module_id);
CREATE TABLE settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);`,
	// Sub-items: an item may sit under another of its project, to any
	// depth. auto_title marks a parent whose title the app made from its
	// children, kept up to date until the user renames it.
	1: `
ALTER TABLE items ADD COLUMN parent_id INTEGER REFERENCES items (id) ON DELETE SET NULL;
ALTER TABLE items ADD COLUMN auto_title INTEGER NOT NULL DEFAULT 0;
CREATE INDEX items_by_parent ON items (parent_id);`,
	// done_with marks an item done because an item above it was: it goes
	// back when that one is reopened.
	2: `
ALTER TABLE items ADD COLUMN done_with INTEGER REFERENCES items (id) ON DELETE SET NULL;
CREATE INDEX items_by_done_with ON items (done_with);`,
	// The trash: items deleted the soft way, as they were, with where they
	// sat (parent_id, its created_at to tell it from a later item of the
	// same id, and place among its siblings), the children that moved up
	// (lifted) and the items it had carried to done (carried), both JSON
	// lists of {"id", "created"}. Entries deleted together share a batch.
	3: `
CREATE TABLE trash (
	id             INTEGER PRIMARY KEY,
	batch          INTEGER NOT NULL,
	deleted_at     INTEGER NOT NULL,
	item_id        INTEGER NOT NULL,
	project_id     INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
	parent_id      INTEGER,
	parent_created INTEGER,
	place          INTEGER NOT NULL,
	module_id      INTEGER,
	type           TEXT    NOT NULL,
	status         TEXT    NOT NULL,
	title          TEXT    NOT NULL,
	note           TEXT    NOT NULL,
	deeplink       TEXT    NOT NULL,
	auto_title     INTEGER NOT NULL,
	created_at     INTEGER NOT NULL,
	started_at     INTEGER,
	done_at        INTEGER,
	done_with      INTEGER,
	updated_at     INTEGER NOT NULL,
	lifted         TEXT    NOT NULL DEFAULT '[]',
	carried        TEXT    NOT NULL DEFAULT '[]'
);
CREATE INDEX trash_by_batch ON trash (batch);
CREATE INDEX trash_by_project ON trash (project_id);`,
	// Icons: the one the user chose for a project or module (see checkIcon),
	// "" for the default, and the one found in a project's folder.
	4: `
ALTER TABLE projects ADD COLUMN icon TEXT NOT NULL DEFAULT '';
ALTER TABLE projects ADD COLUMN detected_icon TEXT NOT NULL DEFAULT '';
ALTER TABLE modules ADD COLUMN icon TEXT NOT NULL DEFAULT '';`,
	// Prerequisites: to_id waits for from_id, both of one project. Where
	// each item sits on the flow chart. The trash keeps both of an item:
	// deps, a JSON list of {"id", "created", "next"} (next: the other one
	// waits for it), and its place on the chart.
	5: `
CREATE TABLE item_deps (
	from_id    INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
	to_id      INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (from_id, to_id),
	CHECK (from_id <> to_id)
) WITHOUT ROWID;
CREATE INDEX item_deps_by_to ON item_deps (to_id);
CREATE TABLE item_canvas (
	item_id INTEGER PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
	x       REAL NOT NULL,
	y       REAL NOT NULL
);
ALTER TABLE trash ADD COLUMN deps TEXT NOT NULL DEFAULT '[]';
ALTER TABLE trash ADD COLUMN canvas_x REAL;
ALTER TABLE trash ADD COLUMN canvas_y REAL;`,
	// Organizations: the projects of one source each, such as the user's
	// own or a company's. 个人 (PersonalOrg) is always there, and the
	// projects so far go to it. org_id has no REFERENCES: with foreign keys
	// on, SQLite adds such a column only with a NULL default; orgs.go keeps
	// it pointing at an organization.
	6: `
CREATE TABLE orgs (
	id         INTEGER PRIMARY KEY,
	name       TEXT    NOT NULL COLLATE NOCASE UNIQUE,
	icon       TEXT    NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
INSERT INTO orgs (id, name, created_at) VALUES (1, '个人', CAST(strftime('%s', 'now') AS INTEGER) * 1000);
ALTER TABLE projects ADD COLUMN org_id INTEGER NOT NULL DEFAULT 1;
CREATE INDEX projects_by_org ON projects (org_id);`,
	// Project stages, which the user moves a project through by hand: the
	// projects so far are under way, since they hold items. stage_at is
	// when the project came to its stage, their creation for those.
	7: `
ALTER TABLE projects ADD COLUMN stage TEXT NOT NULL DEFAULT 'developing'
	CHECK (stage IN ('planning', 'developing', 'testing', 'live', 'finished'));
ALTER TABLE projects ADD COLUMN stage_at INTEGER NOT NULL DEFAULT 0;
UPDATE projects SET stage_at = created_at;`,
	// The stages each project went through, one row each time it came to
	// one; the projects so far start from where they are.
	8: `
CREATE TABLE project_stages (
	id         INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
	stage      TEXT    NOT NULL CHECK (stage IN ('planning', 'developing', 'testing', 'live', 'finished')),
	at         INTEGER NOT NULL
);
CREATE INDEX project_stages_by_project ON project_stages (project_id, at);
INSERT INTO project_stages (project_id, stage, at) SELECT id, stage, stage_at FROM projects;`,
	// The stage 搁置中 (paused). SQLite cannot change a CHECK, so both
	// tables are built anew, as its documentation lays out: with foreign
	// keys off (see rebuilds), the old table goes without taking the rows
	// that refer to it along, and the new one, renamed, takes its place.
	9: `
CREATE TABLE projects_new (
	id            INTEGER PRIMARY KEY,
	name          TEXT    NOT NULL COLLATE NOCASE UNIQUE,
	description   TEXT    NOT NULL DEFAULT '',
	folder_path   TEXT    NOT NULL DEFAULT '',
	sort_order    INTEGER NOT NULL,
	created_at    INTEGER NOT NULL,
	updated_at    INTEGER NOT NULL,
	icon          TEXT    NOT NULL DEFAULT '',
	detected_icon TEXT    NOT NULL DEFAULT '',
	org_id        INTEGER NOT NULL DEFAULT 1,
	stage         TEXT    NOT NULL DEFAULT 'developing'
		CHECK (stage IN ('planning', 'developing', 'testing', 'live', 'paused', 'finished')),
	stage_at      INTEGER NOT NULL DEFAULT 0
);
INSERT INTO projects_new (id, name, description, folder_path, sort_order, created_at, updated_at, icon, detected_icon, org_id, stage, stage_at)
	SELECT id, name, description, folder_path, sort_order, created_at, updated_at, icon, detected_icon, org_id, stage, stage_at FROM projects;
DROP TABLE projects;
ALTER TABLE projects_new RENAME TO projects;
CREATE INDEX projects_by_org ON projects (org_id);
CREATE TABLE project_stages_new (
	id         INTEGER PRIMARY KEY,
	project_id INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
	stage      TEXT    NOT NULL CHECK (stage IN ('planning', 'developing', 'testing', 'live', 'paused', 'finished')),
	at         INTEGER NOT NULL
);
INSERT INTO project_stages_new (id, project_id, stage, at) SELECT id, project_id, stage, at FROM project_stages;
DROP TABLE project_stages;
ALTER TABLE project_stages_new RENAME TO project_stages;
CREATE INDEX project_stages_by_project ON project_stages (project_id, at);`,
	// 杂务 (chores): one project of kind chores in every organization, for
	// what belongs to no project. Each organization's is named 杂务, so the
	// names are no longer unique in the table: those of the projects the
	// user adds stay unique among them, by a partial index, and one chores
	// per organization by another. projects is built anew as in 9, without
	// the UNIQUE. A chores takes 杂务 2 where the organization has a project
	// named 杂务 already. Its stage only fills the column; no history.
	10: `
CREATE TABLE projects_new (
	id            INTEGER PRIMARY KEY,
	name          TEXT    NOT NULL COLLATE NOCASE,
	description   TEXT    NOT NULL DEFAULT '',
	folder_path   TEXT    NOT NULL DEFAULT '',
	sort_order    INTEGER NOT NULL,
	created_at    INTEGER NOT NULL,
	updated_at    INTEGER NOT NULL,
	icon          TEXT    NOT NULL DEFAULT '',
	detected_icon TEXT    NOT NULL DEFAULT '',
	org_id        INTEGER NOT NULL DEFAULT 1,
	stage         TEXT    NOT NULL DEFAULT 'developing'
		CHECK (stage IN ('planning', 'developing', 'testing', 'live', 'paused', 'finished')),
	stage_at      INTEGER NOT NULL DEFAULT 0,
	kind          TEXT    NOT NULL DEFAULT 'project' CHECK (kind IN ('project', 'chores'))
);
INSERT INTO projects_new (id, name, description, folder_path, sort_order, created_at, updated_at, icon, detected_icon, org_id, stage, stage_at)
	SELECT id, name, description, folder_path, sort_order, created_at, updated_at, icon, detected_icon, org_id, stage, stage_at FROM projects;
DROP TABLE projects;
ALTER TABLE projects_new RENAME TO projects;
CREATE INDEX projects_by_org ON projects (org_id);
CREATE UNIQUE INDEX projects_by_name ON projects (name) WHERE kind = 'project';
CREATE UNIQUE INDEX projects_chores ON projects (org_id) WHERE kind = 'chores';
INSERT INTO projects (name, sort_order, created_at, updated_at, org_id, stage, stage_at, kind)
	SELECT CASE WHEN EXISTS (SELECT 1 FROM projects p WHERE p.org_id = o.id AND p.name = '杂务') THEN '杂务 2' ELSE '杂务' END,
		0, n.at, n.at, o.id, 'developing', n.at, 'chores'
	FROM orgs o, (SELECT CAST(strftime('%s', 'now') AS INTEGER) * 1000 AS at) n ORDER BY o.id;`,
	// Scheduled items: status 'scheduled' with scheduled_at and reminded_at
	// timestamps. SQLite cannot change a CHECK constraint in place, so items
	// is rebuilt with foreign keys off (see rebuilds).
	11: `
CREATE TABLE items_new (
	id           INTEGER PRIMARY KEY,
	project_id   INTEGER NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
	module_id    INTEGER REFERENCES modules (id) ON DELETE SET NULL,
	type         TEXT    NOT NULL CHECK (type IN ('improve', 'bug', 'feature')),
	status       TEXT    NOT NULL CHECK (status IN ('todo', 'doing', 'scheduled', 'done')),
	title        TEXT    NOT NULL,
	note         TEXT    NOT NULL DEFAULT '',
	deeplink     TEXT    NOT NULL DEFAULT '',
	sort_order   INTEGER NOT NULL,
	created_at   INTEGER NOT NULL,
	started_at   INTEGER,
	done_at      INTEGER,
	updated_at   INTEGER NOT NULL,
	parent_id    INTEGER REFERENCES items (id) ON DELETE SET NULL,
	auto_title   INTEGER NOT NULL DEFAULT 0,
	done_with    INTEGER REFERENCES items (id) ON DELETE SET NULL,
	scheduled_at INTEGER,
	reminded_at  INTEGER
);
INSERT INTO items_new (id, project_id, module_id, type, status, title, note, deeplink, sort_order, created_at, started_at, done_at, updated_at, parent_id, auto_title, done_with)
	SELECT id, project_id, module_id, type, status, title, note, deeplink, sort_order, created_at, started_at, done_at, updated_at, parent_id, auto_title, done_with FROM items;
DROP TABLE items;
ALTER TABLE items_new RENAME TO items;
CREATE INDEX items_by_project ON items (project_id, status);
CREATE INDEX items_by_module ON items (module_id);
CREATE INDEX items_by_parent ON items (parent_id);
CREATE INDEX items_by_done_with ON items (done_with);
CREATE INDEX items_by_scheduled ON items (scheduled_at) WHERE status = 'scheduled';
ALTER TABLE trash ADD COLUMN scheduled_at INTEGER;
ALTER TABLE trash ADD COLUMN reminded_at INTEGER;`,

	// 12: what AI apps changed through MCP (ai_changes.go). No foreign
	// keys: a change outlives what it changed.
	`CREATE TABLE ai_changes (
	id         INTEGER PRIMARY KEY,
	at         INTEGER NOT NULL,
	source     TEXT    NOT NULL CHECK (source IN ('mcp')),
	client     TEXT    NOT NULL DEFAULT '',
	action     TEXT    NOT NULL,
	target     TEXT    NOT NULL CHECK (target IN ('item', 'project', 'module', 'dep')),
	target_id  INTEGER NOT NULL,
	project_id INTEGER NOT NULL,
	before     TEXT    NOT NULL DEFAULT '',
	after      TEXT    NOT NULL DEFAULT '',
	session    TEXT    NOT NULL DEFAULT '',
	prev_at    INTEGER NOT NULL DEFAULT 0,
	undone_at  INTEGER
);
CREATE INDEX ai_changes_by_target ON ai_changes (target, target_id, at);
CREATE INDEX ai_changes_by_at ON ai_changes (at);
CREATE INDEX ai_changes_by_session ON ai_changes (session, id);`,

	// 13: the AI app's own conversation a change was made in, as a link of
	// internal/sessions, "" when the app did not tell it: it outlives the
	// bridge process session stands for, as a conversation goes on.
	`ALTER TABLE ai_changes ADD COLUMN agent_session TEXT NOT NULL DEFAULT '';
CREATE INDEX ai_changes_by_agent_session ON ai_changes (agent_session, id) WHERE agent_session <> '';`,

	// 14: recurring items. repeat_rule is the rule of a recurring item (see
	// Repeat), NULL for none; item_rounds are the rounds of one done, each
	// with when it was due and, if it was, started. The trash keeps both:
	// rounds, a JSON list of {"due", "started", "done"}.
	`ALTER TABLE items ADD COLUMN repeat_rule TEXT;
CREATE TABLE item_rounds (
	id         INTEGER PRIMARY KEY,
	item_id    INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
	due_at     INTEGER NOT NULL DEFAULT 0,
	started_at INTEGER NOT NULL DEFAULT 0,
	done_at    INTEGER NOT NULL
);
CREATE INDEX item_rounds_by_item ON item_rounds (item_id, done_at);
ALTER TABLE trash ADD COLUMN repeat_rule TEXT;
ALTER TABLE trash ADD COLUMN rounds TEXT NOT NULL DEFAULT '[]';`,

	// 15: repeats become every N hours, days, weeks or months, kept as
	// RRULE (see Repeat); the rules of version 15 are rewritten once the
	// migrations ran (see rewriteRepeats). The version tells the apps that
	// cannot read them not to open the file.
	`CREATE INDEX items_recurring ON items (id) WHERE repeat_rule IS NOT NULL;`,
}

// rebuilds are the migrations that build anew a table others refer to.
// They run with foreign keys off, as SQLite asks: on, dropping the old
// projects would delete their modules and items. Before they commit, the
// references are checked.
var rebuilds = map[int]bool{9: true, 10: true, 11: true}

// migrate applies the migrations the database lacks, each in a transaction
// with its version, so a failure leaves the database as it was.
func (s *Store) migrate() error {
	ctx := context.Background()
	// One connection throughout: PRAGMA foreign_keys holds for the
	// connection it is set on.
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var version int
	if err := conn.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("读取数据文件版本失败：%w", err)
	}
	if version > schemaVersion {
		return userErr("数据文件来自更新版本的 Vibe Atlas（结构版本 %d），请升级应用后再打开", version)
	}
	for version < schemaVersion {
		if err := migrateOnce(ctx, conn, version); err != nil {
			return err
		}
		version++
	}
	return nil
}

// migrateOnce brings the database from version to version+1 in a
// transaction; a rebuild runs with foreign keys off, then on again.
func migrateOnce(ctx context.Context, conn *sql.Conn, version int) error {
	rebuild := rebuilds[version]
	if rebuild {
		// It cannot change inside a transaction.
		if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
			return err
		}
		defer conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(migrations[version]); err != nil {
		return fmt.Errorf("升级数据文件到版本 %d 失败：%w", version+1, err)
	}
	if rebuild {
		if err := checkReferences(tx); err != nil {
			return fmt.Errorf("升级数据文件到版本 %d 失败：%w", version+1, err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, version+1)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("升级数据文件到版本 %d 失败：%w", version+1, err)
	}
	return nil
}

// checkReferences fails when a row refers to one that is not there, as
// PRAGMA foreign_key_check reports them.
func checkReferences(tx *sql.Tx) error {
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var table string
		var row sql.NullInt64
		var parent string
		var fk int
		if err := rows.Scan(&table, &row, &parent, &fk); err != nil {
			return err
		}
		return fmt.Errorf("表 %s 的第 %d 行引用了 %s 里不存在的记录", table, row.Int64, parent)
	}
	return rows.Err()
}

// Version returns the structure version of the open database.
func (s *Store) Version() (int, error) {
	var v int
	err := s.conn().QueryRow(`PRAGMA user_version`).Scan(&v)
	return v, err
}

// FreeBytes is about how much smaller Compact would make the database: its
// free pages, which deleted data leaves behind.
func (s *Store) FreeBytes() (int64, error) {
	var pages, size int64
	if err := s.conn().QueryRow(`PRAGMA freelist_count`).Scan(&pages); err != nil {
		return 0, err
	}
	if err := s.conn().QueryRow(`PRAGMA page_size`).Scan(&size); err != nil {
		return 0, err
	}
	return pages * size, nil
}

// Compact rebuilds the database without its free pages and empties the
// write-ahead log into it, so that its files shrink.
func (s *Store) Compact() error {
	if _, err := s.conn().Exec(`VACUUM`); err != nil {
		return fmt.Errorf("压缩数据库失败：%w", err)
	}
	if _, err := s.conn().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("压缩数据库失败：%w", err)
	}
	return nil
}

// inTx runs fn in a transaction, committed when fn returns nil and rolled
// back when it fails or panics. In the Store of an Atomic call it runs fn
// in that transaction, within a savepoint: when fn fails, what it did is
// undone, and the rest of the transaction goes on.
func (s *Store) inTx(fn func(tx *sql.Tx) error) (err error) {
	if s.tx != nil {
		return s.savepoint(fn)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// savepoint runs fn in the transaction of s within a savepoint.
func (s *Store) savepoint(fn func(tx *sql.Tx) error) error {
	if _, err := s.tx.Exec(`SAVEPOINT store_call`); err != nil {
		return err
	}
	if err := fn(s.tx); err != nil {
		if _, rerr := s.tx.Exec(`ROLLBACK TO store_call`); rerr != nil {
			return errors.Join(err, rerr)
		}
		_, _ = s.tx.Exec(`RELEASE store_call`)
		return err
	}
	_, err := s.tx.Exec(`RELEASE store_call`)
	return err
}

// errNestedAtomic is returned by Atomic called on the Store of another.
var errNestedAtomic = errors.New("store: Atomic cannot run inside Atomic")

// Atomic runs fn in one transaction, with a Store whose every call runs in
// it: all that fn changes is kept when it returns nil, none of it when it
// fails or panics. The Store fn gets is for fn alone: it holds the only
// connection, so other calls wait until fn returns. Keep fn short, and do
// no work in it besides the database's.
func (s *Store) Atomic(fn func(tx *Store) error) error {
	if s.tx != nil {
		return errNestedAtomic
	}
	return s.inTx(func(tx *sql.Tx) error {
		return fn(&Store{tx: tx, now: s.now})
	})
}

// Setting returns the value saved under key, and whether there is one.
func (s *Store) Setting(key string) (string, bool, error) {
	var v string
	err := s.conn().QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// SetSetting saves value under key.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.conn().Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// cleanLine trims a one-line text, folds its runs of white space, line
// breaks included, into single spaces, and checks its length.
func cleanLine(s, what string, max int) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", userErr("%s不能为空", what)
	}
	if utf8.RuneCountInString(s) > max {
		return "", userErr("%s不能超过 %d 个字", what, max)
	}
	return s, nil
}

// Limits of what users write.
const (
	maxProjectName = 60
	maxModuleName  = 40
	maxTitle       = 300
	maxText        = 200_000 // notes and descriptions, in characters
)

func checkText(s, what string) error {
	if utf8.RuneCountInString(s) > maxText {
		return userErr("%s太长了（最多 %d 个字）", what, maxText)
	}
	return nil
}

// nullable turns 0 into NULL for optional references and times.
func nullable(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

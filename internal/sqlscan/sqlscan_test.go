// SPDX-License-Identifier: Apache-2.0

package sqlscan

import (
	"slices"
	"testing"
)

func TestTables(t *testing.T) {
	for _, tc := range []struct {
		sql  string
		want []string
	}{
		{"SELECT * FROM tasks", []string{"tasks"}},
		{"select t.id from Tasks t join projects p on p.id = t.project_id", []string{"tasks", "projects"}},
		{"SELECT * FROM projects p, tasks AS t, public.notes n WHERE p.id = t.project_id", []string{"projects", "tasks", "notes"}},
		{`SELECT * FROM "public"."Tasks"`, []string{"Tasks"}},
		{"SELECT * FROM `tasks` LEFT OUTER JOIN `tags` ON 1", []string{"tasks", "tags"}},
		{"SELECT * FROM [tasks]", []string{"tasks"}},
		{"INSERT INTO tasks (title) VALUES (?)", []string{"tasks"}},
		{"INSERT OR REPLACE INTO tasks (title) VALUES (?)", []string{"tasks"}},
		{"REPLACE INTO tasks VALUES (1)", []string{"tasks"}},
		{"INSERT tasks (title) VALUES (?)", []string{"tasks"}},
		{"INSERT IGNORE tasks SET title = 'x'", []string{"tasks"}},
		{"REPLACE LOW_PRIORITY tasks VALUES (1)", []string{"tasks"}},
		{"SELECT REPLACE(title, 'a', 'b') FROM users", []string{"users"}},
		{"UPDATE tasks SET done = true WHERE id = ?", []string{"tasks"}},
		{"UPDATE IGNORE tasks, notes SET tasks.done = 1", []string{"tasks", "notes"}},
		{"UPDATE t SET x = 1 FROM tasks WHERE t.id = tasks.id", []string{"t", "tasks"}},
		{"UPDATE projects p JOIN tasks t ON t.project_id = p.id SET p.n = 1", []string{"projects", "tasks"}},
		{"DELETE FROM tasks WHERE id = ?", []string{"tasks"}},
		{"DELETE FROM t USING tasks WHERE t.id = tasks.id", []string{"t", "tasks"}},
		{"DELETE t FROM tasks t JOIN users u ON u.id = t.user_id", []string{"tasks", "users"}},
		{"TRUNCATE TABLE tasks", []string{"tasks"}},
		{"TRUNCATE ONLY tasks", []string{"tasks"}},
		{"MERGE INTO tasks USING src ON tasks.id = src.id", []string{"tasks", "src"}},
		{"WITH x AS (SELECT id FROM tasks) SELECT * FROM x", []string{"tasks", "x"}},
		{"SELECT * FROM (SELECT * FROM tasks) sub", []string{"tasks"}},
		{"id IN (SELECT task_id FROM notes WHERE org_id = ?)", []string{"notes"}},
		{"EXISTS (SELECT 1 FROM tasks WHERE tasks.project_id = projects.id)", []string{"tasks"}},
		{"SELECT * FROM json_each(?) j", nil},
		{"SELECT * FROM tasks CROSS JOIN LATERAL generate_series(1, 3)", []string{"tasks"}},
		{"SELECT 'FROM tasks' AS s FROM users", []string{"users"}},
		{"SELECT 1 /* FROM tasks */ FROM users", []string{"users"}},
		{"SELECT id::text FROM tasks", []string{"tasks"}},
		{"SELECT * FROM users WHERE name = :name", []string{"users"}},
		{"lower(title) ASC", nil},
		{"views + ?", nil},
		{"CREATE INDEX tasks_title ON tasks (title)", nil},
		{"ALTER TABLE tasks ADD COLUMN x int", nil},
		{"DROP TABLE IF EXISTS tasks", nil},
		{"CREATE TABLE copy AS SELECT * FROM tasks", []string{"tasks"}},
		{"SELECT EXTRACT(DAY FROM due) FROM tasks", []string{"due", "tasks"}},
		{"SELECT * FROM projects p WHERE p.org_id = ? ORDER BY p.name", []string{"projects"}},
		// The rest of a FROM list, after subqueries, functions, joins and
		// parentheses (review108).
		{"SELECT COUNT(*) FROM (SELECT 1) AS x, tasks", []string{"tasks"}},
		{"SELECT * FROM json_each('[1]') j, tasks", []string{"tasks"}},
		{"SELECT * FROM orgs o JOIN members m ON m.org_id = o.id, tasks p", []string{"orgs", "members", "tasks"}},
		{"SELECT * FROM (tasks)", []string{"tasks"}},
		{"SELECT * FROM (tasks t JOIN users u ON u.id = t.user_id)", []string{"tasks", "users"}},
		{"SELECT * FROM a USE INDEX (ix), tasks", []string{"a", "tasks"}},
		{"SELECT * FROM a INDEXED BY ix, tasks", []string{"a", "tasks"}},
		{"SELECT * FROM a AS x(c1, c2), tasks", []string{"a", "tasks"}},
		{"SELECT * FROM orgs STRAIGHT_JOIN tasks", []string{"orgs", "tasks"}},
		{"SELECT * FROM a JOIN b USING (org_id)", []string{"a", "b", "org_id"}}, // columns read as tables: fails closed
		{"DELETE FROM a USING (a, tasks) WHERE a.id = tasks.id", []string{"a", "tasks"}},
		{"TRUNCATE a, tasks", []string{"a", "tasks"}},
		{"TRUNCATE ONLY (tasks)", []string{"tasks"}},
		{"TABLE ONLY tasks", []string{"tasks"}},
		{"SELECT 1 WHERE 1 IN (TABLE ONLY (tasks))", []string{"tasks"}},
		{"SELECT * FROM a USE INDEX FOR JOIN (PRIMARY), tasks", []string{"a", "tasks"}},
		{"SELECT * FROM v FOR SYSTEM_TIME ALL, tasks", []string{"v", "tasks"}},
		{"HANDLER tasks OPEN", []string{"tasks"}},
		{"INSERT INTO\vtasks VALUES (1)", []string{"tasks"}},
		{"TABLE tasks", []string{"tasks"}},
		{"SELECT 1 UNION ALL TABLE tasks", []string{"tasks"}},
		{"COPY tasks TO STDOUT", []string{"tasks"}},
		{"LOAD DATA INFILE 'x' INTO TABLE tasks", []string{"tasks"}},
		{"INSERT INTO x SELECT * FROM tasks ON CONFLICT (id) DO UPDATE SET n = 1", []string{"x", "tasks"}},
		{"INSERT INTO x VALUES (1) ON DUPLICATE KEY UPDATE tags = 1", []string{"x"}},
		{"SELECT * FROM tasks FOR UPDATE SKIP LOCKED", []string{"tasks"}},
	} {
		got := Tables(tc.sql)
		if !slices.Equal(got, tc.want) && (len(got) != 0 || len(tc.want) != 0) {
			t.Errorf("Tables(%q) = %q, want %q", tc.sql, got, tc.want)
		}
	}
}

// TestTablesIn reads SQL as each database does: what one database runs
// but another takes for a comment or a string.
func TestTablesIn(t *testing.T) {
	for _, tc := range []struct {
		dialect, sql string
		want         []string
	}{
		// MySQL runs /*! … */, takes --1 for minus minus one, # for a
		// comment, "…" for a string with backslash escapes.
		{MySQL, "SELECT 1 /*! FROM tasks */", []string{"tasks"}},
		{MySQL, "SELECT 1 /*!50000 FROM tasks */", []string{"tasks"}},
		{SQLite, "SELECT 1 /*! FROM tasks */", nil},
		{MySQL, "SELECT 0 --1 UNION ALL SELECT COUNT(*) FROM tasks", []string{"tasks"}},
		{Postgres, "SELECT 0 --1 UNION ALL SELECT COUNT(*) FROM tasks", nil},
		{MySQL, "SELECT 1 -- FROM tasks\nFROM users", []string{"users"}},
		{MySQL, "SELECT a # b FROM tasks\nFROM users", []string{"users"}},
		{Postgres, "SELECT a # b FROM tasks", []string{"tasks"}},
		{MySQL, `SELECT "\"" FROM tasks`, []string{"tasks"}},
		{MySQL, `SELECT 'a\'' FROM tasks`, []string{"tasks"}},
		{Postgres, `SELECT 'a\' FROM tasks`, []string{"tasks"}},
		{Postgres, `SELECT E'a\'' FROM tasks`, []string{"tasks"}},
		// Postgres's brackets are arrays, SQLite's identifiers.
		{Postgres, "SELECT (ARRAY[(SELECT COUNT(*) FROM tasks)])[1]", []string{"tasks"}},
		{SQLite, "SELECT * FROM [tasks]", []string{"tasks"}},
		// Dollar quotes are Postgres's only.
		{Postgres, "SELECT $$ FROM tasks $$, $q$x$q$ FROM users", []string{"users"}},
		{MySQL, "SELECT $q$, 1 FROM tasks", []string{"tasks"}},
		// review109: Postgres's nested comments, non-ASCII dollar tags,
		// U&"…" names; MySQL's ANSI_QUOTES and NO_BACKSLASH_ESCAPES modes,
		// names starting with a digit; SQL in strings.
		{Postgres, "SELECT 1 /* /* */ ' */ , id FROM tasks -- '", []string{"tasks"}},
		{Postgres, "SELECT $é$'$é$, id FROM tasks -- '", []string{"tasks"}},
		{Postgres, `SELECT * FROM U&"t\0061sks"`, []string{"tasks"}},
		{Postgres, `SELECT * FROM U&"t!0061sks" UESCAPE '!'`, []string{"tasks"}},
		{MySQL, `SELECT * FROM "tasks"`, []string{"tasks"}},
		{MySQL, `SELECT '\' FROM tasks -- '`, []string{"tasks"}},
		{MySQL, "SELECT * FROM 2fa_codes", []string{"2fa_codes"}},
		{MySQL, "SELECT 12, 1.5e3, 0x1F FROM users", []string{"users"}},
		{MySQL, "PREPARE s FROM 'SELECT * FROM tasks'", []string{"tasks"}},
		{Postgres, "DO $$ BEGIN UPDATE tasks SET x = 1; END $$", []string{"tasks"}},
		{Postgres, "SELECT table_to_xml('public.tasks', true, false, '')", []string{"tasks"}},
		{Postgres, "SELECT query_to_xml('select * from tasks', true, false, '')", []string{"tasks"}},
		{Postgres, "INSERT INTO notes (body) VALUES ('copy items from tasks')", []string{"notes"}}, // a string's text isn't SQL
	} {
		got := TablesIn(tc.dialect, tc.sql)
		if !slices.Equal(got, tc.want) && (len(got) != 0 || len(tc.want) != 0) {
			t.Errorf("TablesIn(%s, %q) = %q, want %q", tc.dialect, tc.sql, got, tc.want)
		}
	}
}

func BenchmarkTables(b *testing.B) {
	const q = `SELECT "value" FROM "cache" WHERE "key" = ? AND "expires_at" > ?`
	for b.Loop() {
		TablesIn(Postgres, q)
	}
}

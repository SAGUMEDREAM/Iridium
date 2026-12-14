package store

import "strings"

// colorsSchema is migration 8: the colour tags given from a row's menu (api.Color), a session's by
// its id, a folder's by its absolute path.
const colorsSchema = `CREATE TABLE session_colors (session TEXT PRIMARY KEY, color TEXT NOT NULL);
	CREATE TABLE folder_colors (path TEXT PRIMARY KEY, color TEXT NOT NULL);`

// SetColor tags a session with a colour; "" takes it off.
func (s *Store) SetColor(session, color string) error {
	return s.setColor("session_colors", "session", session, color)
}

// SessionColor is session's colour tag ("" none).
func (s *Store) SessionColor(session string) string {
	var color string
	_ = s.db.QueryRow(`SELECT color FROM session_colors WHERE session = ?`, session).Scan(&color)
	return color
}

// SetFolderColor tags a folder with a colour; "" takes it off.
func (s *Store) SetFolderColor(path, color string) error {
	return s.setColor("folder_colors", "path", path, color)
}

func (s *Store) setColor(table, key, at, color string) error {
	if color == "" {
		_, err := s.db.Exec(`DELETE FROM `+table+` WHERE `+key+` = ?`, at)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO `+table+` (`+key+`, color) VALUES (?, ?) ON CONFLICT (`+key+`) DO UPDATE SET color = excluded.color`, at, color)
	return err
}

// KeepColors drops obsolete presets, preserving custom tags.

func (s *Store) KeepColors(colors []string) error {
	in := strings.TrimSuffix(strings.Repeat("?,", len(colors)), ",")
	args := make([]any, len(colors))
	for i, c := range colors {
		args[i] = c
	}
	stale := `color NOT IN (` + in + `) AND color NOT GLOB '#[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]'`
	for _, table := range []string{"session_colors", "folder_colors"} {
		if _, err := s.db.Exec(`DELETE FROM `+table+` WHERE `+stale, args...); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`UPDATE workspaces SET color = '' WHERE color <> '' AND `+stale, args...); err != nil {
		return err
	}
	return nil
}

// FolderColors is every folder's colour tag, by path.
func (s *Store) FolderColors() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT path, color FROM folder_colors`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var p, c string
		if err := rows.Scan(&p, &c); err != nil {
			return nil, err
		}
		out[p] = c
	}
	return out, rows.Err()
}

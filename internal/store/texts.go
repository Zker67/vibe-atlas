package store

// TextsWith returns every item note, those in the trash too, project
// description, icon of a project, module or organization, and field an AI
// change recorded (which undoing it puts back) that contains sub, for
// example to find the pictures still referred to.
func (s *Store) TextsWith(sub string) ([]string, error) {
	rows, err := s.conn().Query(`SELECT note FROM items WHERE instr(note, ?1) > 0
		UNION ALL SELECT note FROM trash WHERE instr(note, ?1) > 0
		UNION ALL SELECT description FROM projects WHERE instr(description, ?1) > 0
		UNION ALL SELECT icon FROM projects WHERE instr(icon, ?1) > 0
		UNION ALL SELECT detected_icon FROM projects WHERE instr(detected_icon, ?1) > 0
		UNION ALL SELECT icon FROM modules WHERE instr(icon, ?1) > 0
		UNION ALL SELECT icon FROM orgs WHERE instr(icon, ?1) > 0
		UNION ALL SELECT before FROM ai_changes WHERE instr(before, ?1) > 0
		UNION ALL SELECT after FROM ai_changes WHERE instr(after, ?1) > 0`, sub)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		out = append(out, text)
	}
	return out, rows.Err()
}

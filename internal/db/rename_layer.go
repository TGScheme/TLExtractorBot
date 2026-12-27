package db

import "context"

func (db *DB) RenameLayer(from, to int) error {
	ctx := context.Background()
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	statements := []string{
		`UPDATE layer_pages SET layer = $2, renamed_from = $1, updated_at = NOW()
		 WHERE layer = $1 AND NOT EXISTS (SELECT 1 FROM layer_pages WHERE layer = $2)`,
		`UPDATE recent_layers SET layer = $2
		 WHERE layer = $1 AND NOT EXISTS (SELECT 1 FROM recent_layers WHERE layer = $2)`,
		`UPDATE tl_objects SET layer = $2
		 WHERE layer = $1 AND scheme_id IN (SELECT id FROM schemes WHERE role = 'preview')`,
		`UPDATE schemes SET layer = $2 WHERE role = 'preview' AND layer = $1`,
		`UPDATE settings SET pulled_layer = 0, updated_at = NOW() WHERE pulled_layer = $1 AND $2 >= 0`,
	}
	for _, statement := range statements {
		if _, err = tx.Exec(ctx, statement, from, to); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

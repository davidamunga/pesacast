package store

import "context"

// SetColor changes the color that a business has in the admin. Empty means PesaCast's own.
func (s *Store) SetColor(ctx context.Context, business BusinessID, color string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM businesses WHERE id = ?`, business); err != nil {
			return err
		}
		return t.exec(`UPDATE businesses SET color = ? WHERE id = ?`, color, business)
	})
}

// SetLogo puts a PNG in the place of the one that a business had.
func (s *Store) SetLogo(ctx context.Context, business BusinessID, png []byte) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM businesses WHERE id = ?`, business); err != nil {
			return err
		}
		return t.exec(`INSERT INTO logos (business_id, version, png) VALUES (?, ?, ?)
			ON CONFLICT (business_id) DO UPDATE SET version = excluded.version, png = excluded.png`, business, newID("logo"), png)
	})
}

// RemoveLogo is fine with a business that has none.
func (s *Store) RemoveLogo(ctx context.Context, business BusinessID) error {
	return s.write(ctx, func(t tx) error {
		return t.exec(`DELETE FROM logos WHERE business_id = ?`, business)
	})
}

// Logo is the picture of a business, as a PNG.
func (s *Store) Logo(ctx context.Context, business BusinessID) (png []byte, err error) {
	err = s.queryRow(ctx, `SELECT png FROM logos WHERE business_id = ?`, business).Scan(&png)
	return png, notFound(err)
}

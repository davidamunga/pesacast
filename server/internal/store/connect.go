package store

import (
	"context"
	"crypto/rand"
	"time"
)

// ConnectLasts is how long a phone can use a setup link (ADR-0044).
const ConnectLasts = 10 * time.Minute

// NewConnectCode returns a code that one phone can change for the token and secret of a new sender,
// which was made just before. The database can only show them again until the code is deleted.
func (s *Store) NewConnectCode(ctx context.Context, business BusinessID, d NewSender, now time.Time) (code string, err error) {
	code = rand.Text() // 130 bits
	return code, s.write(ctx, func(t tx) error {
		if err := t.mustExist(`SELECT 1 FROM senders WHERE id = ? AND business_id = ? AND token_hash = ? AND revoked_at IS NULL`, d.ID, business, hash(d.Token)); err != nil {
			return err
		}
		return t.exec(`INSERT INTO connect_codes (code_hash, business_id, sender_id, sealed_token, ends_at) VALUES (?, ?, ?, ?, ?)`,
			hash(code), business, d.ID, s.key.Seal("connect:"+d.ID, d.Token), now.Add(ConnectLasts).UnixMilli())
	})
}

// UseConnectCode gives a phone what it needs to send a number's payments. claim is a text that the
// phone made: with the same one it can ask again, in case the first answer was lost. Nobody else can.
// The code also ends when the phone makes contact, or is replaced or removed.
func (s *Store) UseConnectCode(ctx context.Context, code, claim string, now time.Time) (numberID string, d NewSender, err error) {
	err = s.write(ctx, func(t tx) error {
		var token, secret string
		err := t.queryRow(`UPDATE connect_codes SET claim_hash = ?
			WHERE code_hash = ? AND ends_at > ? AND (claim_hash IS NULL OR claim_hash = ?) AND EXISTS (
				SELECT 1 FROM senders s JOIN numbers n ON n.id = s.number_id
				WHERE s.id = connect_codes.sender_id AND s.revoked_at IS NULL AND s.last_heard_at IS NULL AND n.removed_at IS NULL)
			RETURNING sender_id, sealed_token`, hash(claim), hash(code), now.UnixMilli(), hash(claim)).Scan(&d.ID, &token)
		if err != nil {
			return notFound(err)
		}
		if err := t.queryRow(`SELECT number_id, sealed_secret FROM senders WHERE id = ?`, d.ID).Scan(&numberID, &secret); err != nil {
			return err
		}
		if d.Token, err = s.key.Open("connect:"+d.ID, token); err != nil {
			return err
		}
		d.Secret, err = s.key.Open("sender:"+d.ID, secret)
		return err
	})
	if err != nil {
		return "", NewSender{}, err
	}
	return numberID, d, nil
}

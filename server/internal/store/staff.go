package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

// Owners invite people, and change or remove them (ADR-0040). Everything here checks inside its
// transaction that whoever asks is still an owner: another one may have removed them a moment ago.

var (
	ErrNotOwner  = errors.New("not an owner any more")
	ErrLastOwner = errors.New("there must be an owner")
)

// Share is a business that someone who is not an owner can see, or only some of its numbers.
type Share struct {
	Business    BusinessID `json:"business"`
	Name        string     `json:"-"` // of the business, when it is read
	EveryNumber bool       `json:"every_number"`
	Numbers     []string   `json:"numbers"`
}

// Staff is a person as an owner sees them.
type Staff struct {
	Person
	Shares []Share
	Used   time.Time // to the hour, or zero if they are not signed in anywhere
	Phones []Phone
}

// Phone is a number whose phone was connected by someone. They saw its token.
type Phone struct {
	Business BusinessID
	NumberID string
	Name     string
}

// Invite lets whoever has its link make an account.
type Invite struct {
	ID     string
	Name   string // who it is for
	Role   string
	Shares []Share
	Ends   time.Time
}

func (t tx) mustBeOwner() error {
	if t.by.ID == "" {
		return nil // a command on the server
	}
	err := t.mustExist(`SELECT 1 FROM people WHERE id = ? AND role = ?`, t.by.ID, Owner)
	if errors.Is(err, ErrNotFound) {
		return ErrNotOwner
	}
	return err
}

// describe says for the activity log what a role and its shares come to: the names of the
// businesses, and whether some are limited.
func (t tx) describe(shares []Share) (names string, limited []string, err error) {
	var all []string
	for _, v := range shares {
		var name string
		if err := t.queryRow(`SELECT name FROM businesses WHERE id = ?`, v.Business).Scan(&name); err != nil {
			return "", nil, notFound(err)
		}
		all = append(all, name)
		if !v.EveryNumber {
			limited = []string{someNumbers}
		}
	}
	return strings.Join(all, ", "), limited, nil
}

func described(role string, shares []Share, limited []string) []string {
	out := []string{"role_" + role}
	if len(shares) > 0 {
		out = append(out, theirBusinesses)
	}
	return append(out, limited...)
}

// tidy puts shares in one order without repeats. Owners have none: they see everything.
func tidy(role string, shares []Share) []Share {
	if role == Owner {
		return nil
	}
	var out []Share
	for _, v := range shares {
		v = Share{Business: BusinessID(clean(string(v.Business))), EveryNumber: v.EveryNumber, Numbers: slices.Clone(v.Numbers)}
		for i, n := range v.Numbers {
			v.Numbers[i] = clean(n)
		}
		slices.Sort(v.Numbers)
		if v.Numbers = slices.Compact(v.Numbers); v.EveryNumber {
			v.Numbers = nil
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b Share) int { return strings.Compare(string(a.Business), string(b.Business)) })
	return slices.CompactFunc(out, func(a, b Share) bool { return a.Business == b.Business })
}

func (t tx) checkShares(shares []Share) error {
	for _, v := range shares {
		if err := t.mustExist(`SELECT 1 FROM businesses WHERE id = ?`, v.Business); err != nil {
			return err
		}
		for _, n := range v.Numbers {
			if err := t.mustExist(activeNumber, n, v.Business); err != nil {
				return err
			}
		}
	}
	return nil
}

// addShares leaves out numbers that were removed after an invite was made.
func (t tx) addShares(personID string, shares []Share) error {
	for _, v := range shares {
		if err := t.exec(`INSERT INTO person_businesses (person_id, business_id, every_number) VALUES (?, ?, ?)`, personID, v.Business, v.EveryNumber); err != nil {
			return err
		}
		for _, n := range v.Numbers {
			if err := t.exec(`INSERT INTO person_numbers (person_id, business_id, number_id)
				SELECT CAST(? AS TEXT), business_id, id FROM numbers WHERE id = ? AND business_id = ? AND removed_at IS NULL`, personID, n, v.Business); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t tx) removeShares(personID string) error {
	if err := t.exec(`DELETE FROM person_numbers WHERE person_id = ?`, personID); err != nil {
		return err
	}
	return t.exec(`DELETE FROM person_businesses WHERE person_id = ?`, personID)
}

// Invite returns the code that lets its holder join. The name says who it is for.
func (s *Store) Invite(ctx context.Context, name, role string, shares []Share, now time.Time) (id, code string, ends time.Time, err error) {
	id, code, ends, shares = newID("inv"), newID("join"), now.Add(LinkLasts), tidy(role, shares)
	kept, err := json.Marshal(shares)
	if err != nil {
		return "", "", ends, err
	}
	return id, code, ends, s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.checkShares(shares); err != nil {
			return err
		}
		names, limited, err := t.describe(shares)
		if err != nil {
			return err
		}
		if err := t.exec(`INSERT INTO invites (id, code_hash, name, role, shares, made_by, ends_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, hash(code), clean(name), role, string(kept), t.by.ID, ends.UnixMilli()); err != nil {
			return err
		}
		return t.noteNamed(didInvite, "", id, clean(name), names, described(role, shares, limited)...)
	})
}

const selectInvite = `id, name, role, shares, ends_at`

func scanInvite(r scanner) (v Invite, err error) {
	var shares string
	var ends int64
	if err = r.Scan(&v.ID, &v.Name, &v.Role, &shares, &ends); err != nil {
		return v, err
	}
	v.Ends = time.UnixMilli(ends).UTC()
	return v, json.Unmarshal([]byte(shares), &v.Shares)
}

// Invites lists those that still work, newest first.
func (s *Store) Invites(ctx context.Context, now time.Time) ([]Invite, error) {
	all, err := list(ctx, s, scanInvite, `SELECT `+selectInvite+` FROM invites WHERE ends_at > ? ORDER BY ends_at DESC, id`, now.UnixMilli())
	if err != nil {
		return nil, err
	}
	for i := range all {
		if err := s.nameShares(ctx, all[i].Shares); err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (s *Store) nameShares(ctx context.Context, shares []Share) error {
	for i := range shares {
		b, err := s.Business(ctx, shares[i].Business)
		if err != nil {
			return err
		}
		shares[i].Name = b.Name
	}
	return nil
}

// CheckInvite says what the code would give. It does not use it up.
func (s *Store) CheckInvite(ctx context.Context, code string, now time.Time) (v Invite, err error) {
	v, err = scanInvite(s.queryRow(ctx, `SELECT `+selectInvite+` FROM invites WHERE code_hash = ? AND ends_at > ?`, hash(code), now.UnixMilli()))
	if errors.Is(err, sql.ErrNoRows) {
		return v, ErrLinkEnded
	}
	if err != nil {
		return v, err
	}
	return v, s.nameShares(ctx, v.Shares)
}

// RemoveInvite ends one before it is used.
func (s *Store) RemoveInvite(ctx context.Context, id string) error {
	return s.write(ctx, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		var name string
		if err := t.queryRow(`DELETE FROM invites WHERE id = ? RETURNING name`, clean(id)).Scan(&name); err != nil {
			return notFound(err)
		}
		return t.noteNamed(didRemoveInvite, "", clean(id), name, "")
	})
}

// Join makes an account with an invite and signs its person in. The ID and role of p are filled in.
func (s *Store) Join(ctx context.Context, code string, p Person, passwordHash, device string, now time.Time) (_ Person, session string, err error) {
	p = Person{ID: newID("per"), Name: clean(p.Name), Email: clean(p.Email)}
	err = s.write(ctx, func(t tx) error {
		v, err := scanInvite(t.queryRow(`DELETE FROM invites WHERE code_hash = ? AND ends_at > ? RETURNING `+selectInvite, hash(code), now.UnixMilli()))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrLinkEnded
		}
		if err != nil {
			return err
		}
		switch err := t.mustExist(`SELECT 1 FROM people WHERE email = ?`, p.Email); {
		case err == nil:
			return ErrTaken // and the invite is still there, because this is undone
		case !errors.Is(err, ErrNotFound):
			return err
		}
		p.Role = v.Role
		if err := t.exec(`INSERT INTO people (id, name, email, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			p.ID, p.Name, p.Email, passwordHash, p.Role, now.UnixMilli()); err != nil {
			return err
		}
		if err := t.addShares(p.ID, v.Shares); err != nil {
			return err
		}
		names, limited, err := t.describe(v.Shares)
		if err != nil {
			return err
		}
		t.by = p
		if err := t.noteNamed(didJoin, "", p.ID, v.Name, names, described(p.Role, v.Shares, limited)...); err != nil {
			return err
		}
		session, err = t.addSession(p.ID, device, now)
		return err
	})
	if err != nil {
		return Person{}, "", err
	}
	return p, session, nil
}

// People lists everyone, owners included, oldest first.
func (s *Store) People(ctx context.Context, now time.Time) ([]Staff, error) {
	live, err := s.liveAt(ctx, now)
	if err != nil {
		return nil, err
	}
	all, err := list(ctx, s, func(r scanner) (p Staff, err error) {
		var used *int64
		err = r.Scan(&p.ID, &p.Name, &p.Email, &p.Role, &used)
		p.Used = instant(used)
		return p, err
	}, `SELECT id, name, email, role, (SELECT MAX(s.last_used_at) FROM sessions s WHERE s.person_id = people.id AND `+liveSession+`)
		FROM people ORDER BY created_at, id`, live...)
	if err != nil {
		return nil, err
	}
	of := map[string]*Staff{}
	for i := range all {
		of[all[i].ID] = &all[i]
	}
	type share struct {
		person string
		Share
	}
	shares, err := list(ctx, s, func(r scanner) (v share, err error) {
		return v, r.Scan(&v.person, &v.Business, &v.Name, &v.EveryNumber)
	}, `SELECT m.person_id, b.id, b.name, m.every_number FROM person_businesses m JOIN businesses b ON b.id = m.business_id ORDER BY b.created_at, b.id`)
	if err != nil {
		return nil, err
	}
	type number struct {
		person   string
		business BusinessID
		id       string
	}
	numbers, err := list(ctx, s, func(r scanner) (v number, err error) {
		return v, r.Scan(&v.person, &v.business, &v.id)
	}, `SELECT x.person_id, x.business_id, n.id FROM person_numbers x JOIN numbers n ON n.id = x.number_id WHERE n.removed_at IS NULL ORDER BY n.created_at, n.id`)
	if err != nil {
		return nil, err
	}
	for _, v := range shares {
		for _, n := range numbers {
			if n.person == v.person && n.business == v.Business {
				v.Numbers = append(v.Numbers, n.id)
			}
		}
		if p := of[v.person]; p != nil {
			p.Shares = append(p.Shares, v.Share)
		}
	}
	phones, err := s.phonesAdded(ctx)
	for _, v := range phones {
		if p := of[v.person]; p != nil {
			p.Phones = append(p.Phones, v.Phone)
		}
	}
	return all, err
}

type addedPhone struct {
	person string
	Phone
}

// phonesAdded lists the phones that still send, with who connected each. The person can be gone.
func (s *Store) phonesAdded(ctx context.Context) ([]addedPhone, error) {
	return list(ctx, s, func(r scanner) (v addedPhone, err error) {
		return v, r.Scan(&v.person, &v.Business, &v.NumberID, &v.Name)
	}, `SELECT DISTINCT s.added_by, n.business_id, n.id, n.name FROM senders s JOIN numbers n ON n.id = s.number_id
		WHERE s.revoked_at IS NULL AND n.removed_at IS NULL AND s.added_by <> '' ORDER BY n.name, n.id`)
}

// PhonesOfRemoved lists phones to connect again: someone who was removed saw the token of each. One
// leaves the list when its number is connected again, or removed.
func (s *Store) PhonesOfRemoved(ctx context.Context) ([]Phone, error) {
	phones, err := s.phonesAdded(ctx)
	if err != nil {
		return nil, err
	}
	people, err := texts(ctx, s.db, `SELECT id FROM people`)
	var out []Phone
	for _, v := range phones {
		if !slices.Contains(people, v.person) && !slices.Contains(out, v.Phone) {
			out = append(out, v.Phone)
		}
	}
	return out, err
}

func (t tx) sharesOf(personID string) ([]Share, error) {
	businesses, err := texts(t.ctx, t.tx, t.s.bind(`SELECT business_id FROM person_businesses WHERE person_id = ? ORDER BY business_id`), personID)
	if err != nil {
		return nil, err
	}
	var out []Share
	for _, b := range businesses {
		v := Share{Business: BusinessID(b)}
		if err := t.queryRow(`SELECT every_number FROM person_businesses WHERE person_id = ? AND business_id = ?`, personID, b).Scan(&v.EveryNumber); err != nil {
			return nil, err
		}
		if !v.EveryNumber {
			if v.Numbers, err = texts(t.ctx, t.tx, t.s.bind(`SELECT x.number_id FROM person_numbers x JOIN numbers n ON n.id = x.number_id
				WHERE x.person_id = ? AND x.business_id = ? AND n.removed_at IS NULL ORDER BY x.number_id`), personID, b); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return tidy("", out), nil
}

func sameShares(a, b []Share) bool {
	return slices.EqualFunc(a, b, func(a, b Share) bool {
		return a.Business == b.Business && a.EveryNumber == b.EveryNumber && slices.Equal(a.Numbers, b.Numbers)
	})
}

// ChangePerson gives someone another role, or other businesses and numbers.
func (s *Store) ChangePerson(ctx context.Context, personID, role string, shares []Share) error {
	personID, shares = clean(personID), tidy(role, shares)
	return s.writeAbout(ctx, personID, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		var name, oldRole string
		if err := t.queryRow(`SELECT name, role FROM people WHERE id = ?`, personID).Scan(&name, &oldRole); err != nil {
			return notFound(err)
		}
		if err := t.checkShares(shares); err != nil {
			return err
		}
		old, err := t.sharesOf(personID)
		if err != nil {
			return err
		}
		if role == oldRole && sameShares(shares, old) {
			return nil
		}
		names, limited, err := t.describe(shares)
		if err != nil {
			return err
		}
		if err := t.noteNamed(didChangePerson, "", personID, name, names, described(role, shares, limited)...); err != nil {
			return err
		}
		if err := t.replaceShares(personID, shares); err != nil {
			return err
		}
		if err := t.exec(`UPDATE people SET role = ? WHERE id = ?`, role, personID); err != nil {
			return err
		}
		if oldRole != Owner || role == Owner {
			return nil
		}
		return t.ownerLeft(personID)
	})
}

// replaceShares keeps numbers that were removed from a business that they still have some numbers of.
// Nobody can choose those any more, and their payments are still there to see.
func (t tx) replaceShares(personID string, shares []Share) error {
	gone := map[BusinessID][]string{}
	for _, v := range shares {
		if v.EveryNumber {
			continue
		}
		numbers, err := texts(t.ctx, t.tx, t.s.bind(`SELECT x.number_id FROM person_numbers x JOIN numbers n ON n.id = x.number_id
			WHERE x.person_id = ? AND x.business_id = ? AND n.removed_at IS NOT NULL`), personID, string(v.Business))
		if err != nil {
			return err
		}
		gone[v.Business] = numbers
	}
	if err := t.removeShares(personID); err != nil {
		return err
	}
	if err := t.addShares(personID, shares); err != nil {
		return err
	}
	for business, numbers := range gone {
		for _, n := range numbers {
			if err := t.exec(`INSERT INTO person_numbers (person_id, business_id, number_id) VALUES (?, ?, ?)`, personID, business, n); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownerLeft is for someone who stops being an owner. The links they made must not let anyone in, or
// they could come back with one.
func (t tx) ownerLeft(personID string) error {
	if err := t.mustExist(ownerExists); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrLastOwner
		}
		return err
	}
	if err := t.exec(`DELETE FROM invites WHERE made_by = ?`, personID); err != nil {
		return err
	}
	return t.exec(`DELETE FROM links WHERE made_by = ?`, personID)
}

// RemovePerson ends an account and signs it out everywhere. What they did stays in the activity log.
func (s *Store) RemovePerson(ctx context.Context, personID string) error {
	personID = clean(personID)
	return s.writeAbout(ctx, personID, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.note(didRemovePerson, "", "people", personID, ""); err != nil {
			return err
		}
		if err := t.removeShares(personID); err != nil {
			return err
		}
		if err := t.removeSecond(personID); err != nil {
			return err
		}
		for _, query := range []string{
			`DELETE FROM sessions WHERE person_id = ?`,
			`DELETE FROM links WHERE person_id = ?`,
			`DELETE FROM people WHERE id = ?`,
		} {
			if err := t.exec(query, personID); err != nil {
				return err
			}
		}
		return t.ownerLeft(personID)
	})
}

// SignOutPerson ends every session that someone has. They can sign in again.
func (s *Store) SignOutPerson(ctx context.Context, personID string) error {
	personID = clean(personID)
	return s.writeAbout(ctx, personID, func(t tx) error {
		if err := t.mustBeOwner(); err != nil {
			return err
		}
		if err := t.note(didSignOutPerson, "", "people", personID, ""); err != nil {
			return err
		}
		return t.exec(`DELETE FROM sessions WHERE person_id = ?`, personID)
	})
}

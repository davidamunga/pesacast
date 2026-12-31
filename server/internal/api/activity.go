package api

import (
	"context"
	"net/http"
	"time"

	"github.com/davidamunga/pesacast/server/internal/store"
)

type entry struct {
	ID       string      `json:"id"`
	At       time.Time   `json:"at"`
	Action   string      `json:"action"`
	By       *numberName `json:"by,omitempty"`
	Business *numberName `json:"business,omitempty"`
	Item     string      `json:"item,omitempty"`
	Detail   string      `json:"detail,omitempty"`
	Changes  []string    `json:"changes,omitempty"`
	Times    int         `json:"times"`
	LastAt   *time.Time  `json:"last_at,omitempty"`
}

type entryList struct {
	Entries []entry `json:"entries"`
	More    bool    `json:"more"`
}

func named(id, name string) *numberName {
	if id == "" {
		return nil
	}
	return &numberName{id, name}
}

func (a *admin) activity(_ http.ResponseWriter, r *http.Request) (any, error) {
	all, err := a.Store.Activity(r.Context(), r.URL.Query().Get("before"), pageSize+1)
	if err != nil {
		return nil, err
	}
	out := entryList{make([]entry, min(len(all), pageSize)), len(all) > pageSize}
	for i := range out.Entries {
		e := all[i]
		out.Entries[i] = entry{e.ID, e.At, e.Action, named(e.By.ID, e.By.Name), named(string(e.Business.ID), e.Business.Name), e.Item, e.Detail, e.Changes, e.Times, nil}
		if e.Times > 1 {
			out.Entries[i].LastAt = &e.Last
		}
	}
	return out, nil
}

// wrongPassword does not change the answer if it fails. That would say more than the answer does. It
// goes on if the browser leaves, or whoever guesses could keep their tries out of the log.
func (a *admin) wrongPassword(r *http.Request, p store.Person) {
	a.noteWrong(r, func(ctx context.Context) error { return a.Store.WrongPassword(ctx, p) })
}

func (a *admin) noteWrong(r *http.Request, note func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 20*time.Second)
	defer cancel()
	if err := note(ctx); err != nil {
		a.Log.Error("a wrong password or code could not be noted", "error", err)
	}
}

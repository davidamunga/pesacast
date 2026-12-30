// Package updates looks on GitHub for a newer version of this server. It only tells: nothing is ever
// downloaded or installed, and the request says nothing about this server or its owner.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"
)

const (
	every       = 6 * time.Hour
	afterFailed = time.Hour
	notAgainFor = 10 * time.Second // however often somebody presses the button
	mostBytes   = 8 << 20
)

// The apps for phones and computers have releases in the same place, under other names.
const releases = "https://api.github.com/repos/davidamunga/pesacast/releases?per_page=100"

// Found is what the last look found. Latest is empty until one succeeded.
type Found struct {
	Latest string
	Newer  bool // than the version that runs
	At     time.Time
	Failed bool // the last look did, so Latest may be old
}

type Checker struct {
	Version string
	Log     *slog.Logger
	Now     func() time.Time
	On      func(context.Context) (bool, error) // whether to look without being asked
	From    string                              // another address, for tests

	looking sync.Mutex // one at a time
	mu      sync.Mutex
	found   Found
}

func (c *Checker) Found() Found {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.found
}

// Run looks now and then until ctx ends. A version that somebody built themself does not.
func (c *Checker) Run(ctx context.Context) {
	if _, ok := parse(c.Version); !ok {
		return
	}
	tick := time.NewTicker(time.Minute) // often, to notice that it was turned on
	defer tick.Stop()
	for {
		if on, err := c.On(ctx); err == nil && on && c.due() {
			c.Look(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (c *Checker) due() bool {
	last := c.Found()
	wait := every
	if last.Failed {
		wait = afterFailed
	}
	return last.At.IsZero() || c.Now().Sub(last.At) >= wait
}

// Look asks GitHub, unless it did a moment ago.
func (c *Checker) Look(ctx context.Context) Found {
	c.looking.Lock()
	defer c.looking.Unlock()
	last := c.Found()
	if !last.At.IsZero() && c.Now().Sub(last.At) < notAgainFor {
		return last
	}
	latest, err := c.ask(ctx)
	if ctx.Err() != nil {
		return last // whoever asked is gone, which says nothing about GitHub
	}
	next := Found{Latest: last.Latest, Newer: last.Newer, At: c.Now(), Failed: err != nil}
	if err != nil {
		if !last.Failed { // not every hour, on a server that may not reach the internet
			c.Log.Warn("could not look for a newer version", "error", err)
		}
	} else {
		ours, ok := parse(c.Version)
		next.Latest, next.Newer = latest.String(), ok && latest.after(ours)
	}
	c.mu.Lock()
	c.found = next
	c.mu.Unlock()
	return next
}

var client = &http.Client{Timeout: 15 * time.Second}

func (c *Checker) ask(ctx context.Context) (version, error) {
	from := c.From
	if from == "" {
		from = releases
	}
	req, err := http.NewRequestWithContext(ctx, "GET", from, nil)
	if err != nil {
		return version{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "pesacast-server") // GitHub wants one. Not which version
	res, err := client.Do(req)
	if err != nil {
		return version{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return version{}, errors.New("GitHub refused")
	}
	var all []struct {
		Tag        string `json:"tag_name"`
		Draft      bool
		Prerelease bool
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, mostBytes)).Decode(&all); err != nil {
		return version{}, err
	}
	var latest version
	for _, r := range all {
		const ours = "pesacast-server@"
		if r.Draft || r.Prerelease || len(r.Tag) < len(ours) || r.Tag[:len(ours)] != ours {
			continue
		}
		if v, ok := parse(r.Tag[len(ours):]); ok && v.after(latest) {
			latest = v
		}
	}
	if latest == (version{}) {
		return version{}, errors.New("GitHub has no release of the server")
	}
	return latest, nil
}

type version [3]int

var plain = regexp.MustCompile(`^(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

func parse(s string) (v version, ok bool) {
	m := plain.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

func (v version) after(o version) bool {
	for i := range v {
		if v[i] != o[i] {
			return v[i] > o[i]
		}
	}
	return false
}

func (v version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

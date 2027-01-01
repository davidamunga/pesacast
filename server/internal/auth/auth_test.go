package auth

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPasswords(t *testing.T) {
	a, err := Hash(t.Context(), "correct horse battery")
	if err != nil || !strings.HasPrefix(a, "$argon2id$v=19$m=65536,t=3,p=1$") {
		t.Fatal(a, err)
	}
	if b, _ := Hash(t.Context(), "correct horse battery"); a == b {
		t.Fatal("no salt")
	}
	for password, want := range map[string]bool{"correct horse battery": true, "Correct horse battery": false, "": false} {
		if got, err := Matches(t.Context(), password, a); got != want || err != nil {
			t.Fatal(password, got, err)
		}
	}
	if ok, err := Matches(t.Context(), "anything", ""); ok || err != nil {
		t.Fatal(ok, err)
	}
	// Made by the reference program: printf password | argon2 somesalt -id -t 2 -m 16 -p 1 -l 32
	const theirs = "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	if ok, err := Matches(t.Context(), "password", theirs); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for _, damaged := range []string{"x", "$argon2id$v=19$m=65536,t=0,p=1$c29tZXNhbHQ$CTFh", strings.Replace(theirs, "2id", "2i", 1), theirs[:80]} {
		if ok, err := Matches(t.Context(), "password", damaged); ok || err == nil {
			t.Fatal(damaged)
		}
	}
}

// Not parallel: it changes Memory, and parallel tests only start once it is over and has put it back.
func TestAnOldHashKeepsItsOwnSettings(t *testing.T) {
	before := Memory
	t.Cleanup(func() { Memory = before })
	Memory = 128
	old, err := Hash(t.Context(), "correct horse battery")
	if err != nil || !strings.HasPrefix(old, "$argon2id$v=19$m=128,t=3,p=1$") {
		t.Fatal(old, err)
	}
	for _, Memory = range []uint32{64, 256} {
		for password, want := range map[string]bool{"correct horse battery": true, "Correct horse battery": false} {
			if got, err := Matches(t.Context(), password, old); got != want || err != nil {
				t.Fatal(Memory, password, got, err)
			}
		}
	}
}

func TestAFloodOfSignInsIsTurnedAway(t *testing.T) {
	turn <- struct{}{} // one that takes long
	ctx, cancel := context.WithCancel(t.Context())
	var waiting sync.WaitGroup
	for range cap(queue) {
		waiting.Go(func() { Hash(ctx, "x") })
	}
	for len(queue) < cap(queue) {
		time.Sleep(time.Millisecond)
	}
	if _, err := Hash(t.Context(), "x"); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	cancel()
	waiting.Wait()
	<-turn
	if _, err := Hash(t.Context(), "x"); err != nil {
		t.Fatal(err)
	}
}

func TestWeak(t *testing.T) {
	for password, ok := range map[string]bool{
		"correct horse": true, "ng'ombe mlima jua": true, "x7Kp2mQ9vL4t": true, "горный велосипед": true,
		"elevenchars": false, "123456789012": false, "Password2026!": false, "PesaCast12345": false, "aaaabbbbcccc": false,
		"jane@example.com": false, "jane.12345678": false,
	} {
		if why := Weak(password, "jane@example.com"); (why == "") != ok {
			t.Errorf("%s: %q", password, why)
		}
	}
}

func TestLimit(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	l := Limit{Burst: 3, Every: time.Minute}
	take := func(want time.Duration) {
		t.Helper()
		if peek, got := l.Wait("a", now), l.Take("a", now); got != want || peek != want {
			t.Fatal(peek, got, want)
		}
	}
	l.GiveBack("a") // nothing to give back
	take(0)
	take(0)
	take(0)
	take(time.Minute)
	take(time.Minute) // refused tries cost nothing
	if l.Take("b", now) != 0 {
		t.Fatal("one key slows another")
	}
	l.GiveBack("a")
	take(0)
	take(time.Minute)
	now = now.Add(90 * time.Second)
	take(0)
	take(30 * time.Second)
	now = now.Add(time.Hour) // never more than Burst
	take(0)
	take(0)
	take(0)
	take(time.Minute)
}

func TestLimitForgets(t *testing.T) {
	now := time.Now()
	l := Limit{Burst: 3, Every: time.Minute}
	for i := range 100_000 {
		l.Take(strconv.Itoa(i), now.Add(time.Duration(i)*time.Second))
	}
	if len(l.paid) > 1000 {
		t.Fatal("keeps", len(l.paid))
	}
}

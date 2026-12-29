package payment

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func message(payments string) string {
	return `{"schema_version":1,"source":"android","device_id":"d","exported_at":"2026-12-29T09:00:00Z","transactions":[` + payments + `],"count":1}`
}

const good = `{"type":"mpesa_txn","direction":"received","amount":1250.5,"currency":"KES","from":"TEST SENDER","ref":"EXP0000001","time":"2026-12-29T12:00:00+03:00","balance":3000.29,"transaction_cost":0.0}`

func TestReadsAPayment(t *testing.T) {
	m, err := Read([]byte(message(good)))
	if err != nil || m.Problem != "" || m.Test || len(m.Payments) != 1 {
		t.Fatalf("%+v, %v", m, err)
	}
	p := m.Payments[0]
	if p.Ref != "EXP0000001" || p.Direction != "received" || p.Party != "TEST SENDER" || p.Currency != "KES" || p.Type != "mpesa_txn" ||
		p.Amount != 125050 || *p.Balance != 300029 || *p.Cost != 0 || !p.Time.Equal(time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("%+v", p)
	}
}

func TestWhatIsRefusedAndWhatIsSetAside(t *testing.T) {
	change := func(from, to string) string { return message(strings.Replace(good, from, to, 1)) }
	for name, c := range map[string]struct {
		body     string
		refused  bool
		payments int
		problem  string
	}{
		"empty":                       {"", true, 0, ""},
		"not JSON":                    {"hello", true, 0, ""},
		"cut short":                   {message(good)[:80], true, 0, ""},
		"a list":                      {"[]", true, 0, ""},
		"null":                        {"null", true, 0, ""},
		"newer format":                {strings.Replace(message(good), `n":1`, `n":2`, 1), false, 0, "format"},
		"no format":                   {`{"transactions":[` + good + `]}`, false, 0, "format"},
		"no payments":                 {message(""), false, 0, "no payments"},
		"payments missing":            {`{"schema_version":1}`, false, 0, "no payments"},
		"payments are not a list":     {`{"schema_version":1,"transactions":{}}`, false, 0, "no payments"},
		"one good, one broken":        {message(good + `,7,` + good), false, 2, "form"},
		"null payment":                {message("null"), false, 0, "form"},
		"no code":                     {change(`"ref":"EXP0000001",`, ""), false, 0, "code"},
		"blank code":                  {change("EXP0000001", "  "), false, 0, "code"},
		"code too long for the index": {change("EXP0000001", strings.Repeat("A", 5000)), false, 0, "code"},
		"control character in code":   {change("EXP0000001", `A\u0000`), false, 0, "code"},
		"no time":                     {change("2026-12-29T12:00:00+03:00", "today"), false, 0, "time"},
		"no direction":                {change("received", ""), false, 0, "in or went out"},
		"new direction":               {change("received", "reversal"), false, 1, ""},
		"amount as text":              {change("1250.5", `"1250.5"`), false, 0, "form"},
		"no amount":                   {change(`"amount":1250.5,`, ""), false, 0, "amount"},
		"negative amount":             {change("1250.5", "-1"), false, 0, "amount"},
		"impossible amount":           {change("1250.5", "1e300"), false, 0, "amount"},
		"no balance":                  {change(`"balance":3000.29,`, ""), false, 1, ""},
		"unknown extra field":         {change(`{"type"`, `{"new":{"a":[1]},"type"`), false, 1, ""},
	} {
		m, err := Read([]byte(c.body))
		if errors.Is(err, ErrUnreadable) != c.refused || len(m.Payments) != c.payments ||
			(c.problem == "") != (m.Problem == "") || !strings.Contains(m.Problem, c.problem) {
			t.Errorf("%s: %+v, %v", name, m, err)
		}
		if strings.Contains(m.Problem, "TEST SENDER") {
			t.Errorf("%s: the problem repeats what was sent", name)
		}
	}
}

func TestATestHoldsNoPayment(t *testing.T) {
	m, err := Read([]byte(`{"schema_version":1,"test":true,"transactions":[],"count":0}`))
	if err != nil || !m.Test || m.Problem != "" {
		t.Fatalf("%+v, %v", m, err)
	}
}

// What the phone's test button sends to a desktop, which passes it on.
func TestTheTestPaymentIsNoPayment(t *testing.T) {
	const test = `{"direction":"received","amount":500,"from":"Test Sender","ref":"TEST001XYZ","time":"2026-12-29T09:00:00Z"}`
	const real = `{"direction":"received","amount":500,"from":"JANE","ref":"TEST001XYZ","time":"2026-12-29T09:00:00Z"}`
	for items, want := range map[string]int{test: 0, test + "," + test: 0, real: 1, test + "," + real: 1} {
		m, err := Read([]byte(`{"schema_version":1,"source":"desktop","transactions":[` + items + `]}`))
		if err != nil || len(m.Payments) != want || m.Test != (want == 0) || m.Problem != "" {
			t.Errorf("%s: %+v, %v", items, m, err)
		}
	}
}

func TestMoneyIsExact(t *testing.T) {
	for in, want := range map[string]int64{"0.29": 29, "1.15": 115, "500.0": 50000, "1.0E7": 1_000_000_000, "149999.99": 14999999, "0": 0} {
		m, err := Read([]byte(message(strings.Replace(good, "1250.5", in, 1))))
		if err != nil || len(m.Payments) != 1 || m.Payments[0].Amount != want {
			t.Errorf("%s: %+v, %v", in, m, err)
		}
	}
}

func TestTimes(t *testing.T) {
	nine := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	for in, want := range map[string]time.Time{
		"2026-12-29T12:00:00+03:00":              nine,
		"2026-12-29T12:00+03:00":                 nine,
		"2026-12-29T09:00:00Z":                   nine,
		"2026-12-29T09:00Z":                      nine,
		"2026-12-29T12:00:00":                    nine, // Kenyan, if it does not say
		"2026-12-29T12:00":                       nine,
		"2026-12-29T12:00+03:00[Africa/Nairobi]": nine,
		"2026-12-29T09:00:00.123456789Z":         nine.Add(123 * time.Millisecond),
	} {
		if got, ok := readTime(in); !ok || !got.Equal(want) {
			t.Errorf("%s: %v %v", in, got, ok)
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, s := range []string{message(good), message(""), `{"test":true}`, "null", `{"schema_version":1,"transactions":[{"amount":1e999}]}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		m, err := Read(body)
		if err == nil && !m.Test && len(m.Payments) == 0 && m.Problem == "" {
			t.Fatal("something was dropped without a word")
		}
		for _, p := range m.Payments {
			if p.Ref == "" || len(p.Ref) > maxRef || p.Direction == "" || p.Amount < 0 || p.Time.IsZero() && p.Time.Year() != 1 {
				t.Fatalf("%+v", p)
			}
		}
	})
}

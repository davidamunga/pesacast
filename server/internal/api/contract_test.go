package api

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

// contract is docs/openapi/pesacast-server.yaml. Every request and answer in these tests goes
// through it, so the file cannot say one thing and the server another.
type contract struct {
	doc      map[string]any
	compiler *jsonschema.Compiler
}

func loadContract(t *testing.T) *contract {
	t.Helper()
	text, err := os.ReadFile("../../../docs/openapi/pesacast-server.yaml")
	must(t, err)
	var fromYAML any
	must(t, yaml.Unmarshal(text, &fromYAML))
	asJSON, err := json.Marshal(fromYAML)
	must(t, err)
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(asJSON))
	must(t, err)
	c := &contract{doc.(map[string]any), jsonschema.NewCompiler()}
	c.compiler.DefaultDraft(jsonschema.Draft2020)
	must(t, c.compiler.AddResource("server.json", doc))
	return c
}

// at follows a path of keys, and any $ref on the way. It returns the value and where it is.
func (c *contract) at(pointer string, keys ...string) (map[string]any, string) {
	v := c.doc
	for _, k := range strings.Split(strings.TrimPrefix(pointer, "#/"), "/") {
		v, _ = v[strings.ReplaceAll(k, "~1", "/")].(map[string]any)
	}
	for _, k := range keys {
		next, _ := v[k].(map[string]any)
		pointer += "/" + strings.ReplaceAll(k, "/", "~1")
		if ref, ok := next["$ref"].(string); ok && k != "schema" {
			next, pointer = c.at(ref)
		}
		v = next
	}
	return v, pointer
}

func (c *contract) fits(t *testing.T, what, pointer string, body []byte) {
	t.Helper()
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("%s is not JSON: %q", what, body)
	}
	s, err := c.compiler.Compile("server.json" + pointer)
	must(t, err)
	if err := s.Validate(v); err != nil {
		t.Fatalf("%s is not as in the OpenAPI file: %s\n%v", what, body, err)
	}
}

// template finds the path in the file that an address is an example of, as the router does: exact
// words win over {names}.
func (c *contract) template(address string) string {
	found, names := address, 100
	for path := range c.doc["paths"].(map[string]any) {
		a, b := strings.Split(address, "/"), strings.Split(path, "/")
		fits := len(a) == len(b)
		for i := 0; fits && i < len(a); i++ {
			fits = a[i] == b[i] || strings.HasPrefix(b[i], "{") && a[i] != ""
		}
		if n := strings.Count(path, "{"); fits && n < names {
			found, names = path, n
		}
	}
	return found
}

func (c *contract) check(t *testing.T, r *http.Request, sent []byte, res *http.Response) []byte {
	t.Helper()
	body, err := io.ReadAll(res.Body)
	must(t, err)
	what := r.Method + " " + r.URL.Path
	keys := []string{c.template(r.URL.Path), strings.ToLower(r.Method)}
	op, _ := c.at("#/paths", keys...)
	if op == nil {
		if res.StatusCode != 404 && res.StatusCode != 403 {
			t.Fatalf("%s is not in the OpenAPI file, but answers %d", what, res.StatusCode)
		}
		c.fits(t, what, "#/components/schemas/Refusal", body)
		return body
	}
	if res.StatusCode < 300 && sent != nil {
		_, schema := c.at("#/paths", append(keys, "requestBody", "content", "application/json", "schema")...)
		c.fits(t, "the request "+what, schema, sent)
	}
	keys = append(keys, "responses", strconv.Itoa(res.StatusCode))
	answer, _ := c.at("#/paths", keys...)
	if answer == nil {
		t.Fatalf("%s answers %d, which is not in the OpenAPI file: %s", what, res.StatusCode, body)
	}
	if answer["content"] == nil {
		if len(body) > 0 {
			t.Fatalf("%s %d should be empty: %s", what, res.StatusCode, body)
		}
		return body
	}
	got := res.Header.Get("Content-Type")
	if answer["content"].(map[string]any)[got] == nil {
		t.Fatalf("%s is %s", what, got)
	}
	if got != "application/json" {
		return body
	}
	_, schema := c.at("#/paths", append(keys, "content", "application/json", "schema")...)
	c.fits(t, what, schema, body)
	return body
}

func TestEveryRouteIsInTheOpenAPIFileAndTheOtherWayRound(t *testing.T) {
	c := loadContract(t)
	routes := (&admin{}).routes()
	maps.Copy(routes, (&public{}).routes())
	routes["POST /connect"] = (&admin{}).connect
	for route := range routes {
		method, path, _ := strings.Cut(route, " ")
		if op, _ := c.at("#/paths", path, strings.ToLower(method)); op == nil {
			t.Errorf("%s is not in the OpenAPI file", route)
		}
	}
	for path, ops := range c.doc["paths"].(map[string]any) {
		for method := range ops.(map[string]any) {
			if method != "parameters" && routes[strings.ToUpper(method)+" "+path] == nil {
				t.Errorf("%s %s is in the OpenAPI file only", method, path)
			}
		}
	}
}

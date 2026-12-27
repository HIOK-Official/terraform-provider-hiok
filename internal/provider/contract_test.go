package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/HIOK-Official/terraform-provider-hiok/internal/client"
)

// The provider against the API's own description of itself: every address it calls has to exist, and every field it sends has to be
// one the API reads. A field the API does not know is dropped in silence there, so `terraform apply` succeeds and does something else.
//
//	curl -s http://localhost:5001/swagger/v1/swagger.json > /tmp/swagger.json
//	HIOK_SPEC=/tmp/swagger.json go test ./internal/provider -run TestContract -v
type apiSpec struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas map[string]apiSchema `json:"schemas"`
	} `json:"components"`
}
type apiSchema struct {
	Ref        string               `json:"$ref"`
	AllOf      []apiSchema          `json:"allOf"`
	Properties map[string]apiSchema `json:"properties"`
	Additional json.RawMessage      `json:"additionalProperties"`
}

func (s *apiSpec) operation(method, path string) (template string, op json.RawMessage) {
	got := strings.Split(strings.Trim(path, "/"), "/")
	best := -1
	for t, ops := range s.Paths {
		raw, ok := ops[strings.ToLower(method)]
		if !ok {
			continue
		}
		want := strings.Split(strings.Trim(t, "/"), "/")
		if len(want) != len(got) {
			continue
		}
		fixed := 0
		for i := range want {
			if strings.HasPrefix(want[i], "{") {
				continue
			}
			if !strings.EqualFold(want[i], got[i]) {
				fixed = -1
				break
			}
			fixed++
		}
		if fixed > best {
			best, template, op = fixed, t, raw
		}
	}
	return template, op
}

// fields of the body, lower case; nil when the API takes anything.
func (s *apiSpec) fields(op json.RawMessage) map[string]bool {
	var o struct {
		RequestBody *struct {
			Content map[string]struct {
				Schema apiSchema `json:"schema"`
			} `json:"content"`
		} `json:"requestBody"`
	}
	_ = json.Unmarshal(op, &o)
	if o.RequestBody == nil {
		return map[string]bool{}
	}
	out := map[string]bool{}
	open := false
	var walk func(apiSchema)
	walk = func(x apiSchema) {
		if x.Ref != "" {
			x = s.Components.Schemas[x.Ref[strings.LastIndex(x.Ref, "/")+1:]]
		}
		for _, a := range x.AllOf {
			walk(a)
		}
		if len(x.Properties) == 0 && len(x.AllOf) == 0 {
			open = true
		}
		for k := range x.Properties {
			out[strings.ToLower(k)] = true
		}
	}
	for _, c := range o.RequestBody.Content {
		walk(c.Schema)
		break
	}
	if open {
		return nil
	}
	return out
}

func sampleOf(name string, f *schema.Schema) any {
	switch f.Type {
	case schema.TypeInt:
		return 1
	case schema.TypeFloat:
		return 1.0
	case schema.TypeBool:
		return true
	case schema.TypeMap:
		return map[string]any{"a": "b"}
	case schema.TypeList, schema.TypeSet:
		if r, ok := f.Elem.(*schema.Resource); ok {
			return []any{sampleAll(r.Schema)}
		}
		if e, ok := f.Elem.(*schema.Schema); ok {
			return []any{sampleOf(name, e)}
		}
		return []any{}
	}
	switch {
	case f.DiffSuppressFunc != nil:
		return "[]"
	case name == "region":
		return "canada"
	case strings.HasSuffix(name, "_id"), name == "id":
		return "22222222-2222-4222-8222-222222222222"
	case strings.Contains(name, "cidr"), strings.Contains(name, "address_space"):
		return "10.1.0.0/16"
	}
	return "sample"
}

func sampleAll(s map[string]*schema.Schema) map[string]any {
	out := map[string]any{}
	for k, f := range s {
		if f.Required || f.Optional {
			out[k] = sampleOf(k, f)
			if f.Default != nil && f.Type == schema.TypeString {
				out[k] = f.Default
			}
		}
	}
	return out
}

func TestContract(t *testing.T) {
	file := os.Getenv("HIOK_SPEC")
	if file == "" {
		t.Skip("set HIOK_SPEC to the API's swagger.json")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var spec apiSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	p := New()
	var names []string
	for n := range p.ResourcesMap {
		names = append(names, n)
	}
	for n := range p.DataSourcesMap {
		names = append(names, "data."+n)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			seen := map[string]bool{}
			var mu sync.Mutex
			last := map[string]any{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				mu.Lock()
				defer mu.Unlock()
				var sent map[string]any
				_ = json.Unmarshal(body, &sent)
				template, op := spec.operation(r.Method, r.URL.Path)
				key := r.Method + " " + r.URL.Path
				if op == nil {
					if !seen[key] {
						t.Errorf("the API has no %s", key)
					}
				} else if known := spec.fields(op); known != nil && !seen[key] {
					for k := range sent {
						if !known[strings.ToLower(k)] {
							t.Errorf("%s %s does not read %q", r.Method, template, k)
						}
					}
				}
				if known := spec.fields(op); op != nil && r.Method == http.MethodPost && !seen[key] {
					var left []string
					for k := range known {
						found := false
						for x := range sent {
							found = found || strings.EqualFold(x, k)
						}
						if !found {
							left = append(left, k)
						}
					}
					if sort.Strings(left); len(left) > 0 && len(left) < len(known) {
						t.Logf("%s also takes: %s", template, strings.Join(left, " "))
					}
				}
				seen[key] = true
				for k, v := range sent {
					last[k] = v
				}
				item := map[string]any{}
				for k, v := range last {
					item[k] = v
				}
				for k, v := range map[string]any{"id": "22222222-2222-4222-8222-222222222222", "resourceId": "22222222-2222-4222-8222-222222222222", "name": "sample", "status": "Running", "state": "running", "success": true, "isSuccess": true} {
					if _, ok := item[k]; !ok {
						item[k] = v
					}
				}
				var data any = item
				if r.Method == http.MethodGet && !strings.Contains(r.URL.Path, "22222222-") {
					data = []any{item}
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "isSuccess": true, "message": "ok", "data": data})
			}))
			defer srv.Close()
			c, err := client.New(srv.URL, "token", "", "", []string{"canada"})
			if err != nil {
				t.Fatal(err)
			}
			r := p.ResourcesMap[name]
			if d, ok := strings.CutPrefix(name, "data."); ok {
				r = p.DataSourcesMap[d]
			}
			d := schema.TestResourceDataRaw(t, r.Schema, sampleAll(r.Schema))
			run := func(what string, f func(context.Context, *schema.ResourceData, any) error) {
				ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
				defer stop()
				defer func() {
					if e := recover(); e != nil {
						t.Errorf("%s: %v", what, e)
					}
				}()
				_ = f(ctx, d, c) // what a made-up answer leads to is not the question here
				d.SetId("22222222-2222-4222-8222-222222222222")
			}
			if r.CreateContext != nil {
				run("create", func(ctx context.Context, d *schema.ResourceData, m any) error { r.CreateContext(ctx, d, m); return nil })
			}
			run("read", func(ctx context.Context, d *schema.ResourceData, m any) error { r.ReadContext(ctx, d, m); return nil })
			if r.UpdateContext != nil {
				d2 := schema.TestResourceDataRaw(t, r.Schema, sampleAll(r.Schema))
				d2.SetId("22222222-2222-4222-8222-222222222222")
				d = d2
				run("update", func(ctx context.Context, d *schema.ResourceData, m any) error { r.UpdateContext(ctx, d, m); return nil })
			}
			if r.DeleteContext != nil {
				run("delete", func(ctx context.Context, d *schema.ResourceData, m any) error { r.DeleteContext(ctx, d, m); return nil })
			}
			if len(seen) == 0 {
				t.Errorf("called nothing: not checked")
			}
		})
	}
}

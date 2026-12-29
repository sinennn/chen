package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chen/pkg/interlude"

	"github.com/gin-gonic/gin"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// fakeTable stands in for the source_users table and enforces the same
// constraints: username is required and unique, is_super_user is required.
type fakeTable struct {
	rows []map[string]any
	// raceOnInsert simulates another request creating the row first.
	raceOnInsert bool
}

func (f *fakeTable) respond(r *http.Request) (int, any) {
	refuse := func(msg string) (int, any) {
		return http.StatusConflict, map[string]any{"error": map[string]any{"code": "constraint", "message": msg}}
	}
	ok := func(data any) (int, any) { return http.StatusOK, map[string]any{"data": data} }

	var body map[string]any
	if r.Body != nil {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
	}
	switch r.Method {
	case http.MethodGet:
		found := []map[string]any{}
		for _, row := range f.rows {
			match := true
			for _, filter := range r.URL.Query()["filter"] {
				p := strings.SplitN(filter, ".", 3)
				value, _ := row[p[0]].(string)
				if (p[1] == "eq" && value != p[2]) || (p[1] == "neq" && value == p[2]) {
					match = false
				}
			}
			if match {
				found = append(found, row)
			}
		}
		return ok(found)
	case http.MethodPost:
		if f.raceOnInsert {
			f.raceOnInsert = false
			f.rows = append(f.rows, body)
			return refuse("duplicate id")
		}
		if body["username"] == nil || body["is_super_user"] == nil {
			return refuse("null value in required column")
		}
		for _, row := range f.rows {
			if row["username"] == body["username"] {
				return refuse("duplicate username")
			}
		}
		f.rows = append(f.rows, body)
		return ok(body)
	default: // update by id
		for _, row := range f.rows {
			if strings.HasSuffix(r.URL.Path, "/"+row["id"].(string)) {
				for k, v := range body {
					row[k] = v
				}
				return ok(row)
			}
		}
		return http.StatusNotFound, map[string]any{"error": map[string]any{"code": "not_found", "message": "no row"}}
	}
}

func setup(t *testing.T) (*fakeTable, func(method, userID, body string) (int, map[string]any)) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	table := &fakeTable{}

	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = roundTripper(func(r *http.Request) (*http.Response, error) {
		status, payload := table.respond(r)
		encoded, _ := json.Marshal(payload)
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(string(encoded))),
			Request:    r,
		}, nil
	})

	t.Setenv("INTERLUDE_PROJECT_ID", "test-project")
	t.Setenv("INTERLUDE_PUBLISHABLE_KEY", "test-publishable")
	t.Setenv("INTERLUDE_SECRET_KEY", "test-secret")
	if err := interlude.InitClient(); err != nil {
		t.Fatal(err)
	}

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", c.GetHeader("X-Test-User"))
		c.Set("user_email", c.GetHeader("X-Test-User")+"@example.com")
	})
	RegisterProtectedRoutes(router.Group(""))

	return table, func(method, userID, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, "/user", strings.NewReader(body))
		req.Header.Set("X-Test-User", userID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
}

func TestSeveralNewUsersCanSignUp(t *testing.T) {
	table, call := setup(t)
	for _, id := range []string{"u1", "u2", "u1"} {
		status, profile := call(http.MethodGet, id, "")
		if status != http.StatusOK || profile["id"] != id || profile["email"] != id+"@example.com" {
			t.Fatalf("%s: got %d %v", id, status, profile)
		}
		// The app sends users with a blank username to the username screen.
		if profile["username"] != "" {
			t.Fatalf("%s: username = %v, want blank", id, profile["username"])
		}
	}
	if len(table.rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(table.rows))
	}
}

func TestParallelFirstRequestReturnsExistingProfile(t *testing.T) {
	table, call := setup(t)
	table.raceOnInsert = true
	if status, profile := call(http.MethodGet, "u1", ""); status != http.StatusOK || profile["id"] != "u1" {
		t.Fatalf("got %d %v", status, profile)
	}
}

func TestUsersCannotGrantThemselvesPrivileges(t *testing.T) {
	table, call := setup(t)
	call(http.MethodGet, "u1", "")

	status, out := call(http.MethodPost, "u1", `{"username":"ada","avatar_id":"a1","is_super_user":true,"is_premium":true,"id":"u2"}`)
	if status != http.StatusOK {
		t.Fatalf("got %d %v", status, out)
	}
	row := table.rows[0]
	if row["username"] != "ada" || row["avatar_id"] != "a1" {
		t.Errorf("allowed fields not saved: %v", row)
	}
	if row["is_super_user"] != false || row["is_premium"] != false || row["id"] != "u1" {
		t.Errorf("protected fields changed: %v", row)
	}

	for _, body := range []string{`{"is_super_user":true}`, `{"username":" "}`, `{"username":"~pending:u2"}`} {
		if status, _ := call(http.MethodPost, "u1", body); status != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", body, status)
		}
	}
}

func TestUserTagCanBeSetAndCleared(t *testing.T) {
	table, call := setup(t)
	call(http.MethodGet, "u1", "")
	call(http.MethodGet, "u2", "")

	for _, empty := range []string{`null`, `""`} {
		if status, out := call(http.MethodPost, "u1", `{"username":"ada","user_tag":"ada1"}`); status != http.StatusOK || table.rows[0]["user_tag"] != "ada1" {
			t.Fatalf("set: got %d %v", status, out)
		}
		if status, _ := call(http.MethodPost, "u2", `{"user_tag":"ada1"}`); status != http.StatusConflict {
			t.Fatalf("taken tag: got %d, want 409", status)
		}
		if status, out := call(http.MethodPost, "u1", `{"username":"ada","user_tag":`+empty+`}`); status != http.StatusOK || table.rows[0]["user_tag"] != nil {
			t.Fatalf("clear with %s: got %d %v, tag %v", empty, status, out, table.rows[0]["user_tag"])
		}
	}

	if status, _ := call(http.MethodPost, "u1", `{"user_tag":5}`); status != http.StatusBadRequest {
		t.Fatalf("non-string tag: got %d, want 400", status)
	}
}

package service_test

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestUnknownAPIPathsReturnJSONError(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()
	for _, path := range []string{"/api", "/api/", "/api/v1/nothing", "/api/v1/health/more", "/api/v2/health"} {
		client.request("GET", path, nil).wantError(http.StatusNotFound, "not_found")
	}
	client.request("POST", "/api/v1/nothing", map[string]string{}).wantError(http.StatusNotFound, "not_found")
}

func TestWrongMethodNamesAllowedOnes(t *testing.T) {
	t.Parallel()
	client := startService(t, nil).client()

	res := client.request("PUT", "/api/v1/admin/session", nil)
	res.wantError(http.StatusMethodNotAllowed, "method_not_allowed")
	if got, want := res.header.Get("Allow"), "DELETE, GET, HEAD, POST"; got != want {
		t.Errorf("Allow = %q, want %q", got, want)
	}
}

func TestInternalErrorHidesItsCause(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	client := s.client()
	dropAllTables(t, s.dataPath)

	res := client.signIn(testPassword)
	res.wantError(http.StatusInternalServerError, "internal_error")
	for _, internal := range []string{"SQL", "table", "sessions"} {
		if strings.Contains(string(res.body), internal) {
			t.Errorf("body = %s, must not contain %q", res.body, internal)
		}
	}
}

// dropAllTables breaks the data file under the running service.
func dropAllTables(t *testing.T, dataPath string) {
	t.Helper()
	db, err := sql.Open("sqlite", dataPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(t.Context(), "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var drops []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		drops = append(drops, fmt.Sprintf("DROP TABLE %q", name))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), strings.Join(drops, ";")); err != nil {
		t.Fatal(err)
	}
}

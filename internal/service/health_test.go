package service_test

import (
	"net/http"
	"reflect"
	"testing"
)

func TestHealthReportsOnlyThatTheServiceRuns(t *testing.T) {
	t.Parallel()
	res := startService(t, nil).newCaller(t).request("GET", "/api/v1/health", nil)
	res.wantStatus(http.StatusOK)

	var got map[string]any
	res.decode(&got)
	if want := map[string]any{"status": "ok"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health = %v, want %v", got, want)
	}
}

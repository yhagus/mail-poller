package service_test

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestAllDataIsInOneFileWhileTheServiceRuns(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	s.administrator(t) // Writes a session.

	files, err := filepath.Glob(filepath.Join(filepath.Dir(s.dataPath), "*"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{s.dataPath}; !slices.Equal(files, want) {
		t.Errorf("data files = %v, want %v", files, want)
	}
}

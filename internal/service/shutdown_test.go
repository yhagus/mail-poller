package service_test

import "testing"

func TestNormalShutdownIsNotReportedAsFailure(t *testing.T) {
	t.Parallel()
	s := startService(t, nil)
	failed := s.running.Failed()

	s.stop()

	select {
	case err := <-failed:
		t.Errorf("Failed() delivered %v after a normal shutdown, want nothing", err)
	default:
	}
}

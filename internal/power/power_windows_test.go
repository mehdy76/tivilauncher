package power

import "testing"

// Sleeping, restarting and shutting down are on the manual checklist.
func TestAllowShutdown(t *testing.T) {
	if err := allowShutdown(); err != nil {
		t.Fatal(err)
	}
}

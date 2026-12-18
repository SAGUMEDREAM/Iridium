package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPruneOutboxCap(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "iridium.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i := 0; i < 8; i++ {
		if _, err := st.Post("satori", "s1", "login-updated", `{"n":1}`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Post("other", "s1", "msg", `{"n":2}`); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneOutboxCap("satori", 24*time.Hour, 3); err != nil {
		t.Fatal(err)
	}
	rows, err := st.OutboxAfter("satori", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("want 3 satori rows after cap, got %d", len(rows))
	}
	other, err := st.OutboxAfter("other", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 1 {
		t.Fatalf("other plugin rows must stay intact, got %d", len(other))
	}
}

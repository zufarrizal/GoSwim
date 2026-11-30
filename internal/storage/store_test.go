package storage

import "testing"

func TestStoreBookmarksHistorySettings(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	cfg := st.GetSettings()
	cfg.SearchEngine = "startpage"
	if err := st.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	if err := st.AddBookmark("b1", "Example", "https://example.com", "example.com.png"); err != nil {
		t.Fatalf("AddBookmark failed: %v", err)
	}
	if len(st.ListBookmarks()) != 1 {
		t.Fatalf("expected 1 bookmark")
	}
	if err := st.RemoveBookmark("b1"); err != nil {
		t.Fatalf("RemoveBookmark failed: %v", err)
	}
	if err := st.AddHistory("h1", "Go", "https://go.dev"); err != nil {
		t.Fatalf("AddHistory failed: %v", err)
	}
	if len(st.ListHistory(10)) != 1 {
		t.Fatalf("expected 1 history entry")
	}
	if err := st.ClearHistory(); err != nil {
		t.Fatalf("ClearHistory failed: %v", err)
	}
}

package main

import "testing"

// TestFetchFeedLive fetches a real feed over the network. It is skipped with
// `go test -short` so offline runs and CI aren't affected.
func TestFetchFeedLive(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping network test in -short mode")
	}

	feed, err := fetchFeed("https://kobzol.github.io/feed.xml")
	if err != nil {
		t.Fatalf("fetchFeed: %v", err)
	}
	if feed.Title == "" {
		t.Error("expected a feed title")
	}
	if len(feed.Articles) == 0 {
		t.Fatal("expected at least one article")
	}

	t.Logf("Title: %s, Articles: %d", feed.Title, len(feed.Articles))
	for i, a := range feed.Articles {
		if i >= 3 {
			break
		}
		if a.Title == "" || a.GUID == "" {
			t.Errorf("article %d missing title or GUID: %+v", i, a)
		}
		t.Logf("--- %s (%s)", a.Title, a.Published)
	}
}

func TestCleanHTML(t *testing.T) {
	got := cleanHTML("<p>Hello &amp; welcome</p><br/><div>  second line </div>")
	want := "Hello & welcome\nsecond line"
	if got != want {
		t.Errorf("cleanHTML = %q, want %q", got, want)
	}
}

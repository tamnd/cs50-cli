package cs50_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tamnd/cs50-cli/cs50"
)

// minWeeksHTML is a minimal excerpt of the CS50x weeks page with five real weeks.
const minWeeksHTML = `<!DOCTYPE html>
<html lang="en-us">
<head><title>Weeks - CS50x 2024</title></head>
<body>
<ul>
  <li data-marker="*"><a href="https://cs50.ai/">CS50.ai</a></li>
  <li data-marker="*"><a href="../new/">What's new for 2024?</a></li>
  <li data-marker="*"><a href="0/">Week 0</a> Scratch</li>
  <li data-marker="*"><a href="1/">Week 1</a> C</li>
  <li data-marker="*"><a href="2/">Week 2</a> Arrays</li>
  <li data-marker="*"><a href="ai/">Week 6.5</a> Artificial Intelligence</li>
  <li data-marker="*"><a href="10/">Week 10</a> Cybersecurity</li>
  <li data-marker="*"><a href="../practice/">Additional Practice</a></li>
</ul>
</body>
</html>`

func newTestServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request missing User-Agent")
		}
		_, _ = w.Write([]byte(body))
	}))
}

func newTestClient(baseURL string) *cs50.Client {
	cfg := cs50.DefaultConfig()
	cfg.BaseURL = baseURL
	cfg.Rate = 0
	cfg.Retries = 0
	cfg.Timeout = 5 * time.Second
	return cs50.NewClient(cfg)
}

func TestWeeks(t *testing.T) {
	srv := newTestServer(t, minWeeksHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	weeks, err := c.Weeks(context.Background(), "x", "2024", 0)
	if err != nil {
		t.Fatalf("Weeks: %v", err)
	}

	// Should have 5 real weeks (external and parent-relative links filtered out)
	if len(weeks) != 5 {
		t.Fatalf("got %d weeks, want 5; weeks=%v", len(weeks), weeks)
	}

	w0 := weeks[0]
	if w0.Title != "Week 0" {
		t.Errorf("week 0 title = %q, want Week 0", w0.Title)
	}
	if w0.Topic != "Scratch" {
		t.Errorf("week 0 topic = %q, want Scratch", w0.Topic)
	}
	if w0.Number != 0 {
		t.Errorf("week 0 number = %d, want 0", w0.Number)
	}
	if w0.URL == "" {
		t.Error("week 0 URL is empty")
	}
	if !strings.Contains(w0.URL, "0/") {
		t.Errorf("week 0 URL = %q, expected to contain 0/", w0.URL)
	}
	if w0.NotesURL == "" {
		t.Error("week 0 NotesURL is empty")
	}
	if w0.Course != "x" {
		t.Errorf("week 0 course = %q, want x", w0.Course)
	}

	// Week 6.5 (AI week)
	wAI := weeks[3]
	if wAI.Title != "Week 6.5" {
		t.Errorf("AI week title = %q, want Week 6.5", wAI.Title)
	}
	if wAI.Topic != "Artificial Intelligence" {
		t.Errorf("AI week topic = %q, want Artificial Intelligence", wAI.Topic)
	}

	// Week 10 (last)
	w10 := weeks[4]
	if w10.Number != 10 {
		t.Errorf("last week number = %d, want 10", w10.Number)
	}
	if w10.Topic != "Cybersecurity" {
		t.Errorf("last week topic = %q, want Cybersecurity", w10.Topic)
	}
}

func TestWeeksLimit(t *testing.T) {
	srv := newTestServer(t, minWeeksHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	weeks, err := c.Weeks(context.Background(), "x", "2024", 2)
	if err != nil {
		t.Fatalf("Weeks: %v", err)
	}
	if len(weeks) != 2 {
		t.Fatalf("got %d weeks with limit 2, want 2", len(weeks))
	}
}

func TestWeeksDefaultCourse(t *testing.T) {
	srv := newTestServer(t, minWeeksHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	// empty course should use DefaultCourse
	weeks, err := c.Weeks(context.Background(), "", "2024", 0)
	if err != nil {
		t.Fatalf("Weeks with empty course: %v", err)
	}
	if len(weeks) == 0 {
		t.Error("expected weeks with default course")
	}
	if weeks[0].Course != cs50.DefaultCourse {
		t.Errorf("course = %q, want %q", weeks[0].Course, cs50.DefaultCourse)
	}
}

func TestSearch(t *testing.T) {
	srv := newTestServer(t, minWeeksHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	results, err := c.Search(context.Background(), "scratch", "x", "2024", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if !strings.Contains(results[0].Topic, "Scratch") {
		t.Errorf("result topic = %q, want Scratch", results[0].Topic)
	}
}

func TestSearchCaseInsensitive(t *testing.T) {
	srv := newTestServer(t, minWeeksHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	results, err := c.Search(context.Background(), "ARRAYS", "x", "2024", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results for ARRAYS, want 1", len(results))
	}
}

func TestSearchNoMatch(t *testing.T) {
	srv := newTestServer(t, minWeeksHTML)
	defer srv.Close()

	c := newTestClient(srv.URL)
	results, err := c.Search(context.Background(), "zzznomatch", "x", "2024", 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("got %d results for no-match query, want 0", len(results))
	}
}

func TestRetryOn503(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(minWeeksHTML))
	}))
	defer srv.Close()

	cfg := cs50.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	cfg.Timeout = 10 * time.Second
	c := cs50.NewClient(cfg)

	_, err := c.Weeks(context.Background(), "x", "2024", 0)
	if err != nil {
		t.Fatalf("expected retry to succeed: %v", err)
	}
	if hits < 3 {
		t.Errorf("expected at least 3 hits, got %d", hits)
	}
}

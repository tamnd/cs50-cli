// Package cs50 is the library behind the cs50 command line:
// the HTTP client, request shaping, and the typed data models for
// Harvard's CS50 courses.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries
// transient failures (429 and 5xx) that any public site may throw.
package cs50

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to the course website.
const DefaultUserAgent = "cs50/dev (+https://github.com/tamnd/cs50-cli)"

// DefaultCourse is used when none is provided.
const DefaultCourse = "x"

// DefaultYear is the course year used by default.
const DefaultYear = "2024"

// Config holds constructor parameters.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://cs50.harvard.edu",
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to the CS50 course website over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client with the given config.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// Week is a single week entry from the CS50 course schedule.
type Week struct {
	Number   int    `json:"number"`
	Title    string `json:"title"`
	Topic    string `json:"topic"`
	URL      string `json:"url"`
	NotesURL string `json:"notes_url"`
	SlideURL string `json:"slide_url"`
	VideoURL string `json:"video_url"`
	Course   string `json:"course"`
}

// Weeks fetches the weeks listing page for the given course and year,
// and returns parsed week entries. course defaults to DefaultCourse when empty.
// year defaults to DefaultYear when empty. limit <= 0 returns all.
func (c *Client) Weeks(ctx context.Context, course, year string, limit int) ([]Week, error) {
	if course == "" {
		course = DefaultCourse
	}
	if year == "" {
		year = DefaultYear
	}
	rawURL := c.cfg.BaseURL + "/" + course + "/" + year + "/weeks/"
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, fmt.Errorf("weeks %s/%s: %w", course, year, err)
	}
	weeks := parseWeeks(string(body), course, year, c.cfg.BaseURL)
	if limit > 0 && limit < len(weeks) {
		weeks = weeks[:limit]
	}
	return weeks, nil
}

// Search filters weeks whose Title or Topic contains query (case-insensitive).
// course and year default to their defaults when empty. limit <= 0 returns all matches.
func (c *Client) Search(ctx context.Context, query, course, year string, limit int) ([]Week, error) {
	all, err := c.Weeks(ctx, course, year, 0)
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(query)
	var out []Week
	for _, w := range all {
		if strings.Contains(strings.ToLower(w.Title), q) ||
			strings.Contains(strings.ToLower(w.Topic), q) {
			out = append(out, w)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

// ─── HTTP ────────────────────────────────────────────────────────────────────

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,*/*")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// ─── HTML parsing ─────────────────────────────────────────────────────────────

// parseWeeks parses the weeks listing HTML and returns week entries.
// It uses only stdlib strings — no golang.org/x/net/html.
//
// The page structure is a <ul> of <li> items like:
//
//	<li data-marker="*"><a href="0/">Week 0</a> Scratch</li>
//	<li data-marker="*"><a href="ai/">Week 6.5</a> Artificial Intelligence</li>
func parseWeeks(html, course, year, baseURL string) []Week {
	var weeks []Week

	// The course base for resolving relative hrefs.
	courseBase := baseURL + "/" + course + "/" + year + "/"

	// Split by <li and process each block.
	parts := strings.Split(html, "<li")
	for _, part := range parts[1:] {
		// Only items with data-marker="*" are navigation items.
		if !strings.HasPrefix(part, ` data-marker="*"`) {
			continue
		}
		// Find the closing </li>.
		end := strings.Index(part, "</li>")
		if end == -1 {
			continue
		}
		item := part[:end]

		// Extract href from the <a> tag.
		href := extractAttr(item, "href")
		if href == "" {
			continue
		}

		// Only local week links match: numeric or "ai" style short paths.
		// We skip external URLs (http://...) and parent-relative (../).
		if strings.HasPrefix(href, "http") || strings.HasPrefix(href, "..") {
			continue
		}

		// Extract the link text: "Week 0", "Week 6.5", etc.
		linkText := extractLinkText(item)
		if !strings.HasPrefix(linkText, "Week ") {
			continue
		}

		// The topic is the text after the </a> closing tag.
		topic := extractPostLinkText(item)
		if topic == "" {
			continue
		}

		// Parse week number from "Week 0", "Week 6.5", "Week 10", etc.
		weekNumStr := strings.TrimPrefix(linkText, "Week ")
		weekNum := parseWeekNumber(weekNumStr)

		weekURL := courseBase + href
		notesURL := weekURL + "notes/"
		// CS50 slides are within the week page itself; use notes as fallback.
		slideURL := weekURL + "slides/"

		weeks = append(weeks, Week{
			Number:   weekNum,
			Title:    linkText,
			Topic:    topic,
			URL:      weekURL,
			NotesURL: notesURL,
			SlideURL: slideURL,
			VideoURL: "",
			Course:   course,
		})
	}
	return weeks
}

// parseWeekNumber converts "0", "6.5", "10" to an int (truncating decimal).
func parseWeekNumber(s string) int {
	// Try to parse integer part before any decimal.
	dot := strings.Index(s, ".")
	if dot != -1 {
		s = s[:dot]
	}
	n := 0
	for _, ch := range s {
		if ch >= '0' && ch <= '9' {
			n = n*10 + int(ch-'0')
		}
	}
	return n
}

// extractAttr returns the value of the first href="..." in s.
func extractAttr(s, attrName string) string {
	needle := attrName + `="`
	idx := strings.Index(s, needle)
	if idx == -1 {
		return ""
	}
	start := idx + len(needle)
	end := strings.Index(s[start:], `"`)
	if end == -1 {
		return ""
	}
	return s[start : start+end]
}

// extractLinkText returns the text content of the first <a>...</a> in s.
func extractLinkText(s string) string {
	aStart := strings.Index(s, "<a")
	if aStart == -1 {
		return ""
	}
	closeTag := strings.Index(s[aStart:], ">")
	if closeTag == -1 {
		return ""
	}
	content := s[aStart+closeTag+1:]
	endA := strings.Index(content, "</a>")
	if endA == -1 {
		return ""
	}
	return cleanText(stripHTMLTags(content[:endA]))
}

// extractPostLinkText returns text that appears after </a> in the item.
func extractPostLinkText(s string) string {
	endA := strings.Index(s, "</a>")
	if endA == -1 {
		return ""
	}
	after := s[endA+4:]
	return cleanText(stripHTMLTags(after))
}

// stripHTMLTags removes all HTML tags and decodes common entities.
func stripHTMLTags(s string) string {
	var b strings.Builder
	inTag := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '<':
			inTag = true
		case ch == '>':
			inTag = false
		case !inTag:
			b.WriteByte(ch)
		}
	}
	out := b.String()
	out = strings.ReplaceAll(out, "&amp;", "&")
	out = strings.ReplaceAll(out, "&lt;", "<")
	out = strings.ReplaceAll(out, "&gt;", ">")
	out = strings.ReplaceAll(out, "&quot;", `"`)
	out = strings.ReplaceAll(out, "&#39;", "'")
	out = strings.ReplaceAll(out, "&apos;", "'")
	out = strings.ReplaceAll(out, "&mdash;", "-")
	out = strings.ReplaceAll(out, "&ndash;", "-")
	return strings.TrimSpace(out)
}

// cleanText collapses whitespace.
func cleanText(s string) string {
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

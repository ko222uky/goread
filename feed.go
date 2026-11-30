package main

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
)

type Feed struct {
	URL      string
	Title    string
	Articles []Article
}

type Article struct {
	Title     string
	Link      string
	Content   string
	Published string
	GUID      string
	Read      bool
}

// userAgent identifies goread to feed servers. Some hosts (notably Reddit)
// throttle generic library user agents such as gofeed's default "Gofeed/1.0"
// and answer with 429 Too Many Requests.
const userAgent = "goread/0.1 (terminal RSS reader)"

const (
	maxRetries    = 2
	maxRetryDelay = 30 * time.Second
)

// httpClient is shared by all fetches so connections are reused, and has a
// timeout so one slow server can't stall a refresh forever.
var httpClient = &http.Client{Timeout: 20 * time.Second}

func fetchFeed(url string) (*Feed, error) {
	parsed, err := fetchParsed(url)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}

	f := &Feed{
		URL:   url,
		Title: parsed.Title,
	}

	for _, item := range parsed.Items {
		content := item.Content
		if content == "" {
			content = item.Description
		}
		content = cleanHTML(content)

		pub := time.Now().Format("Jan 2, 2006")
		if item.PublishedParsed != nil {
			pub = item.PublishedParsed.Format("Jan 2, 2006")
		} else if item.UpdatedParsed != nil {
			pub = item.UpdatedParsed.Format("Jan 2, 2006")
		}

		guid := item.GUID
		if guid == "" {
			guid = item.Link
		}

		f.Articles = append(f.Articles, Article{
			Title:     strings.TrimSpace(item.Title),
			Link:      item.Link,
			Content:   content,
			Published: pub,
			GUID:      guid,
		})
	}

	return f, nil
}

// fetchParsed downloads and parses a feed, honouring Retry-After on
// 429/503 responses for a small number of attempts.
func fetchParsed(url string) (*gofeed.Feed, error) {
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml;q=0.9, */*;q=0.8")

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			resp.Body.Close()
			delay, ok := retryDelay(resp.Header.Get("Retry-After"), attempt)
			if attempt >= maxRetries || !ok {
				return nil, fmt.Errorf("%s (server is rate limiting; try again later)", resp.Status)
			}
			time.Sleep(delay)
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return nil, fmt.Errorf("http error: %s", resp.Status)
		}

		parsed, err := gofeed.NewParser().Parse(resp.Body)
		resp.Body.Close()
		return parsed, err
	}
}

// retryDelay returns how long to wait before retrying. It uses the server's
// Retry-After header when present (seconds or HTTP date), otherwise an
// exponential backoff of 2s, 4s, ... It reports false if the server asks for
// a longer wait than we're willing to block a refresh for.
func retryDelay(header string, attempt int) (time.Duration, bool) {
	d := time.Duration(2<<attempt) * time.Second
	if header != "" {
		if secs, err := strconv.Atoi(strings.TrimSpace(header)); err == nil {
			d = time.Duration(secs) * time.Second
		} else if t, err := http.ParseTime(header); err == nil {
			d = time.Until(t)
		}
	}
	if d < 0 {
		d = 0
	}
	return d, d <= maxRetryDelay
}

var (
	blockTagRe = regexp.MustCompile(`(?i)<(br|p|div|h[1-6]|li|tr|blockquote)[^>]*>`)
	htmlTagRe  = regexp.MustCompile(`<[^>]+>`)
)

func cleanHTML(s string) string {
	s = blockTagRe.ReplaceAllString(s, "\n")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			lines = append(lines, t)
		}
	}
	return strings.Join(lines, "\n")
}

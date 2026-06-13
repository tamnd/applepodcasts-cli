// Package applepodcasts is the library behind the pod command: the HTTP client,
// request shaping, and the typed data models for the iTunes Search API.
//
// The iTunes Search API is fully public, requires no authentication, and
// supports podcast and episode discovery. The Client paces requests and retries
// transient failures so busy sessions stay polite.
package applepodcasts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultBaseURL = "https://itunes.apple.com"

// DefaultUserAgent identifies the client to the iTunes API.
const DefaultUserAgent = "pod/dev (+https://github.com/tamnd/applepodcasts-cli)"

// ErrNotFound is returned when the API returns resultCount=0 for a lookup.
var ErrNotFound = errors.New("not found")

// Config holds constructor parameters for Client.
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
		BaseURL:   defaultBaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      100 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to the iTunes Search API.
type Client struct {
	httpClient *http.Client
	userAgent  string
	baseURL    string
	rate       time.Duration
	retries    int
	mu         sync.Mutex
	last       time.Time
}

// NewClient returns a Client configured by cfg.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	return &Client{
		httpClient: &http.Client{Timeout: cfg.Timeout},
		userAgent:  cfg.UserAgent,
		baseURL:    strings.TrimRight(cfg.BaseURL, "/"),
		rate:       cfg.Rate,
		retries:    cfg.Retries,
	}
}

// SearchPodcasts returns podcasts matching query, up to limit results.
// country is a two-letter ISO code; empty string defaults to "us".
func (c *Client) SearchPodcasts(ctx context.Context, query string, limit int, country string) ([]Podcast, error) {
	if limit <= 0 {
		limit = 20
	}
	if country == "" {
		country = "us"
	}
	params := url.Values{}
	params.Set("term", query)
	params.Set("media", "podcast")
	params.Set("entity", "podcast")
	params.Set("limit", strconv.Itoa(limit))
	params.Set("country", country)

	var resp itunesResp
	if err := c.getJSON(ctx, c.baseURL+"/search?"+params.Encode(), &resp); err != nil {
		return nil, err
	}
	out := make([]Podcast, 0, len(resp.Results))
	for i, r := range resp.Results {
		out = append(out, wirePodcastToRecord(r, i+1))
	}
	return out, nil
}

// SearchEpisodes returns episodes matching query, up to limit results.
func (c *Client) SearchEpisodes(ctx context.Context, query string, limit int) ([]Episode, error) {
	if limit <= 0 {
		limit = 20
	}
	params := url.Values{}
	params.Set("term", query)
	params.Set("media", "podcast")
	params.Set("entity", "podcastEpisode")
	params.Set("limit", strconv.Itoa(limit))

	var resp itunesResp
	if err := c.getJSON(ctx, c.baseURL+"/search?"+params.Encode(), &resp); err != nil {
		return nil, err
	}
	out := make([]Episode, 0, len(resp.Results))
	for i, r := range resp.Results {
		out = append(out, wireEpisodeToRecord(r, i+1))
	}
	return out, nil
}

// LookupPodcast returns the podcast with the given Apple Podcasts ID.
// Returns ErrNotFound when resultCount is 0.
func (c *Client) LookupPodcast(ctx context.Context, id int64) (Podcast, error) {
	params := url.Values{}
	params.Set("id", strconv.FormatInt(id, 10))
	params.Set("entity", "podcast")

	var resp itunesResp
	if err := c.getJSON(ctx, c.baseURL+"/lookup?"+params.Encode(), &resp); err != nil {
		return Podcast{}, err
	}
	if resp.ResultCount == 0 || len(resp.Results) == 0 {
		return Podcast{}, ErrNotFound
	}
	return wirePodcastToRecord(resp.Results[0], 1), nil
}

// Episodes returns recent episodes for the podcast with the given ID.
// The podcast metadata result is excluded; only episodes are returned.
func (c *Client) Episodes(ctx context.Context, podcastID int64, limit int) ([]Episode, error) {
	if limit <= 0 {
		limit = 20
	}
	params := url.Values{}
	params.Set("id", strconv.FormatInt(podcastID, 10))
	params.Set("entity", "podcastEpisode")
	params.Set("limit", strconv.Itoa(limit+1)) // +1 because the podcast itself is included

	var resp itunesResp
	if err := c.getJSON(ctx, c.baseURL+"/lookup?"+params.Encode(), &resp); err != nil {
		return nil, err
	}
	out := make([]Episode, 0, len(resp.Results))
	rank := 1
	for _, r := range resp.Results {
		if r.WrapperType == "podcastEpisode" || r.Kind == "podcast-episode" {
			out = append(out, wireEpisodeToRecord(r, rank))
			rank++
		}
	}
	return out, nil
}

// ─── HTTP helpers ─────────────────────────────────────────────────────────────

func (c *Client) getJSON(ctx context.Context, rawURL string, v any) error {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return nil
}

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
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
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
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
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rate <= 0 {
		return
	}
	if wait := c.rate - time.Since(c.last); wait > 0 {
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

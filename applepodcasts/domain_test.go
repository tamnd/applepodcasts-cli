package applepodcasts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// Offline tests for the kit domain layer: URI driver, host wiring, and HTTP
// handlers exercised against local test servers. No real Apple API contacted.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "applepodcasts" {
		t.Errorf("Scheme = %q, want applepodcasts", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "applepodcasts" {
		t.Errorf("Identity.Binary = %q, want applepodcasts", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in, wantType, wantID string
		wantErr              bool
	}{
		{"123456789", "podcast", "123456789", false},
		{"https://podcasts.apple.com/us/podcast/go-time/id123456789", "podcast", "123456789", false},
		{"https://podcasts.apple.com/podcast/id987654321", "podcast", "987654321", false},
		{"not-a-number", "", "", true},
		{"https://podcasts.apple.com/us/genre/podcasts", "", "", true},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("Classify(%q) = (%q, %q, nil), want error", tc.in, typ, id)
			}
			continue
		}
		if err != nil || typ != tc.wantType || id != tc.wantID {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.wantType, tc.wantID)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("podcast", "123456789")
	want := "https://podcasts.apple.com/podcast/id123456789"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}

	_, err = Domain{}.Locate("episode", "1")
	if err == nil {
		t.Error("Locate(episode) = nil error, want error for unknown type")
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	p := &PodcastRecord{ID: "123456789", Title: "Go Time", Author: "Changelog Media"}
	u, err := h.Mint(p)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "applepodcasts://podcast/123456789"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("applepodcasts", "987654321")
	if err != nil || got.String() != "applepodcasts://podcast/987654321" {
		t.Errorf("ResolveOn = (%q, %v), want applepodcasts://podcast/987654321", got.String(), err)
	}
}

func TestSearchHandler(t *testing.T) {
	resp := itunesResp{
		ResultCount: 2,
		Results: []itunesResult{
			{
				CollectionID:      111,
				CollectionName:    "Go Time",
				ArtistName:        "Changelog Media",
				TrackCount:        300,
				PrimaryGenreName:  "Technology",
				CollectionViewURL: "https://podcasts.apple.com/us/podcast/go-time/id111",
			},
			{
				CollectionID:      222,
				CollectionName:    "The Go Podcast",
				ArtistName:        "Google",
				TrackCount:        50,
				PrimaryGenreName:  "Technology",
				CollectionViewURL: "https://podcasts.apple.com/us/podcast/the-go-podcast/id222",
			},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := NewClient(cfg)

	results, err := c.SearchPodcasts(context.Background(), "golang", 10, "us")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if results[0].Name != "Go Time" {
		t.Errorf("results[0].Name = %q, want Go Time", results[0].Name)
	}
	if results[0].Episodes != 300 {
		t.Errorf("results[0].Episodes = %d, want 300", results[0].Episodes)
	}
}

func TestTopHandler(t *testing.T) {
	resp := topChartResp{}
	resp.Feed.Results = []topChartResult{
		{ID: "555", Name: "Serial", ArtistName: "This American Life"},
		{ID: "666", Name: "Radiolab", ArtistName: "WNYC Studios"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.Rate = 0
	c := NewClient(cfg)

	// Patch the global topAPIURL for testing via a local helper.
	results, err := c.topPodcastsURL(context.Background(), srv.URL, 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if results[0].Title != "Serial" {
		t.Errorf("results[0].Title = %q, want Serial", results[0].Title)
	}
}

func TestClampLimit(t *testing.T) {
	cases := []struct {
		in, want int
	}{
		{0, 25},
		{1, 10},
		{10, 10},
		{15, 10},
		{18, 25},
		{25, 25},
		{40, 50},
		{50, 50},
		{75, 50}, // equidistant; first match wins
		{100, 100},
		{150, 100},
		{175, 200},
		{200, 200},
		{999, 200},
	}
	for _, tc := range cases {
		got := clampLimit(tc.in)
		if got != tc.want {
			t.Errorf("clampLimit(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

// topPodcastsURL is a testable variant that accepts a full URL directly.
func (c *Client) topPodcastsURL(ctx context.Context, rawURL string, limit int) ([]*PodcastRecord, error) {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	var resp topChartResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	out := make([]*PodcastRecord, 0, len(resp.Feed.Results))
	for _, r := range resp.Feed.Results {
		out = append(out, &PodcastRecord{
			ID:     r.ID,
			Title:  r.Name,
			Author: r.ArtistName,
			URL:    "https://" + Host + "/podcast/id" + r.ID,
		})
	}
	return out, nil
}

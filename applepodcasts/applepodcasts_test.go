package applepodcasts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(ts *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return NewClient(cfg)
}

func TestGetUserAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte(`{"resultCount":0,"results":[]}`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, _ = c.SearchPodcasts(context.Background(), "test", 1, "us")
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"resultCount":0,"results":[]}`))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClient(cfg)

	start := time.Now()
	_, err := c.SearchPodcasts(context.Background(), "test", 1, "us")
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestSearchPodcasts(t *testing.T) {
	body := `{
		"resultCount": 1,
		"results": [{
			"wrapperType": "collection",
			"kind": "podcast",
			"collectionId": 201671138,
			"trackId": 201671138,
			"artistName": "NPR",
			"collectionName": "Planet Money",
			"trackName": "Planet Money",
			"collectionViewUrl": "https://podcasts.apple.com/us/podcast/planet-money/id201671138",
			"trackCount": 1000,
			"primaryGenreName": "Business",
			"releaseDate": "2024-01-15T12:00:00Z",
			"country": "USA",
			"averageUserRating": 4.7,
			"userRatingCount": 50000
		}]
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	pods, err := c.SearchPodcasts(context.Background(), "economics", 5, "us")
	if err != nil {
		t.Fatal(err)
	}
	if len(pods) != 1 {
		t.Fatalf("got %d podcasts, want 1", len(pods))
	}
	p := pods[0]
	if p.ID != 201671138 {
		t.Errorf("ID = %d, want 201671138", p.ID)
	}
	if p.Name != "Planet Money" {
		t.Errorf("Name = %q, want %q", p.Name, "Planet Money")
	}
	if p.Artist != "NPR" {
		t.Errorf("Artist = %q, want %q", p.Artist, "NPR")
	}
	if p.Genre != "Business" {
		t.Errorf("Genre = %q, want %q", p.Genre, "Business")
	}
	if p.Episodes != 1000 {
		t.Errorf("Episodes = %d, want 1000", p.Episodes)
	}
	if p.Rating != 4.7 {
		t.Errorf("Rating = %v, want 4.7", p.Rating)
	}
	if p.Rank != 1 {
		t.Errorf("Rank = %d, want 1", p.Rank)
	}
}

func TestSearchEpisodes(t *testing.T) {
	body := `{
		"resultCount": 1,
		"results": [{
			"wrapperType": "podcastEpisode",
			"kind": "podcast-episode",
			"trackId": 1000649001001,
			"trackName": "The Economics of Everything",
			"collectionName": "Planet Money",
			"releaseDate": "2024-01-15T12:00:00Z",
			"trackTimeMillis": 3661000,
			"episodeUrl": "https://audio.example.com/ep1.mp3",
			"shortDescription": "Short desc"
		}]
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	eps, err := c.SearchEpisodes(context.Background(), "economics", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	ep := eps[0]
	if ep.Title != "The Economics of Everything" {
		t.Errorf("Title = %q", ep.Title)
	}
	if ep.Podcast != "Planet Money" {
		t.Errorf("Podcast = %q", ep.Podcast)
	}
	if ep.Date != "2024-01-15" {
		t.Errorf("Date = %q, want %q", ep.Date, "2024-01-15")
	}
	if ep.Duration != "1:01:01" {
		t.Errorf("Duration = %q, want %q", ep.Duration, "1:01:01")
	}
	if ep.URL != "https://audio.example.com/ep1.mp3" {
		t.Errorf("URL = %q", ep.URL)
	}
}

func TestLookupPodcast(t *testing.T) {
	body := `{
		"resultCount": 1,
		"results": [{
			"wrapperType": "collection",
			"kind": "podcast",
			"collectionId": 201671138,
			"artistName": "NPR",
			"collectionName": "Planet Money",
			"collectionViewUrl": "https://podcasts.apple.com/us/podcast/planet-money/id201671138",
			"trackCount": 1000,
			"primaryGenreName": "Business",
			"country": "USA",
			"averageUserRating": 4.7
		}]
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") != "201671138" {
			t.Errorf("unexpected id param: %q", r.URL.Query().Get("id"))
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	p, err := c.LookupPodcast(context.Background(), 201671138)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 201671138 {
		t.Errorf("ID = %d, want 201671138", p.ID)
	}
	if p.Name != "Planet Money" {
		t.Errorf("Name = %q", p.Name)
	}
}

func TestLookupPodcastNotFound(t *testing.T) {
	body := `{"resultCount":0,"results":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.LookupPodcast(context.Background(), 999999999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestEpisodes(t *testing.T) {
	body := `{
		"resultCount": 3,
		"results": [
			{
				"wrapperType": "collection",
				"kind": "podcast",
				"collectionId": 201671138,
				"collectionName": "Planet Money",
				"artistName": "NPR"
			},
			{
				"wrapperType": "podcastEpisode",
				"kind": "podcast-episode",
				"trackId": 1001,
				"trackName": "Episode One",
				"collectionName": "Planet Money",
				"releaseDate": "2024-01-15T12:00:00Z",
				"trackTimeMillis": 1800000,
				"episodeUrl": "https://audio.example.com/ep1.mp3"
			},
			{
				"wrapperType": "podcastEpisode",
				"kind": "podcast-episode",
				"trackId": 1002,
				"trackName": "Episode Two",
				"collectionName": "Planet Money",
				"releaseDate": "2024-01-08T12:00:00Z",
				"trackTimeMillis": 2400000,
				"episodeUrl": "https://audio.example.com/ep2.mp3"
			}
		]
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	eps, err := c.Episodes(context.Background(), 201671138, 5)
	if err != nil {
		t.Fatal(err)
	}
	// should skip the collection result and return only episodes
	if len(eps) != 2 {
		t.Fatalf("got %d episodes, want 2", len(eps))
	}
	if eps[0].Title != "Episode One" {
		t.Errorf("eps[0].Title = %q, want %q", eps[0].Title, "Episode One")
	}
	if eps[0].Duration != "30:00" {
		t.Errorf("eps[0].Duration = %q, want %q", eps[0].Duration, "30:00")
	}
	if eps[1].Title != "Episode Two" {
		t.Errorf("eps[1].Title = %q, want %q", eps[1].Title, "Episode Two")
	}
	if eps[0].Rank != 1 || eps[1].Rank != 2 {
		t.Errorf("ranks: %d, %d; want 1, 2", eps[0].Rank, eps[1].Rank)
	}
}

func TestTopGenres(t *testing.T) {
	genres := TopGenres()
	if len(genres) != 9 {
		t.Fatalf("got %d genres, want 9", len(genres))
	}
	if genres[0].Name != "Society & Culture" {
		t.Errorf("genres[0].Name = %q", genres[0].Name)
	}
	if genres[0].Rank != 1 {
		t.Errorf("genres[0].Rank = %d, want 1", genres[0].Rank)
	}
	for _, g := range genres {
		if g.URL == "" {
			t.Errorf("genre %q has empty URL", g.Name)
		}
	}
}

func TestMillisToDuration(t *testing.T) {
	cases := []struct {
		ms   int64
		want string
	}{
		{0, "0:00"},
		{59000, "0:59"},
		{60000, "1:00"},
		{3599000, "59:59"},
		{3600000, "1:00:00"},
		{3661000, "1:01:01"},
		{7261000, "2:01:01"},
	}
	for _, tc := range cases {
		got := millisToDuration(tc.ms)
		if got != tc.want {
			t.Errorf("millisToDuration(%d) = %q, want %q", tc.ms, got, tc.want)
		}
	}
}

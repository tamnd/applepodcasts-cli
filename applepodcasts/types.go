package applepodcasts

import "fmt"

// Podcast is the record emitted for podcast search and lookup results.
type Podcast struct {
	Rank     int     `json:"rank"`
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Artist   string  `json:"artist"`
	Genre    string  `json:"genre"`
	Episodes int     `json:"episodes"`
	Rating   float64 `json:"rating"`
	Country  string  `json:"country"`
	URL      string  `json:"url"`
}

// Episode is the record emitted for episode search and listing results.
type Episode struct {
	Rank     int    `json:"rank"`
	Title    string `json:"title"`
	Podcast  string `json:"podcast"`
	Date     string `json:"date"`
	Duration string `json:"duration"`
	URL      string `json:"url"`
}

// Genre is the record emitted by the top command.
type Genre struct {
	Rank int    `json:"rank"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// ─── wire types ──────────────────────────────────────────────────────────────

type itunesResp struct {
	ResultCount int            `json:"resultCount"`
	Results     []itunesResult `json:"results"`
}

type itunesResult struct {
	WrapperType       string  `json:"wrapperType"`
	Kind              string  `json:"kind"`
	CollectionID      int64   `json:"collectionId"`
	TrackID           int64   `json:"trackId"`
	ArtistName        string  `json:"artistName"`
	CollectionName    string  `json:"collectionName"`
	TrackName         string  `json:"trackName"`
	CollectionViewURL string  `json:"collectionViewUrl"`
	EpisodeURL        string  `json:"episodeUrl"`
	TrackCount        int     `json:"trackCount"`
	PrimaryGenreName  string  `json:"primaryGenreName"`
	ReleaseDate       string  `json:"releaseDate"`
	Country           string  `json:"country"`
	AverageUserRating float64 `json:"averageUserRating"`
	UserRatingCount   int     `json:"userRatingCount"`
	TrackTimeMillis   int64   `json:"trackTimeMillis"`
	ShortDescription  string  `json:"shortDescription"`
	Description       string  `json:"description"`
}

// ─── converters ──────────────────────────────────────────────────────────────

func wirePodcastToRecord(r itunesResult, rank int) Podcast {
	id := r.CollectionID
	if id == 0 {
		id = r.TrackID
	}
	name := r.CollectionName
	if name == "" {
		name = r.TrackName
	}
	return Podcast{
		Rank:     rank,
		ID:       id,
		Name:     name,
		Artist:   r.ArtistName,
		Genre:    r.PrimaryGenreName,
		Episodes: r.TrackCount,
		Rating:   r.AverageUserRating,
		Country:  r.Country,
		URL:      r.CollectionViewURL,
	}
}

func wireEpisodeToRecord(r itunesResult, rank int) Episode {
	return Episode{
		Rank:     rank,
		Title:    r.TrackName,
		Podcast:  r.CollectionName,
		Date:     isoDate(r.ReleaseDate),
		Duration: millisToDuration(r.TrackTimeMillis),
		URL:      r.EpisodeURL,
	}
}

// millisToDuration converts trackTimeMillis to "H:MM:SS" or "M:SS".
func millisToDuration(ms int64) string {
	if ms <= 0 {
		return "0:00"
	}
	total := ms / 1000
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// isoDate slices an ISO 8601 timestamp to its date part "2006-01-02".
func isoDate(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

// ─── top genres ──────────────────────────────────────────────────────────────

type genreEntry struct {
	name string
	id   int
}

var topGenreList = []genreEntry{
	{"Society & Culture", 1324},
	{"Comedy", 1303},
	{"News", 1489},
	{"True Crime", 1488},
	{"Sports", 1545},
	{"Music", 1310},
	{"Business", 1321},
	{"Technology", 1318},
	{"Health & Fitness", 1307},
}

// TopGenres returns the hardcoded list of top podcast genre categories.
func TopGenres() []Genre {
	out := make([]Genre, len(topGenreList))
	for i, g := range topGenreList {
		out[i] = Genre{
			Rank: i + 1,
			Name: g.name,
			URL:  fmt.Sprintf("https://podcasts.apple.com/us/genre/podcasts/id%d", g.id),
		}
	}
	return out
}

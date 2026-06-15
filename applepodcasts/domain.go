package applepodcasts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// Host is the primary Apple Podcasts site hostname.
const Host = "podcasts.apple.com"

// topAPIURL is the base for the Apple Marketing Tools RSS API.
const topAPIURL = "https://rss.applemarketingtools.com/api/v2"

// validTopLimits are the only allowed limit values for the top chart API.
var validTopLimits = []int{10, 25, 50, 100, 200}

// PodcastRecord is the kit-compatible record type for a podcast. It uses a
// string ID (converted from the iTunes int64 collectionId) so the kit URI
// driver can mint and resolve applepodcasts://podcast/<id> URIs.
type PodcastRecord struct {
	ID       string `json:"id"       kit:"id"  table:"id"`
	Title    string `json:"title"              table:"title"`
	Author   string `json:"author"             table:"author"`
	Genre    string `json:"genre"              table:"genre"`
	Episodes int    `json:"episodes"           table:"episodes"`
	URL      string `json:"url"                table:"url,url"`
}

// domain.go exposes applepodcasts as a kit Domain: a driver that a multi-domain
// host enables with a single blank import,
//
//	import _ "github.com/tamnd/applepodcasts-cli/applepodcasts"
//
// The init below registers it; the host then dereferences applepodcasts://
// URIs by routing to the operations Register installs. The same Domain also
// builds the standalone applepodcasts binary, so the binary and a host share
// one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the applepodcasts kit driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "applepodcasts",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "applepodcasts",
			Short:  "A command line for Apple Podcasts.",
			Long: `A command line for Apple Podcasts.

applepodcasts reads public Apple Podcasts data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools. No API
key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/applepodcasts-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newKitClient)

	// podcast: fetch a single podcast by iTunes ID (resolver).
	kit.Handle(app, kit.OpMeta{
		Name:     "podcast",
		Group:    "read",
		Single:   true,
		URIType:  "podcast",
		Resolver: true,
		Summary:  "Fetch a podcast by iTunes ID",
		Args:     []kit.Arg{{Name: "id", Help: "iTunes podcast ID"}},
	}, getPodcast)

	// search: query the iTunes Search API for podcasts.
	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "read",
		List:    true,
		Summary: "Search Apple Podcasts by keyword",
		Args:    []kit.Arg{{Name: "query", Help: "search query"}},
	}, searchPodcasts)

	// top: fetch the top podcasts chart via Apple Marketing Tools RSS.
	kit.Handle(app, kit.OpMeta{
		Name:    "top",
		Group:   "read",
		List:    true,
		Summary: "Top podcasts chart",
	}, topPodcasts)
}

// newKitClient wraps the existing Client constructor for kit.
func newKitClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- input structs ---

type getIn struct {
	ID     string  `kit:"arg"    help:"iTunes podcast ID"`
	Client *Client `kit:"inject"`
}

type searchIn struct {
	Query   string  `kit:"arg"          help:"search query"`
	Limit   int     `kit:"flag,inherit" help:"max results (default 20)"`
	Country string  `kit:"flag"         help:"country code (default us)"`
	Client  *Client `kit:"inject"`
}

type topIn struct {
	Country string  `kit:"flag"         help:"country code (default us)"`
	Limit   int     `kit:"flag,inherit" help:"chart size: 10, 25, 50, 100 or 200 (default 25)"`
	Client  *Client `kit:"inject"`
}

// --- handlers ---

func getPodcast(ctx context.Context, in getIn, emit func(*PodcastRecord) error) error {
	if in.ID == "" {
		return errs.Usage("podcast requires an ID argument")
	}
	id, err := strconv.ParseInt(in.ID, 10, 64)
	if err != nil {
		return errs.Usage("podcast ID must be a number, got %q", in.ID)
	}
	p, err := in.Client.LookupPodcast(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return errs.NotFound("podcast %s not found", in.ID)
		}
		return err
	}
	return emit(podcastToRecord(p))
}

func searchPodcasts(ctx context.Context, in searchIn, emit func(*PodcastRecord) error) error {
	if in.Query == "" {
		return errs.Usage("search requires a query argument")
	}
	results, err := in.Client.SearchPodcasts(ctx, in.Query, in.Limit, in.Country)
	if err != nil {
		return err
	}
	for i := range results {
		if err := emit(podcastToRecord(results[i])); err != nil {
			return err
		}
	}
	return nil
}

func topPodcasts(ctx context.Context, in topIn, emit func(*PodcastRecord) error) error {
	country := in.Country
	if country == "" {
		country = "us"
	}
	results, err := in.Client.TopPodcasts(ctx, country, in.Limit)
	if err != nil {
		return err
	}
	for _, p := range results {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

// --- kit Resolver interface ---

// Classify turns a podcasts.apple.com URL or a bare numeric ID into (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	id = podcastIDFromInput(input)
	if id == "" {
		return "", "", errs.Usage("unrecognized Apple Podcasts reference: %q", input)
	}
	return "podcast", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "podcast" {
		return "", errs.Usage("applepodcasts has no resource type %q", uriType)
	}
	return fmt.Sprintf("https://%s/podcast/id%s", Host, id), nil
}

// --- top chart helpers ---

// topChartResp is the Apple Marketing Tools RSS API response shape.
type topChartResp struct {
	Feed struct {
		Results []topChartResult `json:"results"`
	} `json:"feed"`
}

type topChartResult struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ArtistName string `json:"artistName"`
}

// TopPodcasts fetches the top podcasts chart for country via the Apple
// Marketing Tools RSS API. limit is clamped to the nearest valid value:
// 10, 25, 50, 100, 200.
func (c *Client) TopPodcasts(ctx context.Context, country string, limit int) ([]*PodcastRecord, error) {
	if country == "" {
		country = "us"
	}
	limit = clampLimit(limit)
	rawURL := fmt.Sprintf("%s/%s/podcasts/top/%d/podcasts.json", topAPIURL, country, limit)

	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, fmt.Errorf("top %s: %w", country, err)
	}

	var resp topChartResp
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("top decode: %w", err)
	}

	out := make([]*PodcastRecord, 0, len(resp.Feed.Results))
	for _, r := range resp.Feed.Results {
		out = append(out, &PodcastRecord{
			ID:     r.ID,
			Title:  r.Name,
			Author: r.ArtistName,
			URL:    fmt.Sprintf("https://%s/podcast/id%s", Host, r.ID),
		})
	}
	return out, nil
}

// --- internal helpers ---

func podcastToRecord(p Podcast) *PodcastRecord {
	return &PodcastRecord{
		ID:       strconv.FormatInt(p.ID, 10),
		Title:    p.Name,
		Author:   p.Artist,
		Genre:    p.Genre,
		Episodes: p.Episodes,
		URL:      p.URL,
	}
}

// podcastIDFromInput extracts the numeric podcast ID from an Apple Podcasts
// URL (e.g. https://podcasts.apple.com/us/podcast/foo/id123456) or returns
// the input trimmed if it looks like a bare numeric ID.
func podcastIDFromInput(input string) string {
	input = strings.TrimSpace(input)
	if u, err := url.Parse(input); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		// path segment like "/us/podcast/name/id123456"
		parts := strings.Split(u.Path, "/")
		for _, p := range parts {
			if strings.HasPrefix(p, "id") {
				candidate := strings.TrimPrefix(p, "id")
				if _, err := strconv.ParseInt(candidate, 10, 64); err == nil {
					return candidate
				}
			}
		}
		return ""
	}
	// Bare numeric ID.
	trimmed := strings.Trim(input, "/")
	if _, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return trimmed
	}
	return ""
}

// clampLimit returns the nearest valid top chart limit value.
func clampLimit(n int) int {
	if n <= 0 {
		return 25
	}
	best := validTopLimits[0]
	for _, v := range validTopLimits {
		if abs(v-n) < abs(best-n) {
			best = v
		}
	}
	return best
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}


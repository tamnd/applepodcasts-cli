package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) searchCmd() *cobra.Command {
	var country string
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search for podcasts",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n := a.effectiveLimit(20)
			a.progressf("searching podcasts for %q...", args[0])
			pods, err := a.client.SearchPodcasts(cmd.Context(), args[0], n, country)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(pods, len(pods))
		},
	}
	cmd.Flags().StringVar(&country, "country", "us", "ISO-3166 two-letter country code")
	return cmd
}

func (a *App) episodeSearchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "episode-search <query>",
		Short: "Search for podcast episodes",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n := a.effectiveLimit(20)
			a.progressf("searching episodes for %q...", args[0])
			eps, err := a.client.SearchEpisodes(cmd.Context(), args[0], n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(eps, len(eps))
		},
	}
	return cmd
}

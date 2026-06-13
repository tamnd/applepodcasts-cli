package cli

import (
	"github.com/spf13/cobra"
	"github.com/tamnd/applepodcasts-cli/applepodcasts"
)

func (a *App) topCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "top",
		Short: "List top podcast genre categories",
		RunE: func(cmd *cobra.Command, _ []string) error {
			genres := applepodcasts.TopGenres()
			return a.renderOrEmpty(genres, len(genres))
		},
	}
	return cmd
}

package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

func (a *App) episodesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "episodes <podcast-id>",
		Short: "List recent episodes for a podcast",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return codeError(exitUsage, fmt.Errorf("invalid podcast ID %q: %w", args[0], err))
			}
			n := a.effectiveLimit(20)
			a.progressf("fetching episodes for podcast %d...", id)
			eps, err := a.client.Episodes(cmd.Context(), id, n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(eps, len(eps))
		},
	}
	return cmd
}

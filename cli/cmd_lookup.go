package cli

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

func (a *App) lookupCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lookup <podcast-id>",
		Short: "Show details for a single podcast",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(args[0], 10, 64)
			if err != nil {
				return codeError(exitUsage, fmt.Errorf("invalid podcast ID %q: %w", args[0], err))
			}
			a.progressf("looking up podcast %d...", id)
			p, err := a.client.LookupPodcast(cmd.Context(), id)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.render([]any{p})
		},
	}
	return cmd
}

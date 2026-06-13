package cli

import (
	"errors"

	"github.com/tamnd/applepodcasts-cli/applepodcasts"
)

func isNotFound(err error) bool {
	return errors.Is(err, applepodcasts.ErrNotFound)
}

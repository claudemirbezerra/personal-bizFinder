package cmd

import (
	"fmt"
	"log/slog"

	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/claudemirbezera/business-bizfinder/internal/search"
	"github.com/spf13/cobra"
)

var reindexSearchCmd = &cobra.Command{
	Use:   "reindex-search",
	Short: "Rebuild the businesses search index from the catalog",
	Long: `Delete the businesses index if it exists, recreate it from the versioned
template, and bulk load every business.businesses row. _id is the decimal
business id. Search keeps answering from the catalog while the index is missing.`,
	RunE: reindexSearchExecute,
}

func init() {
	rootCmd.AddCommand(reindexSearchCmd)
}

func reindexSearchExecute(cmd *cobra.Command, args []string) error {
	configureLogger()

	if err := postgres.Setup(); err != nil {
		return err
	}

	n, err := search.Reindex(cmd.Context(), postgres.NewBusinessRepository())
	if err != nil {
		return err
	}

	slog.Info("search reindex complete", "businesses", n)
	fmt.Printf("reindexed %d businesses\n", n)
	return nil
}

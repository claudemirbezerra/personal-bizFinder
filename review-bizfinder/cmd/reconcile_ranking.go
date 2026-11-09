package cmd

import (
	"fmt"
	"log/slog"

	"github.com/claudemirbezera/review-bizfinder/internal/ranking"
	"github.com/claudemirbezera/review-bizfinder/internal/repository/postgres"
	"github.com/spf13/cobra"
)

var reconcileRankingCmd = &cobra.Command{
	Use:   "reconcile-ranking",
	Short: "Recompute business ranking aggregates from reviews",
	Long: `Recompute avg_rating, review_count, and ranking_score for every row in
business.businesses from review.reviews. Idempotent; use to repair drift.`,
	RunE: reconcileRankingExecute,
}

func init() {
	rootCmd.AddCommand(reconcileRankingCmd)
}

func reconcileRankingExecute(cmd *cobra.Command, args []string) error {
	configureLogger()

	if err := postgres.Setup(); err != nil {
		return err
	}

	n, err := ranking.NewService(nil).ReconcileAll(cmd.Context())
	if err != nil {
		return err
	}

	slog.Info("ranking reconcile complete", "businesses", n)
	fmt.Printf("reconciled %d businesses\n", n)
	return nil
}

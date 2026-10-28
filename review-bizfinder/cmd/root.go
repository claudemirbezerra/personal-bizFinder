package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "review-bizfinder",
	Short: "Review Bizfinder stores and lists reviews for a business.",
	Long:  `Review Bizfinder stores and lists reviews for a business. Author identity on writes comes from the trusted X-User-Id header.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

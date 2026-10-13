package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "business-bizfinder",
	Short: "Business Bizfinder is a service that provides business information and reviews.",
	Long:  `Business Bizfinder is a service that provides business information and reviews. It allows users to search for businesses, read reviews, and get detailed information about each business.`,
}

func init() {}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

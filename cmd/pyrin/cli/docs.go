package cli

import (
	"log"

	"github.com/spf13/cobra"
)

var docsCmd = &cobra.Command{
	Use:   "docs <APISpec_FILE>",
	Short: "Generate a markdown endpoint inventory",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		output, _ := cmd.Flags().GetString("output")

		apiSpec, _, err := readAPISpec(args[0])
		if err != nil {
			log.Fatalf("failed to retrieve API spec: %v", err)
		}
		if err := apiSpec.SaveMarkdownInventory(output); err != nil {
			log.Fatalf("failed to write endpoint inventory: %v", err)
		}
	},
}

func init() {
	docsCmd.Flags().StringP(
		"output",
		"o",
		"./API_ENDPOINTS.md",
		"Output file",
	)
	rootCmd.AddCommand(docsCmd)
}

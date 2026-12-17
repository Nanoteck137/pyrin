package cli

import (
	"log"

	"github.com/spf13/cobra"
)

var openapiCmd = &cobra.Command{
	Use:   "openapi <APISpec_FILE>",
	Short: "Convert an API spec to OpenAPI 3.1 JSON",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		input := args[0]
		output, _ := cmd.Flags().GetString("output")
		title, _ := cmd.Flags().GetString("title")
		version, _ := cmd.Flags().GetString("version")

		apiSpec, _, err := readAPISpec(input)
		if err != nil {
			log.Fatalf("failed to retrieve API spec: %v", err)
		}

		if err := apiSpec.SaveOpenAPI(output, title, version); err != nil {
			log.Fatalf("failed to write OpenAPI spec: %v", err)
		}
	},
}

func init() {
	openapiCmd.Flags().StringP("output", "o", "./openapi.json", "Output file")
	openapiCmd.Flags().String("title", "Pyrin API", "OpenAPI info title")
	openapiCmd.Flags().String("version", "1.0.0", "OpenAPI info version")
	rootCmd.AddCommand(openapiCmd)
}

package cli

import (
	"fmt"
	"log"

	"github.com/spf13/cobra"
)

var validateCmd = &cobra.Command{
	Use:   "validate <APISpec_FILE>",
	Short: "Validate an API spec file",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		apiSpec, _, err := readAPISpec(args[0])
		if err != nil {
			log.Fatalf("failed to retrieve API spec: %v", err)
		}
		if err := apiSpec.Validate(); err != nil {
			log.Fatalf("invalid API spec: %v", err)
		}
		fmt.Println("API spec is valid")
	},
}

func init() {
	rootCmd.AddCommand(validateCmd)
}

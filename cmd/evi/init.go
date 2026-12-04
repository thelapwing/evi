package main

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/thelapwing/evi/internal/evidock"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create an evidence.yaml template in the workspace",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := evidock.NewWorkspaceService().Init(workspaceDir); err != nil {
			return err
		}
		_, err := fmt.Fprintf(cmd.OutOrStdout(), "Created %s\n", filepath.Join(workspaceDir, "evidence.yaml"))
		return err
	},
}

func init() {
	rootCmd.AddCommand(initCmd)
}

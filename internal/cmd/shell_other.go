//go:build !windows

package cmd

import "github.com/spf13/cobra"

// newShellCmd returns nil: file-manager integration is Windows-only for now.
func newShellCmd() *cobra.Command { return nil }

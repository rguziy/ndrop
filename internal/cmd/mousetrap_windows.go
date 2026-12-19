//go:build windows

package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

// cobra refuses to run when the process was started by Explorer and prints
// "This is a command line tool. You need to open cmd.exe...". Send to and the
// folder-background menu start ndrop.exe exactly that way, so the check is
// switched off whenever arguments are present. A double click (no arguments)
// still gets the friendly hint.
func init() {
	if len(os.Args) > 1 {
		cobra.MousetrapHelpText = ""
	}
}

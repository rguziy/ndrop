package cmd

import (
	"bufio"
	"fmt"
	"os"

	"github.com/rguziy/ndrop/internal/config"
	"github.com/rguziy/ndrop/internal/version"
	"github.com/spf13/cobra"
)

// globalFlags are flags shared across all subcommands.
type globalFlags struct {
	ConfigPath     string
	ServerURL      string
	APIKey         string
	TimeoutSeconds int
	PauseOnError   bool
}

// loadConfig is a helper used by every subcommand to build a validated config.
func loadConfig(g *globalFlags) (config.ClientConfig, error) {
	cfg, err := config.LoadClient(g.ConfigPath, g.ServerURL, g.APIKey, g.TimeoutSeconds)
	if err != nil {
		return cfg, fmt.Errorf("load config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// NewRootCmd builds and returns the root cobra command.
func NewRootCmd() *cobra.Command {
	globals := &globalFlags{}

	root := &cobra.Command{
		Use:     "ndrop",
		Short:   "Transfer text, files, and folders between devices",
		Version: version.Version,
		Long: fmt.Sprintf(`ndrop %s

ndrop — a cross-platform data transfer utility.

Content is end-to-end encrypted: the server only stores ciphertext
derived from your API key.

Push supports:
  ndrop push "text"             inline text
  ndrop push ./file             file contents
  ndrop push ./folder           folder contents
  ndrop push a.txt ./dir b.pdf  several items as one bundle
  echo "text" | ndrop push      stdin
  ndrop push --clipboard        system clipboard text
  ndrop push -c "command"       command stdout

Pull supports:
  ndrop pull                    text to stdout; files/folders to default save dir
  ndrop pull --clipboard        text to system clipboard
  ndrop pull --save <dir>       save file/folder output to a directory
  ndrop pull --stdout           raw bytes to stdout

Configuration: ~/.config/ndrop/ndrop.toml
Environment:   NDROP_URL, NDROP_API_KEY, NDROP_TIMEOUT_SECONDS`, version.Version),
		SilenceUsage:  true,
		SilenceErrors: true,
		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
	}
	root.SetVersionTemplate("ndrop {{.Version}}\n")

	// Global persistent flags available to every subcommand.
	root.PersistentFlags().StringVar(
		&globals.ConfigPath, "config",
		config.DefaultConfigPath(),
		"path to config file",
	)
	root.PersistentFlags().StringVar(
		&globals.ServerURL, "server", "",
		"server URL (overrides config and NDROP_URL)",
	)
	root.PersistentFlags().StringVar(
		&globals.APIKey, "api-key", "",
		"API key (overrides config and NDROP_API_KEY)",
	)
	// Added global flag for explicit on-the-fly timeout adjustments
	root.PersistentFlags().IntVar(
		&globals.TimeoutSeconds, "timeout", 0,
		"client timeout in seconds (overrides config, env, and default 120s)",
	)

	// Used by file-manager integrations, where the console window would
	// otherwise close before the error can be read.
	root.PersistentFlags().BoolVar(
		&globals.PauseOnError, "pause-on-error", false,
		"on error, wait for Enter before exiting (for context-menu launches)",
	)

	root.AddCommand(
		newInitCmd(),
		newPushCmd(globals),
		newPullCmd(globals),
	)
	if shell := newShellCmd(); shell != nil {
		root.AddCommand(shell)
	}

	return root
}

// waitForEnter keeps the console window open until the user presses Enter.
func waitForEnter() {
	fmt.Fprint(os.Stderr, "\nPress Enter to close...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

// Execute runs the root command and exits on error.
func Execute() {
	root := NewRootCmd()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if pause, _ := root.PersistentFlags().GetBool("pause-on-error"); pause {
			waitForEnter()
		}
		os.Exit(1)
	}
}

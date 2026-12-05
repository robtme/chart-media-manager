package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newSettingsCMD() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Manage application settings",
	}

	cmd.AddCommand(newSettingsExportCMD())
	cmd.AddCommand(newSettingsImportCMD())
	cmd.AddCommand(newSettingsListCMD())
	cmd.AddCommand(newSettingsSetCMD())

	return cmd
}

func newSettingsExportCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "export [path]",
		Short: "Export settings to a JSON file",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			if err := lg.ExportSettings(cmd.Context(), args[0]); err != nil {
				fail(err, "Failed to export settings")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Settings exported to %s\n", args[0])
		}),
	}
}

func newSettingsImportCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "import [path]",
		Short: "Import settings from a JSON file",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			if err := lg.ImportSettings(cmd.Context(), args[0]); err != nil {
				fail(err, "Failed to import settings")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Settings imported from %s\n", args[0])
		}),
	}
}

func newSettingsListCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all settings (as accepted by settings set)",
		Args:  cobra.NoArgs,
		Run: withLogic(func(cmd *cobra.Command, _ []string) {
			settings, err := lg.GetSettings(cmd.Context())
			if err != nil {
				fail(err, "Failed to get settings")
			}

			// The admin token is a credential; it's never printed.
			settings.ServerToken = ""

			data, err := json.MarshalIndent(settings, "", "  ")
			if err != nil {
				fail(err, "Failed to encode settings")
			}

			fmt.Fprintln(cmd.OutOrStdout(), string(data))
		}),
	}
}

func newSettingsSetCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "set [key] [value]",
		Short: "Update a setting; non-string values are JSON (true, 300, '{\"rb3\": 5}')",
		Args:  cobra.ExactArgs(2), //nolint:mnd // Key and value.
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			if err := lg.SetSetting(cmd.Context(), args[0], args[1]); err != nil {
				fail(err, "Failed to update setting")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Setting '%s' updated.\n", args[0])
		}),
	}
}

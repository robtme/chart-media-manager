package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/spf13/cobra"
)

// findLibrary loads a library. A server library's settings there are refreshed first, since a CLI process
// starts with none and updating or describing the library needs them.
func findLibrary(ctx context.Context, id string) (*model.Library, error) {
	library, err := lg.FindLibraryByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("find library: %w", err)
	}

	if library.Type != model.LibraryServer {
		return library, nil
	}

	if err = lg.SyncServerLibraries(ctx, library.ServerID); err != nil {
		return nil, fmt.Errorf("refresh server libraries: %w", err)
	}

	if library, err = lg.FindLibraryByID(ctx, id); err != nil {
		return nil, fmt.Errorf("find library: %w", err)
	}

	return library, nil
}

func newLibraryCleanupCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "cleanup [libraryID...]",
		Short: "Clean up the given libraries together, or every library when none is given",
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), "Executing cleanup...")

			if err := lg.ExecuteCleanup(cmd.Context(), args, nil); err != nil {
				fail(err, "Failed to execute cleanup")
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Cleanup completed.")
		}),
	}
}

func newLibraryCMD() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "library",
		Short: "Manage libraries",
	}

	cmd.AddCommand(newLibraryCleanupCMD())
	cmd.AddCommand(newLibraryCreateCMD())
	cmd.AddCommand(newLibraryDeleteCMD())
	cmd.AddCommand(newLibraryDifficultiesCMD())
	cmd.AddCommand(newLibraryIndexCMD())
	cmd.AddCommand(newLibraryListCMD())
	cmd.AddCommand(newLibraryOrganizeCMD())
	cmd.AddCommand(newLibraryScanCMD())
	cmd.AddCommand(newLibraryShareCMD())
	cmd.AddCommand(newLibrarySyncCMD())
	cmd.AddCommand(newLibraryUpdateCMD())

	return cmd
}

func newLibraryCreateCMD() *cobra.Command {
	var libType, name, path, url string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new library",
		Run: withLogic(func(cmd *cobra.Command, _ []string) {
			lib := &model.Library{
				Name: name,
				Path: path,
				URL:  url,
				Type: model.LibraryType(libType),
			}

			if err := lg.CreateLibrary(cmd.Context(), lib); err != nil {
				fail(err, "Failed to create library")
			}

			// The app indexes new libraries in the background, which a one-shot command exits before.
			fmt.Fprintf(cmd.OutOrStdout(), "Library '%s' created with ID %s. Index it with: %s library index %s\n", name, lib.ID, cmd.Root().Name(), lib.ID)
		}),
	}

	cmd.Flags().StringVarP(&name, "name", "n", "", "Library name")
	cmd.Flags().StringVarP(&path, "path", "p", "", "Library path")
	cmd.Flags().StringVarP(&libType, "type", "t", "local", "Library type (local, remote)")
	cmd.Flags().StringVarP(&url, "url", "u", "", "Library URL (for remote libraries)")
	_ = cmd.MarkFlagRequired("name")

	return cmd
}

func newLibraryDeleteCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "delete [libraryID]",
		Short: "Delete a library",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			libraryID := args[0]
			if err := lg.DeleteLibrary(cmd.Context(), libraryID); err != nil {
				fail(err, "Failed to delete library")
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Library deletion completed.")
		}),
	}
}

func newLibraryDifficultiesCMD() *cobra.Command {
	var remove bool
	cmd := &cobra.Command{
		Use:   "difficulties [libraryID]",
		Short: "Generate the missing lower difficulties of a library's charts from Expert, or remove generated ones",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			libraryID := args[0]
			change, verb := lg.GenerateLibraryDifficulties, "Generating"

			if remove {
				change, verb = lg.RemoveLibraryGeneratedDifficulties, "Removing"
			}

			if err := change(cmd.Context(), libraryID, func(current int, total int, song string) {
				fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] %s: %s\n", current, total, verb, song)
			}); err != nil {
				fail(err, "Failed to update difficulties")
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Difficulties updated.")
		}),
	}

	cmd.Flags().BoolVar(&remove, "remove", false, "Remove the difficulties generated before instead")

	return cmd
}

func newLibraryIndexCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "index [libraryID]",
		Short: "Index a library",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			libraryID := args[0]
			fmt.Fprintf(cmd.OutOrStdout(), "Indexing library %s...\n", libraryID)

			if err := lg.IndexLibrary(cmd.Context(), libraryID); err != nil {
				fail(err, "Failed to index library")
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Library indexing completed.")
		}),
	}
}

func newLibraryListCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all libraries",
		Run: withLogic(func(cmd *cobra.Command, _ []string) {
			libs, err := lg.FindLibraries(cmd.Context())
			if err != nil {
				fail(err, "Failed to find libraries")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%-36s %-20s %s\n", "ID", "Name", "Path")

			for _, lib := range libs {
				fmt.Fprintf(cmd.OutOrStdout(), "%-36s %-20s %s\n", lib.ID, lib.Name, lib.Path)
			}
		}),
	}
}

func newLibraryOrganizeCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "organize [libraryID]",
		Short: "Organize a library",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			libraryID := args[0]
			if err := lg.OrganizeLibrary(cmd.Context(), libraryID); err != nil {
				fail(err, "Failed to organize library")
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Library organizing completed.")
		}),
	}
}

func newLibraryScanCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "scan [libraryID...]",
		Short: "List what a cleanup of the given libraries, or every library, would archive",
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), "Scanning...")

			results, err := lg.ScanLibrary(cmd.Context(), args, nil)
			if err != nil {
				fail(err, "Failed to scan library")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Found %d valid songs and %d invalid songs.\n", len(results.ValidSongs), len(results.InvalidSongs))

			if len(results.Unavailable) > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Skipped unreachable server libraries: %s\n", strings.Join(results.Unavailable, ", "))
			}

			if len(results.InvalidSongs) > 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "\nInvalid Songs:")

				for _, song := range results.InvalidSongs {
					fmt.Fprintf(cmd.OutOrStdout(), "- %s (%s)\n", song.Name, song.Directory)
				}

				fmt.Fprintln(cmd.OutOrStdout(), "\nRun 'library cleanup' to remove these.")
			}
		}),
	}
}

func newLibraryShareCMD() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "share",
		Short: "Manage library sharing",
	}

	cmd.AddCommand(newLibraryShareDisableCMD())
	cmd.AddCommand(newLibraryShareEnableCMD())
	cmd.AddCommand(newLibraryShareInfoCMD())

	return cmd
}

func newLibraryShareDisableCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "disable [libraryID]",
		Short: "Disable sharing for a library",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			library, err := lg.SetLibraryShared(cmd.Context(), args[0], false)
			if err != nil {
				fail(err, "Failed to unshare library")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Sharing disabled for library: %s\n", library.Name)
		}),
	}
}

func newLibraryShareEnableCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "enable [libraryID]",
		Short: "Enable sharing for a library; the URL uses the IP and PORT env vars",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			library, err := lg.SetLibraryShared(cmd.Context(), args[0], true)
			if err != nil {
				fail(err, "Failed to share library")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Sharing enabled for library: %s\nSharing URL: %s\n", library.Name, serveShareURL(library))
		}),
	}
}

func newLibraryShareInfoCMD() *cobra.Command {
	return &cobra.Command{
		Use:   "info [libraryID]",
		Short: "Get sharing info for a library; the URL uses the IP and PORT env vars",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			library, err := findLibrary(cmd.Context(), args[0])
			if err != nil {
				fail(err, "Failed to find library")
			}

			servers, err := lg.FindServers(cmd.Context())
			if err != nil {
				fail(err, "Failed to find servers")
			}

			shareURL := http.LibraryShareURL(library, servers)
			if library.Served() {
				shareURL = serveShareURL(library)
			}
			if shareURL == "" {
				fmt.Fprintln(cmd.OutOrStdout(), "Sharing is not enabled for this library.")

				return
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Sharing URL: %s\n", shareURL)
		}),
	}
}

func newLibrarySyncCMD() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "sync [libraryID]",
		Short: "Download a remote or server library's songs into its folder",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			libraryID := args[0]
			fmt.Fprintf(cmd.OutOrStdout(), "Syncing library %s...\n", libraryID)

			err := lg.SyncLibrary(cmd.Context(), libraryID, force, func(current int, total int, song string) {
				if total > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Syncing: %s\n", current, total, song)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "Syncing: %s\n", song)
				}
			})
			if err != nil {
				fail(err, "Failed to sync library")
			}

			fmt.Fprintln(cmd.OutOrStdout(), "\nLibrary sync completed.")
		}),
	}

	cmd.Flags().BoolVar(&force, "force", false, "Force sync even if it would delete all local songs")

	return cmd
}

func newLibraryUpdateCMD() *cobra.Command {
	var name, path string
	cmd := &cobra.Command{
		Use:   "update [libraryID]",
		Short: "Update a library",
		Args:  cobra.ExactArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			library, err := findLibrary(cmd.Context(), args[0])
			if err != nil {
				fail(err, "Failed to find library")
			}

			if name != "" {
				library.Name = name
			}

			if path != "" {
				library.Path = path
			}

			if err = lg.UpdateLibrary(cmd.Context(), library); err != nil {
				fail(err, "Failed to update library")
			}

			if path != "" {
				// The app indexes a moved library in the background, which a one-shot command exits before.
				fmt.Fprintf(cmd.OutOrStdout(), "Library update completed. Index it with: %s library index %s\n", cmd.Root().Name(), library.ID)

				return
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Library update completed.")
		}),
	}

	cmd.Flags().StringVarP(&name, "name", "n", "", "New library name")
	cmd.Flags().StringVarP(&path, "path", "p", "", "New library path")

	return cmd
}

// serveShareURL is a shared library's URL as `serve` exposes it: on serve's address, since it ignores
// the per-library IP and port the desktop app listens on.
func serveShareURL(library *model.Library) string {
	return http.AddressURL(http.Address(serveDefaults()), library.Token)
}

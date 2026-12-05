package cli

import (
	"fmt"

	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/spf13/cobra"
)

func newSongAddCMD() *cobra.Command {
	var libraryID string
	cmd := &cobra.Command{
		Use:   "add [paths...]",
		Short: "Add song(s) by path to a library",
		Args:  cobra.MinimumNArgs(1),
		Run: withLogic(func(cmd *cobra.Command, args []string) {
			result, err := lg.ImportSongsToLibrary(cmd.Context(), libraryID, args, nil)
			if err != nil {
				fail(err, "Failed to add songs")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Successfully added %d songs to library.\n", result.Added)

			for _, archived := range result.Archived {
				fmt.Fprintf(cmd.OutOrStdout(), "Archived on arrival: %s\n", archived)
			}
		}),
	}

	cmd.Flags().StringVarP(&libraryID, "library", "l", "", "Library ID")
	_ = cmd.MarkFlagRequired("library")

	return cmd
}

func newSongCMD() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "song",
		Short: "Manage songs",
	}

	cmd.AddCommand(newSongAddCMD())
	cmd.AddCommand(newSongListCMD())

	return cmd
}

func newSongListCMD() *cobra.Command {
	var filter model.SongFilter
	var libraryID string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List songs in a library with optional filtering",
		Run: withLogic(func(cmd *cobra.Command, _ []string) {
			songs, err := lg.FindSongsByLibraryID(cmd.Context(), libraryID, &filter)
			if err != nil {
				fail(err, "Failed to find songs")
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%-36s %-30s %-30s %s\n", "ID", "Artist", "Name", "Album")

			for _, song := range songs {
				fmt.Fprintf(cmd.OutOrStdout(), "%-36s %-30.30s %-30.30s %s\n", song.ID, song.Artist, song.Name, song.Album)
			}
		}),
	}

	cmd.Flags().StringVar(&filter.Album, "album", "", "Filter by album")
	cmd.Flags().StringVar(&filter.Artist, "artist", "", "Filter by artist")
	cmd.Flags().StringVar(&filter.Charter, "charter", "", "Filter by charter")
	cmd.Flags().StringVar(&filter.Difficulty, "difficulty", "", "Filter by difficulty")
	cmd.Flags().StringVar(&filter.Genre, "genre", "", "Filter by genre")
	cmd.Flags().StringVar(&filter.Instrument, "instrument", "", "Filter by instrument")
	cmd.Flags().StringVarP(&libraryID, "library", "l", "", "Library ID")
	cmd.Flags().StringVar(&filter.Name, "name", "", "Filter by name")
	cmd.Flags().StringVarP(&filter.Search, "search", "s", "", "Search by artist, name, album, genre, year or charter")
	cmd.Flags().StringVar(&filter.Year, "year", "", "Filter by year")
	_ = cmd.MarkFlagRequired("library")

	return cmd
}

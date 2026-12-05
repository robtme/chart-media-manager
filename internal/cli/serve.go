package cli

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/robtme/chart-media-manager/internal/http"
	"github.com/robtme/chart-media-manager/internal/logic"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/spf13/cobra"
)

func newServeCMD() *cobra.Command {
	var ip, token string
	var port uint16
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Serve the api",
		Run: withLogic(func(cmd *cobra.Command, _ []string) {
			adminToken, generated, err := resolveServerToken(cmd.Context(), token)
			if err != nil {
				fail(err, "Failed to resolve server admin token")
			}

			// Printed only when new, so the credential isn't repeated into container logs on every start.
			if generated {
				fmt.Fprintf(cmd.OutOrStdout(), "Server admin token: %s\n", adminToken)
			}

			server := http.New(log, lg, adminToken)
			address := http.Address(ip, port)

			listener, err := server.Listen(cmd.Context(), address)
			if err != nil {
				fail(err, "Failed to start server")
			}

			// Onyx lets the server convert Rock Band packages, so clients can upload them unconverted.
			lg.StartOnyxInstall(nil)

			log.Info().Str("ip", ip).Uint16("port", port).Msg("Starting server")
			fmt.Fprintf(cmd.OutOrStdout(), "Starting server on %s\n", http.AddressURL(address, ""))

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			serveErr := make(chan error, 1)

			go func() {
				serveErr <- server.Serve(listener)

				stop()
			}()

			<-ctx.Done()
			stop() // a second signal then kills the process instead of waiting out the drain
			log.Info().Msg("Shutting down...")

			const shutdownTimeout = 60 * time.Second

			shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			defer cancel()

			// withLogic stops the logic service once the server has drained.
			if err := server.Shutdown(shutdownCtx); err != nil {
				log.Error().Err(err).Msg("Failed to shutdown http server")
			}

			// A server that died on its own must exit non-zero, after Shutdown has run.
			if err := <-serveErr; err != nil {
				fail(err, "HTTP server failed")
			}
		}),
	}

	defaultIP, defaultPort := serveDefaults()

	cmd.Flags().StringVar(&ip, "ip", defaultIP, "IP address to share on")
	cmd.Flags().Uint16Var(&port, "port", defaultPort, "Port to share on")
	cmd.Flags().StringVar(&token, "token", "", "Server admin token, or the SERVER_TOKEN env var (generated and persisted if omitted)")

	return cmd
}

// serveDefaults is the IP and port `serve` listens on without flags, from the IP and PORT env vars.
func serveDefaults() (string, uint16) {
	port := model.DefaultSharePort
	if envPort, err := strconv.ParseUint(os.Getenv("PORT"), 10, 16); err == nil {
		port = uint16(envPort)
	}

	return os.Getenv("IP"), port
}

// resolveServerToken returns --token or the SERVER_TOKEN env var, else the persisted token, else a new
// one, persisting whichever is used. generated reports a freshly minted token.
func resolveServerToken(ctx context.Context, flagToken string) (string, bool, error) {
	flagToken = cmp.Or(flagToken, os.Getenv("SERVER_TOKEN"))
	if flagToken != "" {
		if err := lg.SetSetting(ctx, logic.SettingsKeyServerToken, flagToken); err != nil {
			return "", false, fmt.Errorf("persist server token: %w", err)
		}

		return flagToken, false, nil
	}

	settings, err := lg.GetSettings(ctx)
	if err != nil {
		return "", false, fmt.Errorf("get settings: %w", err)
	}

	if settings.ServerToken != "" {
		return settings.ServerToken, false, nil
	}

	token := rand.Text()
	if err = lg.SetSetting(ctx, logic.SettingsKeyServerToken, token); err != nil {
		return "", false, fmt.Errorf("persist server token: %w", err)
	}

	return token, true, nil
}

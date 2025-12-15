package stomediascanner

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"

	"github.com/function61/gokit/net/http/httpauth"
	"github.com/function61/gokit/net/http/httputils"
	"github.com/function61/gokit/sync/taskrunner"
	"github.com/function61/varasto/pkg/stoutils"
	"github.com/spf13/cobra"
)

const (
	Verb = "mediascanner"
)

func logic(ctx context.Context, addr string, logger *slog.Logger) error {
	router := http.NewServeMux()

	thumbController, err := NewController(router, createDummyMiddlewares(), logger)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: httputils.DefaultReadHeaderTimeout,
	}

	tasks := taskrunner.New(ctx, logger)

	tasks.Start("task", thumbController.Task())

	tasks.Start("listener "+addr, func(ctx context.Context) error {
		return stoutils.ListenTCPOrUnixSocket(addr, func(listener net.Listener) error {
			defer listener.Close()

			return httputils.CancelableServer(ctx, srv, func() error { return srv.Serve(listener) })
		})
	})

	return tasks.Wait()
}

func Entrypoint() *cobra.Command {
	addr := ":8688"

	cmd := &cobra.Command{
		Use:   Verb,
		Short: "Starts the media scanner server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, cancel := context.WithCancel(cmd.Context())

			go func() {
				// wait for stdin EOF (or otherwise broken pipe)
				_, _ = io.Copy(io.Discard, os.Stdin)

				slog.Warn("parent process died (detected by closed stdin) - stopping")

				cancel()
			}()

			return logic(ctx, addr, slog.Default())
		},
	}

	cmd.Flags().StringVarP(&addr, "addr", "", addr, "Address to listen on")

	return cmd
}

func createDummyMiddlewares() httpauth.MiddlewareChainMap {
	return httpauth.MiddlewareChainMap{
		"public": func(w http.ResponseWriter, r *http.Request) *httpauth.RequestContext {
			return &httpauth.RequestContext{}
		},
	}
}

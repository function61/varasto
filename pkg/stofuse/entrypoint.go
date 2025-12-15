// FUSE adapter for interfacing with Varasto from filesystem
package stofuse

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/function61/gokit/os/systemdinstaller"
	"github.com/function61/gokit/sync/taskrunner"
	"github.com/function61/varasto/pkg/stoclient"
	"github.com/spf13/cobra"
)

func Entrypoint() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "fuse",
		Short: "Varasto-FUSE integration",
	}

	rpcAddr := ""
	unmountFirst := false
	stopIfStdinCloses := false

	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Mounts a FUSE-based FS to serve collections from Varasto",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()

			if stopIfStdinCloses {
				registerStdinCloseAsCancellationSignal(cancel)
			}

			return serve(ctx, rpcAddr, unmountFirst)
		},
	}

	serveCmd.Flags().StringVarP(&rpcAddr, "addr", "", rpcAddr, "TCP address or Unix socket to listen on")
	serveCmd.Flags().BoolVarP(&unmountFirst, "unmount-first", "u", unmountFirst, "Umount the mount-path first (maybe unclean shutdown previously)")
	serveCmd.Flags().BoolVarP(&stopIfStdinCloses, "stop-if-stdin-closes", "", stopIfStdinCloses, "Stop the server if stdin closes (= detect if parent process dies)")

	cmd.AddCommand(serveCmd)

	cmd.AddCommand(&cobra.Command{
		Use:   "install",
		Short: "Make this service start automatically on system startup",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			svc := systemdinstaller.UserService("varasto-fuse", "Varasto FUSE server", systemdinstaller.Args("fuse", "serve"))

			if err := systemdinstaller.Install(svc); err != nil {
				return err
			}

			fmt.Println(systemdinstaller.EnableAndStartCommandHints(svc))
			return nil
		},
	})

	return cmd
}

func serve(ctx context.Context, rpcAddr string, unmountFirst bool) error {
	conf, err := stoclient.ReadConfig()
	if err != nil {
		return err
	}

	// connects RPC API and FUSE server together
	sigs := newSigs()

	tasks := taskrunner.New(ctx, slog.Default())

	// do this before starting other tasks, because we're not cancelling the tasks that
	// come after rpcStart()
	if rpcAddr != "" {
		if err := rpcStart(rpcAddr, sigs, tasks); err != nil {
			return err
		}
	}

	tasks.Start("fusesrv", func(ctx context.Context) error {
		return fuseServe(ctx, sigs, *conf, unmountFirst)
	})

	return tasks.Wait()
}

func registerStdinCloseAsCancellationSignal(cancel context.CancelFunc) {
	go func() {
		// wait for stdin EOF (or otherwise broken pipe)
		_, _ = io.Copy(io.Discard, os.Stdin)

		slog.Warn("parent process died (detected by closed stdin) - stopping")

		cancel()
	}()
}

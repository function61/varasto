// The server component main package for Varasto
package stoserver

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/function61/gokit/os/systemdinstaller"
	"github.com/function61/varasto/pkg/logtee"
	"github.com/function61/varasto/pkg/restartcontroller"
	"github.com/function61/varasto/pkg/stomediascanner"
	"github.com/function61/varasto/pkg/stoserver/stodbimportexport"
	"github.com/spf13/cobra"
)

func serverMain(ctx context.Context) error {
	// writes to upstream all end up in the sink, but logTail.Snapshot() only
	// returns the last "capacity" lines
	logTail := logtee.NewStringTail(50)

	// adapts slog handler to convert record to text and output it to our log tail
	logTailAdapterHandler := slog.NewTextHandler(logtee.NewLineSplitterTee(io.Discard, func(line string) {
		logTail.Write(line)
	}), &slog.HandlerOptions{})

	dummyCtx := context.Background()
	rootLogger := slog.New(&teeHandler{
		inner: slog.Default().Handler(),
		cb: func(record slog.Record) {
			_ = logTailAdapterHandler.Handle(dummyCtx, record)
		},
	})
	slog.SetDefault(rootLogger)

	restartable := restartcontroller.New(rootLogger.With("subsystem", "restartcontroller"))

	return restartable.Run(
		ctx,
		func(ctx context.Context) error {
			// we'll pass restart API to the server so it can request us to restart itself
			return runServer(ctx, rootLogger, logTail, restartable)
		})
}

func Entrypoint() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Starts the server component",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return serverMain(cmd.Context())
		},
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "dbimport",
		Short: "Imports database",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			scf, err := readServerConfigFile()
			if err != nil {
				return err
			}

			return stodbimportexport.Import(os.Stdin, scf.DBLocation)
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "install",
		Short: "Installs systemd unit file to make Varasto start on system boot",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			// systemd doesn't set HOME env, and at least our thumbnailer and FUSE projector
			// need it to read Varasto client config to be able to reach the server process
			homeDir, err := os.UserHomeDir()
			if err != nil {
				return err
			}

			serviceFile := systemdinstaller.Service(
				"varasto",
				"Varasto server",
				systemdinstaller.Args("server"),
				systemdinstaller.Env("HOME", homeDir),
				systemdinstaller.Docs("https://github.com/function61/varasto", "https://function61.com/"),
				systemdinstaller.RequireNetworkOnline)

			if err := systemdinstaller.Install(serviceFile); err != nil {
				return err
			}

			fmt.Println(systemdinstaller.EnableAndStartCommandHints(serviceFile))
			return nil
		},
	})

	cmd.AddCommand(stomediascanner.Entrypoint())

	return cmd
}

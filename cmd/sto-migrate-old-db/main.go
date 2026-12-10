// sto-migrate-old-db converts legacy Varasto metadata to SQLite.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/function61/varasto/internal/deprecated/dbconvert"
)

func main() {
	os.Exit(run())
}

func run() int {
	source := flag.String("source", "", "existing Bolt database (read-only)")
	destination := flag.String("destination", "", "new SQLite database path")
	flag.Parse()
	if *source == "" || *destination == "" || flag.NArg() != 0 {
		flag.Usage()
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := dbconvert.Convert(ctx, *source, *destination, logger); err != nil {
		logger.Error("Conversion failed", "error", err)
		return 1
	}
	return 0
}

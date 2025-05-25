package stodebug

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"github.com/function61/gokit/osutil"
	"github.com/function61/varasto/pkg/blobstore/localfsblobstore"
	"github.com/function61/varasto/pkg/easteregg"
	"github.com/function61/varasto/pkg/stodupremover"
	"github.com/function61/varasto/pkg/stotypes"
	"github.com/spf13/cobra"
)

func Entrypoint() *cobra.Command {
	debug := &cobra.Command{
		Use:   "debug",
		Short: `Debug utilities`,
	}

	debug.AddCommand(&cobra.Command{
		Use:   "localfsblobstore-path [blobRef]",
		Short: "Format FS path from BlobRef",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			ref, err := stotypes.BlobRefFromHex(args[0])
			osutil.ExitIfError(err)

			fmt.Println(localfsblobstore.RefToPath(*ref, "/"))
		},
	})

	debug.AddCommand(easteregg.Entrypoint())
	debug.AddCommand(stodupremover.Entrypoint())

	debug.AddCommand(&cobra.Command{
		Use:   "identify-disk [localfs-db-path]",
		Short: "Generate read load on disk to identify it by blinking LEDs",
		Args:  cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			osutil.ExitIfError(identifyDisk(
				osutil.CancelOnInterruptOrTerminate(nil),
				args[0]))
		},
	})

	return debug
}

func identifyDisk(ctx context.Context, fromPath string) error {
	dur := 10 * time.Second

	timeout := time.After(dur)

	//nolint:gosec // not security-sensitive
	r := rand.New(rand.NewSource(99))

	readRandomFile := func(path string) error {
		entryPath, err := getRandomFileFromPath(path, r)
		if err != nil {
			return err
		}

		if entryPath == "" {
			return nil
		}

		f, err := os.Open(entryPath)
		if err != nil {
			return err
		}
		defer f.Close()

		_, err = io.Copy(io.Discard, f)
		return err
	}

	for {
		select {
		case <-timeout:
			fmt.Println("done")
			return nil
		case <-ctx.Done():
			return nil
		default:
			if err := readRandomFile(fromPath); err != nil {
				return err
			}
		}
	}
}

func getRandomFileFromPath(path string, r *rand.Rand) (string, error) {
	// if this func is callend in hot loop we end up with many `ReadDir()` calls, but we'll rely
	// on the OS cache being enough performant.
	entries, err := os.ReadDir(path)
	if err != nil {
		return "", err
	}

	if len(entries) == 0 {
		return "", nil
	}

	randIdx := r.Intn(len(entries))

	entry := entries[randIdx]

	entryPath := filepath.Join(path, entry.Name())
	if entry.IsDir() {
		return getRandomFileFromPath(entryPath, r) // descend
	} else { // is file
		return entryPath, nil
	}
}

package blobstore

import (
	"context"
	"errors"
	"io"

	"github.com/function61/varasto/pkg/stotypes"
)

var ErrReadOnly = errors.New("blob store is read-only")

// Only fetches and routing-cost queries are forwarded. Stores and deletes return ErrReadOnly.
func ReadOnly(driver Driver) Driver {
	return &readOnlyDriver{reader: driver}
}

type readOnlyDriver struct {
	// Keep only the safe methods accessible. Adding a method to Driver must
	// require an explicit decision here rather than automatically forwarding it.
	reader interface {
		RawFetch(ctx context.Context, ref stotypes.BlobRef) (io.ReadCloser, error)
		RoutingCost() int
	}
}

func (d *readOnlyDriver) RawStore(_ context.Context, _ stotypes.BlobRef, _ io.Reader) error {
	return ErrReadOnly
}

func (d *readOnlyDriver) RawFetch(ctx context.Context, ref stotypes.BlobRef) (io.ReadCloser, error) {
	return d.reader.RawFetch(ctx, ref)
}

func (d *readOnlyDriver) RawDelete(_ context.Context, _ stotypes.BlobRef) error {
	return ErrReadOnly
}

func (d *readOnlyDriver) RoutingCost() int {
	return d.reader.RoutingCost()
}

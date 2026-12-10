package blobstore

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/function61/varasto/pkg/stotypes"
)

func TestReadOnlyDriver(t *testing.T) {
	ctx := context.Background()
	ref := stotypes.BlobRef(make([]byte, 32))
	inner := &driverSpy{}
	driver := ReadOnly(inner)

	if err := driver.RawStore(ctx, ref, strings.NewReader("new content")); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("RawStore: want ErrReadOnly, got %v", err)
	}
	if err := driver.RawDelete(ctx, ref); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("RawDelete: want ErrReadOnly, got %v", err)
	}
	if inner.stores != 0 || inner.deletes != 0 {
		t.Fatalf("write reached inner driver: stores=%d, deletes=%d", inner.stores, inner.deletes)
	}

	body, err := driver.RawFetch(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(body)
	if err := errors.Join(readErr, body.Close()); err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "existing content" || inner.fetches != 1 {
		t.Errorf("RawFetch: got %q with %d inner fetches", got, inner.fetches)
	}
	if got := driver.RoutingCost(); got != inner.RoutingCost() {
		t.Errorf("RoutingCost: got %d, want %d", got, inner.RoutingCost())
	}
}

type driverSpy struct {
	stores  int
	deletes int
	fetches int
}

func (s *driverSpy) RawStore(_ context.Context, _ stotypes.BlobRef, _ io.Reader) error {
	s.stores++
	return nil
}

func (s *driverSpy) RawFetch(_ context.Context, _ stotypes.BlobRef) (io.ReadCloser, error) {
	s.fetches++
	return io.NopCloser(strings.NewReader("existing content")), nil
}

func (s *driverSpy) RawDelete(_ context.Context, _ stotypes.BlobRef) error {
	s.deletes++
	return nil
}

func (s *driverSpy) RoutingCost() int {
	return 20
}

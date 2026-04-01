// Controls replication of data between volumes
package storeplication

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stodiskaccess"
	"github.com/function61/varasto/pkg/stotypes"
	"go.etcd.io/bbolt"
)

type replicationJob struct {
	Ref          stotypes.BlobRef
	FromVolumeID int
}

type replicationStats struct {
	blobVolumeNotAccessible int64
	otherErrors             int64
}

type Controller struct {
	toVolumeID int
	// Stored as basis points (0..10000) to preserve two decimals with atomic int ops.
	progressBps *atomicInt32
	logger      *slog.Logger
	db          *bbolt.DB
	diskAccess  *stodiskaccess.Controller
	stats       replicationStats
}

// returns controller API and a function you must call (maybe in a separate goroutine) to run the logic
func New(
	toVolumeID int,
	db *bbolt.DB,
	diskAccess *stodiskaccess.Controller,
	logger *slog.Logger,
	start func(fn func(context.Context) error),
) *Controller {
	c := &Controller{
		toVolumeID:  toVolumeID,
		progressBps: newAtomicInt32(0),
		logger:      logger,
		db:          db,
		diskAccess:  diskAccess,
	}

	start(func(ctx context.Context) error { return c.run(ctx) })

	return c
}

func (c *Controller) Progress() float64 {
	return float64(c.progressBps.Get()) / 100.0
}

// reports if the controller is having any errors
func (c *Controller) Error() error {
	if c.stats.blobVolumeNotAccessible > 0 || c.stats.otherErrors > 0 {
		return fmt.Errorf("blobVolumeNotAccessible=%d otherErrors=%d", c.stats.blobVolumeNotAccessible, c.stats.otherErrors)
	}

	return nil
}

func (c *Controller) run(ctx context.Context) error {
	continueToken := stodb.StartFromFirst

	fiveSeconds := time.NewTicker(5 * time.Second)

	for {
		// give priority to stop signal
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		select {
		case <-ctx.Done():
			return nil
		case <-fiveSeconds.C:
			atBeginning := bytes.Equal(continueToken, stodb.StartFromFirst)
			if atBeginning { // probably looped to beginning from previously passing it fully ..
				// .. hence start stats from over
				c.stats = replicationStats{}
			}

			nextContinueToken, err := c.discoverAndRunReplicationJobs(ctx, continueToken)
			if err != nil {
				c.logger.Error("discoverAndRunReplicationJobs", "err", err)
				time.Sleep(3 * time.Second) // to not bombard with errors at full speed
			}

			continueToken = nextContinueToken
		}
	}
}

func (c *Controller) discoverAndRunReplicationJobs(
	ctx context.Context,
	continueToken []byte,
) ([]byte, error) {
	jobs, nextContinueToken, err := c.discoverReplicationJobs(continueToken)
	if err != nil {
		return nextContinueToken, err
	}

	// cap is the amount of runners we'll spawn
	// on lower end hardware the replication can be CPU bound, so let's use concurrency
	// n=3 => 43.19 GB/h
	// n=6 => 47.26 GB/h
	jobQueue := make(chan *replicationJob, 4)

	jobRunnersDone := sync.WaitGroup{}

	runner := func() {
		defer jobRunnersDone.Done()

		for job := range jobQueue {
			if err := c.replicateJob(job); err != nil {
				c.logger.Error("replicating errored", "blob", job.Ref.AsHex(), "err", err)
				c.stats.otherErrors++
				time.Sleep(1 * time.Second) // to not bombard with errors at full speed
			}
		}
	}

	for i := 0; i < cap(jobQueue); i++ {
		jobRunnersDone.Add(1)
		go runner()
	}

	defer func() {
		close(jobQueue)

		jobRunnersDone.Wait()
	}()

	for _, job := range jobs {
		select {
		case <-ctx.Done():
			return nextContinueToken, nil
		default:
		}

		jobQueue <- job

		// our database is btree so iteration of blobs is sorted, and keys are hashes
		// with random distribution, so we can estimate progress by looking at first
		// 16 bits of hash
		c.progressBps.Set(int32(float64(binary.BigEndian.Uint16(job.Ref[0:2])) / 65536.0 * 10000.0))
	}

	// if we didn't find any jobs there'd be no progress update call from the above loop
	if bytes.Equal(nextContinueToken, stodb.StartFromFirst) {
		c.progressBps.Set(10000)
	}

	return nextContinueToken, nil
}

func (c *Controller) replicateJob(job *replicationJob) error {
	// intentionally using background context as not to unnecessarily cancel write to a
	// blobstore driver - one blob write is expected to take so little time we can wait the
	// pending ones out).
	return c.diskAccess.Replicate(context.Background(), job.FromVolumeID, c.toVolumeID, job.Ref)
}

func (c *Controller) discoverReplicationJobs(continueToken []byte) ([]*replicationJob, []byte, error) {
	tx, err := c.db.Begin(false)
	if err != nil {
		return nil, continueToken, err
	}
	defer func() { ignoreError(tx.Rollback()) }()

	// discover blobs to replicate in batches (instead of buffering unbounded # of jobs in RAM)
	batchLimit := 500
	// if all volumes are offline for this replication target's queue we'd end up hammering 100 % CPU with
	// this discovery process unless we have some throttling in place.
	notAccessibleLimit := 25_000

	jobs := []*replicationJob{}

	notAccessiblesEncountered := 0

	nextContinueToken := stodb.StartFromFirst

	err = stodb.BlobsPendingReplicationByVolumeIndex.Query(volIDToBytesForIndex(c.toVolumeID), continueToken, func(id []byte) error {
		batchLimitHit := len(jobs) == batchLimit
		notAccessibleLimitHit := notAccessiblesEncountered == notAccessibleLimit
		if batchLimitHit || notAccessibleLimitHit {
			nextContinueToken = id

			c.logger.Info("operating at limit", "batchLimitHit", batchLimitHit, "batchLimit", batchLimit, "notAccessibleLimitHit", notAccessibleLimitHit, "notAccessibleLimit", notAccessibleLimit)
			return stodb.StopIteration
		}

		ref := stotypes.BlobRef(id)

		blob, err := stodb.Read(tx).Blob(ref)
		if err != nil {
			return err
		}

		if !slices.Contains(blob.VolumesPendingReplication, c.toVolumeID) {
			return fmt.Errorf("blob %s volume %d not pending replication (but found from index query)", ref.AsHex(), c.toVolumeID)
		}

		bestFromVolume, err := c.diskAccess.BestVolumeID(blob.Volumes)
		if err != nil {
			if err == stotypes.ErrBlobNotAccessibleOnThisNode {
				c.stats.blobVolumeNotAccessible++
				notAccessiblesEncountered++
				return nil
			} else { // not expected (above func shouldn't return any other error)
				c.stats.otherErrors++
				return err
			}
		}

		jobs = append(jobs, &replicationJob{
			Ref:          blob.Ref,
			FromVolumeID: bestFromVolume,
		})

		return nil
	}, tx)

	return jobs, nextContinueToken, err
}

func HasQueuedWriteIOsForVolume(volID int, tx *bbolt.Tx) (bool, error) {
	anyQueued := false
	if err := stodb.BlobsPendingReplicationByVolumeIndex.Query(
		volIDToBytesForIndex(volID),
		stodb.StartFromFirst,
		func(_ []byte) error {
			anyQueued = true
			return stodb.StopIteration
		},
		tx,
	); err != nil {
		return false, err
	}

	return anyQueued, nil
}

func volIDToBytesForIndex(volID int) []byte {
	return []byte(strconv.Itoa(volID))
}

type atomicInt32 struct {
	num *int32
}

func newAtomicInt32(initialValue int32) *atomicInt32 {
	return &atomicInt32{
		num: &initialValue,
	}
}

func (a *atomicInt32) Get() int32 {
	return atomic.LoadInt32(a.num)
}

func (a *atomicInt32) Set(val int32) {
	atomic.StoreInt32(a.num, val)
}

func ignoreError(err error) {
	// no-op
}

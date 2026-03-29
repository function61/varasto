package stohealth

import (
	"fmt"
	"time"

	"github.com/function61/gokit/time/timeutil"
	"github.com/function61/varasto/pkg/stoserver/stodb"
	"github.com/function61/varasto/pkg/stoserver/stoservertypes"
	"github.com/function61/varasto/pkg/stotypes"
	"go.etcd.io/bbolt"
)

func NewLastIntegrityVerificationJob(db *bbolt.DB) HealthChecker {
	return &lastIvJob{db}
}

type lastIvJob struct {
	db *bbolt.DB
}

// TODO: this check only checks the latest completed check, and trusts the user having
// ran it for each applicable volume
func (h *lastIvJob) CheckHealth() (*stoservertypes.Health, error) {
	tx, err := h.db.Begin(false)
	if err != nil {
		return nil, err
	}
	defer func() { ignoreError(tx.Rollback()) }()

	newestJob := (*stotypes.IntegrityVerificationJob)(nil)

	if err := stodb.IntegrityVerificationJobRepository.Each(func(record any) error {
		job := record.(*stotypes.IntegrityVerificationJob)

		if newestJob == nil || job.Completed.After(newestJob.Completed) {
			newestJob = job
		}

		return nil
	}, tx); err != nil {
		return nil, err
	}

	mkHealth := func(status stoservertypes.HealthStatus, description string) (*stoservertypes.Health, error) {
		return NewStaticHealthNode(
			"File integrity verification",
			status,
			description,
			stoservertypes.HealthKindVolumeIntegrity.Ptr(),
		).CheckHealth()
	}

	if newestJob == nil {
		return mkHealth(stoservertypes.HealthStatusWarn, "Integrity has never been verified")
	}

	since := time.Since(newestJob.Completed)

	day := 24 * time.Hour // naive

	switch {
	case since > 30*day:
		return mkHealth(stoservertypes.HealthStatusFail, sinceHumanReadable(since))
	case since > 14*day:
		return mkHealth(stoservertypes.HealthStatusWarn, sinceHumanReadable(since))
	default:
		return mkHealth(stoservertypes.HealthStatusPass, sinceHumanReadable(since))
	}
}

func sinceHumanReadable(since time.Duration) string {
	year := float64(24 * 365) // [h], naive

	// reference was zero
	if since.Hours() > 100*year {
		return "Never checked"
	}

	return fmt.Sprintf("%s since last check", timeutil.HumanizeDuration(since))
}

func ignoreError(err error) {
	// no-op
}

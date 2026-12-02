package jobs

import (
	"errors"
	"fmt"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

// ErrJobFailed is returned when a one-shot Job reaches .status.failed > 0.
var ErrJobFailed = errors.New("job failed")

// Outcome is the terminal/running state of a one-shot Job after Get.
type Outcome int

const (
	OutcomeMissing Outcome = iota
	OutcomeRunning
	OutcomeSucceeded
	OutcomeFailed
)

// Observe maps Get(job) result to a terminal/running Outcome without masking errors.
func Observe(job *batchv1.Job, err error) (Outcome, error) {
	if apierrors.IsNotFound(err) {
		return OutcomeMissing, nil
	}
	if err != nil {
		return OutcomeMissing, err
	}
	if job.Status.Succeeded > 0 {
		return OutcomeSucceeded, nil
	}
	if job.Status.Failed > 0 {
		return OutcomeFailed, nil
	}
	return OutcomeRunning, nil
}

// Failf returns a failed-job error for the given Job name (wraps ErrJobFailed).
func Failf(jobName string) error {
	return fmt.Errorf("%w: %s", ErrJobFailed, jobName)
}

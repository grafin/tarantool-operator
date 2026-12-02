package jobs_test

import (
	"errors"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"tarantool-operator/pkg/sdk/jobs"
)

func TestObserve(t *testing.T) {
	t.Parallel()
	missing, err := jobs.Observe(nil, apierrors.NewNotFound(schema.GroupResource{Resource: "jobs"}, "x"))
	if err != nil || missing != jobs.OutcomeMissing {
		t.Fatalf("missing: got=%v err=%v", missing, err)
	}
	if _, err := jobs.Observe(nil, errors.New("boom")); err == nil {
		t.Fatal("expected error pass-through")
	}
	succeeded, err := jobs.Observe(&batchv1.Job{Status: batchv1.JobStatus{Succeeded: 1}}, nil)
	if err != nil || succeeded != jobs.OutcomeSucceeded {
		t.Fatalf("succeeded: got=%v err=%v", succeeded, err)
	}
	failed, err := jobs.Observe(&batchv1.Job{Status: batchv1.JobStatus{Failed: 1}}, nil)
	if err != nil || failed != jobs.OutcomeFailed {
		t.Fatalf("failed: got=%v err=%v", failed, err)
	}
	running, err := jobs.Observe(&batchv1.Job{}, nil)
	if err != nil || running != jobs.OutcomeRunning {
		t.Fatalf("running: got=%v err=%v", running, err)
	}
}

func TestFailf(t *testing.T) {
	t.Parallel()
	err := jobs.Failf("demo-job")
	if err == nil || !errors.Is(err, jobs.ErrJobFailed) {
		t.Fatalf("err=%v", err)
	}
	if err.Error() != "job failed: demo-job" {
		t.Fatalf("err=%v", err)
	}
}

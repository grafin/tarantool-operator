package workload

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"tarantool-operator/pkg/sdk/cluster"
)

// annotateFingerprint records a successful one-shot Job fingerprint on the CR.
func annotateFingerprint(ctx context.Context, c client.Client, h *cluster.Handle, key, value string) error {
	return cluster.PatchHandleAnnotation(ctx, c, h, key, value)
}

// AnnotateWorkloadsApplied records a successful ReconcileAll workloads fingerprint.
func AnnotateWorkloadsApplied(ctx context.Context, c client.Client, h *cluster.Handle, value string) error {
	return annotateFingerprint(ctx, c, h, AnnotationWorkloadsApplied, value)
}

package workload

import (
	"context"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestAnnotateWorkloadsApplied_NilAnnotations(t *testing.T) {
	t.Parallel()
	scheme := testScheme(t)
	h := testHandle()
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	if err := AnnotateWorkloadsApplied(context.Background(), c, h, "fp"); err != nil {
		t.Fatal(err)
	}
	if h.Object.GetAnnotations()[AnnotationWorkloadsApplied] != "fp" {
		t.Fatalf("ann=%v", h.Object.GetAnnotations())
	}
}

package webhook_test

import (
	"context"
	"encoding/json"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	"tarantool-operator/operators/tdb/webhook"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
)

func handleTdbCreate(t *testing.T, storage commonv1.ConfigStorageSpec) admission.Response {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := tdbv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	obj := tdbv1alpha1.TdbCluster{Spec: tdbv1alpha1.TdbClusterSpec{ConfigStorage: storage}}
	raw, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	req := admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
		Operation: admissionv1.Create,
		Object:    runtime.RawExtension{Raw: raw},
	}}
	return webhook.NewTdbClusterValidator(admission.NewDecoder(scheme)).Handle(context.Background(), req)
}

func TestTdbClusterValidator_RejectsEtcdStorage(t *testing.T) {
	t.Parallel()
	resp := handleTdbCreate(t, commonv1.ConfigStorageSpec{
		Etcd: &commonv1.EtcdConfigStorageSpec{Managed: &commonv1.ManagedEtcdStorageSpec{Replicas: 3}},
	})
	if resp.Allowed {
		t.Fatal("expected etcd config storage to be rejected")
	}
}

func TestTdbClusterValidator_AcceptsFileStorage(t *testing.T) {
	t.Parallel()
	resp := handleTdbCreate(t, commonv1.ConfigStorageSpec{File: &commonv1.FileConfigStorageSpec{}})
	if !resp.Allowed {
		t.Fatalf("expected file config storage to be allowed: %v", resp.Result)
	}
}

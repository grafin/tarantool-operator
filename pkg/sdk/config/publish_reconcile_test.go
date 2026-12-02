package config

import (
	"context"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func publishScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(s)
	return s
}

func clientCredSecret(h *cluster.Handle) *corev1.Secret {
	name := h.Plat.Credentials.ClientSecretName
	key := h.Plat.Credentials.ClientSecretKey
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: h.Namespace()},
		Data:       map[string][]byte{key: []byte("test-pass")},
	}
}

func TestReconcileConfigPublish_FileModeSuccess(t *testing.T) {
	t.Parallel()
	scheme := publishScheme(t)
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Config.Publish = sdktypes.PublishTarget{Mode: "file"}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, clientCredSecret(h)).Build()
	r := &Reconciler{Client: c, Scheme: scheme}

	inProgress, err := r.ReconcileConfigPublish(context.Background(), h, "")
	if err != nil {
		t.Fatal(err)
	}
	if inProgress {
		t.Fatal("expected publish complete")
	}
}

func TestReconcileConfigPublish_SkipsWhenFingerprintMatches(t *testing.T) {
	t.Parallel()
	scheme := publishScheme(t)
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Config.Publish = sdktypes.PublishTarget{Mode: "file"}
	h.Object.SetAnnotations(map[string]string{
		AnnotationConfigPublished: ConfigPublishFingerprint(h),
	})
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	inProgress, err := r.ReconcileConfigPublish(context.Background(), h, "")
	if err != nil || inProgress {
		t.Fatalf("inProgress=%v err=%v", inProgress, err)
	}
}

func TestReconcileConfigPublish_FileModeAnnotateError(t *testing.T) {
	t.Parallel()
	scheme := publishScheme(t)
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	h.Config.Publish = sdktypes.PublishTarget{Mode: "file"}
	boom := fmt.Errorf("patch boom")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object).
		WithInterceptorFuncs(interceptor.Funcs{
			Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				return boom
			},
		}).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if _, err := r.ReconcileConfigPublish(context.Background(), h, ""); err == nil {
		t.Fatal("expected annotate patch error")
	}
}

func TestReconcileClusterConfig_SchemeError(t *testing.T) {
	t.Parallel()
	h := fixtureHandle("demo", false, 1, 1, 0, 0)
	r := &Reconciler{
		Client: fake.NewClientBuilder().WithScheme(publishScheme(t)).WithObjects(h.Object).Build(),
		Scheme: runtime.NewScheme(),
	}
	if err := r.ReconcileClusterConfig(context.Background(), h); err == nil {
		t.Fatal("expected scheme error")
	}
}

func TestReconcileClusterConfig_CreatesConfigMap(t *testing.T) {
	t.Parallel()
	scheme := publishScheme(t)
	h := fixtureHandle("demo", true, 1, 1, 1, 1)
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(h.Object, clientCredSecret(h)).Build()
	r := &Reconciler{Client: c, Scheme: scheme}
	if err := r.ReconcileClusterConfig(context.Background(), h); err != nil {
		t.Fatal(err)
	}
	var cm corev1.ConfigMap
	if err := c.Get(context.Background(), types.NamespacedName{Name: ConfigMapName(h), Namespace: "ns"}, &cm); err != nil {
		t.Fatal(err)
	}
	if cm.Data["config.yml"] == "" {
		t.Fatalf("configmap data=%v", cm.Data)
	}
	if _, ok := cm.Data["tcm.yml"]; ok {
		t.Fatal("tcm.yml must not be in ConfigMap")
	}
	if strings.Contains(cm.Data["config.yml"], "test-pass") {
		t.Fatal("ConfigMap must not contain plaintext password")
	}
	var sec corev1.Secret
	if err := c.Get(context.Background(), types.NamespacedName{Name: TCMConfigSecretName(h), Namespace: "ns"}, &sec); err != nil {
		t.Fatal(err)
	}
	if string(sec.Data["tcm.yml"]) == "" {
		t.Fatal("missing tcm secret")
	}
	if !strings.Contains(string(sec.Data["tcm.yml"]), "test-pass") {
		t.Fatal("TCM Secret should contain substituted password")
	}
}

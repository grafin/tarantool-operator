package webhook

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
)

type TdbStorageValidator struct {
	Client  client.Reader
	Decoder admission.Decoder
}

func NewTdbStorageValidator(c client.Reader, dec admission.Decoder) *TdbStorageValidator {
	return &TdbStorageValidator{Client: c, Decoder: dec}
}

var _ admission.Handler = &TdbStorageValidator{}

func (v *TdbStorageValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	obj := &tdbv1alpha1.TdbStorage{}
	if err := v.Decoder.Decode(req, obj); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	clusterName := strings.TrimSpace(obj.Spec.ClusterName)
	if clusterName == "" {
		return admission.Denied("spec.clusterName is required")
	}
	if err := ensureTdbClusterExists(ctx, v.Client, obj.Namespace, clusterName); err != nil {
		return admission.Denied(err.Error())
	}
	if req.Operation == admissionv1.Delete {
		if err := denyLastStorageDelete(ctx, v.Client, obj.Namespace, clusterName, obj.Name); err != nil {
			return admission.Denied(err.Error())
		}
	}
	return admission.Allowed("")
}

// TdbRoutersValidator rejects routers when TdbCluster does not exist.
type TdbRoutersValidator struct {
	Client  client.Reader
	Decoder admission.Decoder
}

func NewTdbRoutersValidator(c client.Reader, dec admission.Decoder) *TdbRoutersValidator {
	return &TdbRoutersValidator{Client: c, Decoder: dec}
}

var _ admission.Handler = &TdbRoutersValidator{}

func (v *TdbRoutersValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	obj := &tdbv1alpha1.TdbRouters{}
	if err := v.Decoder.Decode(req, obj); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	clusterName := strings.TrimSpace(obj.Spec.ClusterName)
	if clusterName == "" {
		return admission.Denied("spec.clusterName is required")
	}
	if err := ensureTdbClusterExists(ctx, v.Client, obj.Namespace, clusterName); err != nil {
		return admission.Denied(err.Error())
	}
	return admission.Allowed("")
}

func ensureTdbClusterExists(ctx context.Context, c client.Reader, ns, name string) error {
	var cluster tdbv1alpha1.TdbCluster
	err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, &cluster)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("TdbCluster %q not found", name)
		}
		return err
	}
	return nil
}

func denyLastStorageDelete(ctx context.Context, c client.Reader, ns, clusterName, deleting string) error {
	var list tdbv1alpha1.TdbStorageList
	if err := c.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return err
	}
	var count int
	for i := range list.Items {
		s := list.Items[i]
		if strings.TrimSpace(s.Spec.ClusterName) != clusterName {
			continue
		}
		if s.Name == deleting {
			continue
		}
		count++
	}
	if count == 0 {
		return fmt.Errorf("cannot delete last TdbStorage %q for cluster %q", deleting, clusterName)
	}
	return nil
}

package webhook

import (
	"context"
	"net/http"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"
	"tarantool-operator/operators/tdb/validate"
	"tarantool-operator/pkg/sdk/edition"
)

type TdbClusterValidator struct {
	decoder admission.Decoder
	edition edition.Edition
}

func NewTdbClusterValidator(decoder admission.Decoder, ed edition.Edition) *TdbClusterValidator {
	return &TdbClusterValidator{decoder: decoder, edition: ed}
}

var _ admission.Handler = &TdbClusterValidator{}

func (v *TdbClusterValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	obj := &tdbv1alpha1.TdbCluster{}
	if err := v.decoder.Decode(req, obj); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	tag := strings.TrimSpace(obj.Spec.Image.Tag)
	if err := validate.ValidateTdbClusterSpec(ctx, v.edition, obj.Spec, tag); err != nil {
		return admission.Denied(err.Error())
	}
	if req.Operation == admissionv1.Update {
		old := &tdbv1alpha1.TdbCluster{}
		if err := v.decoder.DecodeRaw(req.OldObject, old); err != nil {
			return admission.Errored(http.StatusBadRequest, err)
		}
		if err := validate.ValidateTdbClusterUpdate(old.Spec, obj.Spec); err != nil {
			return admission.Denied(err.Error())
		}
	}
	return admission.Allowed("")
}

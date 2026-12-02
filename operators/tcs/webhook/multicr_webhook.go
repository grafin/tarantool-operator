package webhook

import (
	"context"
	"net/http"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	"tarantool-operator/operators/tcs/validate"
)

type TcsClusterValidator struct {
	decoder admission.Decoder
}

func NewTcsClusterValidator(decoder admission.Decoder) *TcsClusterValidator {
	return &TcsClusterValidator{decoder: decoder}
}

var _ admission.Handler = &TcsClusterValidator{}

func (v *TcsClusterValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	obj := &tcsv1.TcsCluster{}
	if err := v.decoder.Decode(req, obj); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	tag := strings.TrimSpace(obj.Spec.Image.Tag)
	if err := validate.ValidateTcsClusterSpec(ctx, obj.Spec, tag); err != nil {
		return admission.Denied(err.Error())
	}
	if req.Operation == admissionv1.Update {
		old := &tcsv1.TcsCluster{}
		if err := v.decoder.DecodeRaw(req.OldObject, old); err != nil {
			return admission.Errored(http.StatusBadRequest, err)
		}
		if err := validate.ValidateTcsClusterUpdate(old.Spec, obj.Spec); err != nil {
			return admission.Denied(err.Error())
		}
	}
	return admission.Allowed("")
}

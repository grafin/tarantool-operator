package webhook

import (
	"context"
	"net/http"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	"tarantool-operator/operators/tqe/validate"
)

type TqeClusterValidator struct {
	decoder admission.Decoder
}

func NewTqeClusterValidator(decoder admission.Decoder) *TqeClusterValidator {
	return &TqeClusterValidator{decoder: decoder}
}

var _ admission.Handler = &TqeClusterValidator{}

func (v *TqeClusterValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	obj := &tqev1.TqeCluster{}
	if err := v.decoder.Decode(req, obj); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}
	tag := strings.TrimSpace(obj.Spec.Image.Tag)
	if err := validate.ValidateTqeClusterSpec(ctx, obj.Spec, tag); err != nil {
		return admission.Denied(err.Error())
	}
	if req.Operation == admissionv1.Update {
		old := &tqev1.TqeCluster{}
		if err := v.decoder.DecodeRaw(req.OldObject, old); err != nil {
			return admission.Errored(http.StatusBadRequest, err)
		}
		if err := validate.ValidateTqeClusterUpdate(old.Spec, obj.Spec); err != nil {
			return admission.Denied(err.Error())
		}
	}
	return admission.Allowed("")
}

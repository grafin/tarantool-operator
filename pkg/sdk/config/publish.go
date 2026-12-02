package config

import (
	"context"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"tarantool-operator/pkg/sdk/cluster"
	deliverycentralized "tarantool-operator/pkg/sdk/config/delivery/centralized"
	"tarantool-operator/pkg/sdk/platform"
	"tarantool-operator/pkg/sdk/workload/meta"
)

const AnnotationConfigPublished = platform.AnnConfigFingerprint

// ReconcileClusterConfig ensures ConfigMap config.yml (placeholders only) and Secret tcm.yml.
func (r *Reconciler) ReconcileClusterConfig(ctx context.Context, h *cluster.Handle) error {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      ConfigMapName(h),
			Namespace: h.Namespace(),
		},
	}
	_, err := createOrUpdateConfigMap(ctx, r, cm, func() error {
		if err := controllerutil.SetControllerReference(h.Object, cm, r.Scheme); err != nil {
			return err
		}
		cm.Labels = meta.BaseLabelsWith(h.Labels, h.Instance(), "config")
		if cm.Data == nil {
			cm.Data = map[string]string{}
		}
		yaml, err := MarshalGoconfYAML(ctx, h, h.Hooks)
		if err != nil {
			return err
		}
		cm.Data["config.yml"] = yaml
		delete(cm.Data, "tcm.yml")
		return nil
	})
	if err != nil {
		return err
	}
	return r.reconcileTCMConfigSecret(ctx, h)
}

func (r *Reconciler) reconcileTCMConfigSecret(ctx context.Context, h *cluster.Handle) error {
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      TCMConfigSecretName(h),
			Namespace: h.Namespace(),
		},
	}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, sec, func() error {
		if err := controllerutil.SetControllerReference(h.Object, sec, r.Scheme); err != nil {
			return err
		}
		sec.Labels = meta.BaseLabelsWith(h.Labels, h.Instance(), meta.RoleTCM)
		if sec.Data == nil {
			sec.Data = map[string][]byte{}
		}
		pass, err := ResolveClientPassword(ctx, r.Client, h)
		if err != nil {
			return fmt.Errorf("resolve client password for tcm config: %w", err)
		}
		tcm, err := RenderTCMYAMLWithPassword(h, pass)
		if err != nil {
			return err
		}
		sec.Data["tcm.yml"] = []byte(tcm)
		return nil
	})
	return err
}

func createOrUpdateConfigMap(ctx context.Context, r *Reconciler, cm *corev1.ConfigMap, fn func() error) (controllerutil.OperationResult, error) {
	var res controllerutil.OperationResult
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		res, err = controllerutil.CreateOrUpdate(ctx, r.Client, cm, fn)
		if err == nil || !apierrors.IsConflict(err) {
			return res, err
		}
		select {
		case <-ctx.Done():
			return res, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return res, err
}

// ReconcileConfigPublish publishes config via go-storage or file Secret.
func (r *Reconciler) ReconcileConfigPublish(ctx context.Context, h *cluster.Handle, _ string) (bool, error) {
	if err := ValidateConfigYAML(ctx, h); err != nil {
		return false, err
	}
	fp := ConfigPublishFingerprint(h)
	if fp == "" {
		return false, fmt.Errorf("config publish fingerprint: empty")
	}
	anns := h.Object.GetAnnotations()
	if anns != nil && anns[AnnotationConfigPublished] == fp {
		return false, nil
	}

	yaml, err := MarshalGoconfYAML(ctx, h, h.Hooks)
	if err != nil {
		return false, err
	}
	if err := r.publishConfigYAML(ctx, h, []byte(yaml)); err != nil {
		if errors.Is(err, deliverycentralized.ErrPublishLocked) {
			return true, nil
		}
		return false, err
	}
	if publishMode(h) == PublishModeFile {
		if err := reloadFileModeConfig(ctx, r.Client, h); err != nil {
			return false, fmt.Errorf("config reload: %w", err)
		}
	}
	if err := annotateFingerprint(ctx, r.Client, h, AnnotationConfigPublished, fp); err != nil {
		return false, err
	}
	return false, nil
}

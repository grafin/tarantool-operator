package config

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/config/delivery"
	deliverycentralized "tarantool-operator/pkg/sdk/config/delivery/centralized"
	deliveryfile "tarantool-operator/pkg/sdk/config/delivery/file"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

func publishMode(h *cluster.Handle) string {
	return effectivePublishTarget(h).Mode
}

func effectivePublishTarget(h *cluster.Handle) sdktypes.PublishTarget {
	if h == nil {
		return sdktypes.PublishTarget{}
	}
	t := h.Config.Publish
	if strings.TrimSpace(t.Mode) != "" {
		return t
	}
	if h.Plat.Topology.EtcdCount > 0 {
		prefix := strings.TrimSpace(h.Plat.Etcd.Prefix)
		if prefix == "" {
			prefix = DefaultEtcdPrefix
		}
		return sdktypes.PublishTarget{
			Mode:    PublishModeEtcd,
			Managed: true,
			Prefix:  prefix,
		}
	}
	return t
}

func (r *Reconciler) publishConfigYAML(ctx context.Context, h *cluster.Handle, yaml []byte) error {
	target := effectivePublishTarget(h)
	doc := delivery.Document{YAML: yaml}
	switch strings.TrimSpace(target.Mode) {
	case PublishModeFile:
		name := target.FileSecretName
		if name == "" {
			name = h.Name() + "-config"
		}
		pub := &deliveryfile.Publisher{
			Client:     r.Client,
			Scheme:     r.Scheme,
			Owner:      h.Object,
			SecretName: name,
			Namespace:  h.Namespace(),
		}
		return pub.Publish(ctx, doc)
	case PublishModeEtcd, PublishModeTarantool:
		cfg, cleanup, err := r.resolveStorageDelivery(ctx, h)
		if err != nil {
			return err
		}
		if cleanup != nil {
			defer cleanup()
		}
		if target.IntegrityEnabled {
			opts, err := r.resolveIntegrityOptions(ctx, h, target)
			if err != nil {
				return err
			}
			pub, err := deliverycentralized.NewPublisherWithIntegrity(cfg, opts)
			if err != nil {
				return err
			}
			return pub.Publish(ctx, doc)
		}
		pub, err := deliverycentralized.NewPublisher(cfg)
		if err != nil {
			return err
		}
		return pub.Publish(ctx, doc)
	default:
		return fmt.Errorf("unsupported publish mode %q", target.Mode)
	}
}

func (r *Reconciler) resolveIntegrityOptions(ctx context.Context, h *cluster.Handle, target sdktypes.PublishTarget) (deliverycentralized.IntegrityOptions, error) {
	opts := deliverycentralized.IntegrityOptions{}
	secretName := strings.TrimSpace(target.IntegritySigningSecret)
	if secretName == "" {
		return opts, nil
	}
	sec := &corev1.Secret{}
	if err := r.Client.Get(ctx, types.NamespacedName{Namespace: h.Namespace(), Name: secretName}, sec); err != nil {
		return opts, fmt.Errorf("integrity signing secret %q: %w", secretName, err)
	}
	signer, err := deliverycentralized.SignerFromSecretData(sec.Data)
	if err != nil {
		return opts, err
	}
	opts.Signer = signer
	return opts, nil
}

func resolveStorageCredentials(ctx context.Context, c client.Client, ns, secretName string) (string, string, error) {
	secretName = strings.TrimSpace(secretName)
	if secretName == "" {
		return "", "", nil
	}
	sec := &corev1.Secret{}
	if err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: secretName}, sec); err != nil {
		return "", "", fmt.Errorf("storage credentials %q: %w", secretName, err)
	}
	return string(sec.Data["username"]), string(sec.Data["password"]), nil
}

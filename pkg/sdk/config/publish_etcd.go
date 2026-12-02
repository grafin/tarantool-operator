package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	connect "github.com/tarantool/go-storage/v2/connect"

	"tarantool-operator/pkg/sdk/cluster"
	deliverycentralized "tarantool-operator/pkg/sdk/config/delivery/centralized"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// UsesEtcdConfig reports whether instances read config from etcd (managed or external).
func UsesEtcdConfig(h *cluster.Handle) bool {
	return publishMode(h) == PublishModeEtcd
}

// UsesTarantoolStorageConfig reports whether instances read config from config.storage.
func UsesTarantoolStorageConfig(h *cluster.Handle) bool {
	return publishMode(h) == PublishModeTarantool
}

func (r *Reconciler) resolveStorageDelivery(ctx context.Context, h *cluster.Handle) (deliverycentralized.Config, func(), error) {
	target := effectivePublishTarget(h)
	switch target.Mode {
	case PublishModeEtcd:
		return r.resolveEtcdDelivery(ctx, h, target)
	case PublishModeTarantool:
		return r.resolveTarantoolDelivery(ctx, h, target)
	default:
		return deliverycentralized.Config{}, nil, fmt.Errorf("resolve storage delivery: mode %q", target.Mode)
	}
}

func (r *Reconciler) resolveEtcdDelivery(ctx context.Context, h *cluster.Handle, target sdktypes.PublishTarget) (deliverycentralized.Config, func(), error) {
	endpoints := append([]string(nil), target.Endpoints...)
	if target.Managed || len(endpoints) == 0 {
		endpoints = etcdClientEndpoints(h)
	}
	if len(endpoints) == 0 {
		return deliverycentralized.Config{}, nil, fmt.Errorf("etcd publish: no endpoints (managed etcd not ready?)")
	}
	user, pass, err := resolveStorageCredentials(ctx, r.Client, h.Namespace(), target.CredentialsSecret)
	if err != nil {
		return deliverycentralized.Config{}, nil, err
	}
	d := deliverycentralized.ConfigFromPublishTarget(target, endpoints)
	d.Username = user
	d.Password = pass
	if strings.TrimSpace(target.TLSSecret) != "" {
		ssl, cleanup, err := loadStorageTLS(ctx, r.Client, h.Namespace(), target.TLSSecret)
		if err != nil {
			return deliverycentralized.Config{}, nil, err
		}
		d.SSL = ssl
		return d, cleanup, nil
	}
	return d, nil, nil
}

func (r *Reconciler) resolveTarantoolDelivery(ctx context.Context, h *cluster.Handle, target sdktypes.PublishTarget) (deliverycentralized.Config, func(), error) {
	endpoints := append([]string(nil), target.Endpoints...)
	if target.Managed || len(endpoints) == 0 {
		endpoints = configStorageClientEndpoints(h)
	}
	if len(endpoints) == 0 {
		return deliverycentralized.Config{}, nil, fmt.Errorf("config.storage publish: no endpoints (managed storage not ready?)")
	}
	user, pass, err := resolveStorageCredentials(ctx, r.Client, h.Namespace(), target.CredentialsSecret)
	if err != nil {
		return deliverycentralized.Config{}, nil, err
	}
	d := deliverycentralized.ConfigFromPublishTarget(target, endpoints)
	d.Username = user
	d.Password = pass
	return d, nil, nil
}

func loadStorageTLS(ctx context.Context, c client.Client, ns, secretName string) (connect.SSLConfig, func(), error) {
	sec := &corev1.Secret{}
	if err := c.Get(ctx, types.NamespacedName{Namespace: ns, Name: secretName}, sec); err != nil {
		if apierrors.IsNotFound(err) {
			return connect.SSLConfig{}, nil, fmt.Errorf("storage tls secret %q not found", secretName)
		}
		return connect.SSLConfig{}, nil, err
	}
	dir, err := os.MkdirTemp("", "tdb-storage-tls-*")
	if err != nil {
		return connect.SSLConfig{}, nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	write := func(name string, data []byte) (string, error) {
		if len(data) == 0 {
			return "", fmt.Errorf("storage tls secret %q missing %s", secretName, name)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return "", err
		}
		return path, nil
	}
	ca := sec.Data["ca.crt"]
	if len(ca) == 0 {
		ca = sec.Data["tls.crt"]
	}
	caPath, err := write("ca.crt", ca)
	if err != nil {
		cleanup()
		return connect.SSLConfig{}, nil, err
	}
	certPath, err := write("tls.crt", sec.Data["tls.crt"])
	if err != nil {
		cleanup()
		return connect.SSLConfig{}, nil, err
	}
	keyPath, err := write("tls.key", sec.Data["tls.key"])
	if err != nil {
		cleanup()
		return connect.SSLConfig{}, nil, err
	}
	return connect.SSLConfig{
		Enable:     true,
		CaFile:     caPath,
		CertFile:   certPath,
		KeyFile:    keyPath,
		VerifyHost: true,
		VerifyPeer: true,
	}, cleanup, nil
}

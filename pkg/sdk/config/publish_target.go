package config

import (
	"strings"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// PublishTargetFromConfigStorage maps product configStorage + TtCluster delivery into SDK publish target.
func PublishTargetFromConfigStorage(clusterName, configDeliveryType string, cs commonv1.ConfigStorageSpec) sdktypes.PublishTarget {
	out := sdktypes.PublishTarget{}
	if clusterName != "" {
		out.FileSecretName = clusterName + "-config"
	}
	if t := strings.TrimSpace(configDeliveryType); t != "" {
		out.Mode = t
	}
	switch {
	case cs.File != nil:
		out.Mode = "file"
	case cs.Etcd != nil:
		applyEtcdPublishTarget(&out, cs.Etcd)
	case cs.Tarantool != nil:
		applyTarantoolPublishTarget(&out, cs.Tarantool)
	}
	if out.Mode == "" {
		out.Mode = "file"
	}
	if out.Prefix == "" && clusterName != "" {
		out.Prefix = "/" + clusterName
	}
	applyIntegrityPublishTarget(&out, cs.Integrity)
	return out
}

func applyEtcdPublishTarget(out *sdktypes.PublishTarget, etcd *commonv1.EtcdConfigStorageSpec) {
	out.Mode = "etcd"
	if managed := etcd.Managed; managed != nil {
		out.Managed = true
	}
	if ext := etcd.External; ext != nil {
		out.Prefix = strings.TrimSpace(ext.Prefix)
		out.Endpoints = append([]string(nil), ext.Endpoints...)
		out.CredentialsSecret = strings.TrimSpace(ext.CredentialsSecret)
		if ext.TLS != nil && strings.TrimSpace(ext.TLS.ExistingSecret) != "" {
			out.TLSSecret = strings.TrimSpace(ext.TLS.ExistingSecret)
		}
	}
}

func applyTarantoolPublishTarget(out *sdktypes.PublishTarget, tarantool *commonv1.TarantoolConfigStorageSpec) {
	out.Mode = PublishModeTarantool
	if managed := tarantool.Managed; managed != nil {
		out.Managed = true
		if strings.TrimSpace(managed.Prefix) != "" {
			out.Prefix = strings.TrimSpace(managed.Prefix)
		}
	}
	if ext := tarantool.External; ext != nil {
		out.Prefix = strings.TrimSpace(ext.Prefix)
		out.Endpoints = append([]string(nil), ext.Endpoints...)
		out.CredentialsSecret = strings.TrimSpace(ext.CredentialsSecret)
	}
}

func applyIntegrityPublishTarget(out *sdktypes.PublishTarget, integrity *commonv1.IntegritySpec) {
	if integrity == nil || !integrity.Enabled {
		return
	}
	out.IntegrityEnabled = true
	out.IntegritySigningSecret = strings.TrimSpace(integrity.SigningSecret)
}

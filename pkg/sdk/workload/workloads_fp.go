package workload

import (
	"strconv"
	"strings"
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/platform"
)

// AnnotationWorkloadsApplied records the last successfully applied workloads fingerprint.
const AnnotationWorkloadsApplied = platform.AnnWorkloadsApplied

// WorkloadsFingerprint digests Spec fields that change Pod/PVC/Service desired state.
// Observed readiness is intentionally excluded.
// imDefault is the operator --instance-manager-image fallback (may be empty).
func WorkloadsFingerprint(h *cluster.Handle, imDefault string) string {
	if h == nil {
		return ""
	}
	fp := TopologyFingerprint(h)
	fp += ";img=" + resolveImage(h)
	fp += ";etcdImg=" + resolveEtcdImage(h)
	fp += ";wal=" + strconv.FormatBool(WalEnabled(h))
	fp += ";data=" + storageVolumeSize(h) + "/" + storageStorageClass(h)
	if WalEnabled(h) {
		fp += ";walVol=" + walVolumeSize(h) + "/" + walStorageClass(h)
	}
	fp += ";etcdVol=" + etcdVolumeSize(h) + "/" + etcdStorageClass(h)
	fp += ";tcm=" + strconv.Itoa(tcmReplicaCount(h))
	if v := resourcesFingerprint(storageResources(h)); v != "" {
		fp += ";storRes=" + v
	}
	if v := resourcesFingerprint(routerResources(h)); v != "" {
		fp += ";rtrRes=" + v
	}
	if v := resourcesFingerprint(etcdResources(h)); v != "" {
		fp += ";etcdRes=" + v
	}
	if v := allPodExtrasFingerprint(h); v != "" {
		fp += ";extras=" + v
	}
	if v := resourcesFingerprint(tcmResources(h)); v != "" {
		fp += ";tcmRes=" + v
	}
	if v := roleAnnotationsFingerprint(h); v != "" {
		fp += ";ann=" + v
	}
	tlsName := ServerTLSSecretName(h)
	if tlsName != "" {
		fp += ";tls=" + tlsName
	}
	if pwd := passwordSecretName(h); pwd != "" {
		fp += ";pwd=" + pwd
	}
	if img := InstanceManagerImage(imDefault); img != "" {
		fp += ";im=" + img
	}
	return fp
}

// WorkloadsApplied returns the annotation value from a successful ReconcileAll.
func WorkloadsApplied(h *cluster.Handle) string {
	if h == nil || h.Object.GetAnnotations() == nil {
		return ""
	}
	return h.Object.GetAnnotations()[AnnotationWorkloadsApplied]
}

// WorkloadsUnchanged reports desired workloads FP already applied on the CR.
func WorkloadsUnchanged(h *cluster.Handle, imDefault string) bool {
	want := WorkloadsFingerprint(h, imDefault)
	if want == "" {
		return false
	}
	return WorkloadsApplied(h) == want
}

func passwordSecretName(h *cluster.Handle) string {
	if n := strings.TrimSpace(h.Plat.Credentials.ClientSecretName); n != "" {
		return n
	}
	return CredentialsSecretName(h)
}

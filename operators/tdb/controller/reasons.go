package controller

import (
	"tarantool-operator/pkg/sdk/k8scheck"
)

// Stable Condition/Event reasons and single-line fix hints (Failure clarity).
// Reasons are a public contract: do not rename without updating docs/TROUBLESHOOTING.md.

const (
	ReasonInvalidSpec               = "InvalidSpec"
	ReasonInvalidConfig             = "InvalidConfig"
	ReasonUnknownMode               = "UnknownMode"
	ReasonReconcilePaused           = "ReconcilePaused"
	ReasonScaleDownBlocked          = "ScaleDownBlocked"
	ReasonUnusablePVC               = "UnusablePVC"
	ReasonRestoreFailed             = "RestoreFailed"
	ReasonRestoring                 = "Restoring"
	ReasonConfigPublishFailed       = "ConfigPublishFailed"
	ReasonPublishingConfig          = "PublishingConfig"
	ReasonBootstrapFailed           = "BootstrapFailed"
	ReasonBootstrapping             = "Bootstrapping"
	ReasonCNTDBError                = "CNTDBError"
	ReasonRebalanceFailed           = "RebalanceFailed"
	ReasonRebalancing               = "Rebalancing"
	ReasonSpacesFailed              = "SpacesFailed"
	ReasonDiscoverFailed            = "DiscoverFailed"
	ReasonDiscoveringPrimaries      = "DiscoveringPrimaries"
	ReasonBackupError               = "BackupError"
	ReasonHealthy                   = "Healthy"
	ReasonExternalReplicationFailed = "ExternalReplicationFailed"
	ReasonReplicaRecovery           = "ReplicaRecovery"
	ReasonConfigRestart             = "ConfigRestart"
	ReasonRollingImage              = "RollingImage"
	ReasonRollingWorkloads          = "RollingWorkloads"
	ReasonUpgrading                 = "Upgrading"
	ReasonWorkloadsIncomplete       = "WorkloadsIncomplete"
)

// fixCatalog maps Reason → one actionable next step (portal CTA / Message fix: suffix).
var fixCatalog = map[string]string{
	ReasonInvalidSpec:               "correct Spec (topology / passwordSecretRef) and re-apply",
	ReasonInvalidConfig:             "fix spec.config / config.global per status Message keypath; schema errors block publish",
	ReasonUnknownMode:               "set operator reconcile mode to cntdb",
	ReasonReconcilePaused:           "remove annotation tarantool.example.org/reconciliationLoop=disabled",
	ReasonScaleDownBlocked:          "set scaleDownPolicy=Force or annotation allow-scale-down=true (data risk) — docs/OPERATOR.md",
	ReasonUnusablePVC:               "peer Ready in shard → annotate pvc-replace=<pvc>; else spec.restore from backup — docs/BACKUP_RESTORE.md",
	ReasonRestoreFailed:             "S3 member Job: kubectl logs job/<status.restoreJob> + annotate restore-retry=<fingerprint>; post-restore passwords: kubectl logs -l tarantool.example.org/job=restore-creds — docs/BACKUP_RESTORE.md",
	ReasonConfigPublishFailed:       "kubectl get/logs jobs -l tarantool.example.org/job=config-publish; check etcd Ready",
	ReasonBootstrapFailed:           "kubectl get/logs jobs -l tarantool.example.org/job=bootstrap; check router Ready",
	ReasonCNTDBError:                "check passwordSecretRef Secret, TLS Secret, pods/pvc; if Message mentions storageClassName or tolerations — follow that fix; docs/TROUBLESHOOTING.md",
	ReasonRebalanceFailed:           "kubectl logs rebalance Job; WaitingHealthy rechecks pods — docs/TROUBLESHOOTING.md",
	ReasonSpacesFailed:              "kubectl logs spaces Job; only name/engine applied — indexes/grants not supported yet",
	ReasonDiscoverFailed:            "kubectl logs discover Job; ensure storage pods Ready and credentials Secret exists",
	ReasonBackupError:               "check spec.backup.destination + s3SecretRef; kubectl get cronjob; docs/BACKUP_RESTORE.md",
	ReasonExternalReplicationFailed: "kubectl logs job label job=ext-replication; check network to endpoints; docs/EXTERNAL_REPLICATION.md",
	ReasonReplicaRecovery:           "wait for recreate; for Lost PVC use pvc-replace or spec.restore — docs/TROUBLESHOOTING.md",
}

func fixFor(reason string) string {
	return fixCatalog[reason]
}

func failMessage(reason, detail string) string {
	msg, embedded := k8scheck.SplitFix(detail)
	if msg == "" {
		msg = detail
	}
	fix := fixFor(reason)
	if embedded != "" {
		fix = embedded
	}
	return withFix(msg, fix)
}

func withFix(msg, fix string) string {
	if fix == "" {
		return msg
	}
	return msg + " fix: " + fix
}

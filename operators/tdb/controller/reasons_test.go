package controller

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFixCatalog_AllReasonsHaveFix(t *testing.T) {
	t.Helper()
	reasons := []string{
		ReasonInvalidSpec,
		ReasonInvalidConfig,
		ReasonUnknownMode,
		ReasonReconcilePaused,
		ReasonScaleDownBlocked,
		ReasonUnusablePVC,
		ReasonRestoreFailed,
		ReasonConfigPublishFailed,
		ReasonBootstrapFailed,
		ReasonCNTDBError,
		ReasonRebalanceFailed,
		ReasonSpacesFailed,
		ReasonDiscoverFailed,
		ReasonBackupError,
		ReasonExternalReplicationFailed,
		ReasonReplicaRecovery,
	}
	for _, reason := range reasons {
		fix := fixFor(reason)
		require.NotEmptyf(t, fix, "fixCatalog missing entry for %q", reason)
	}
}

func TestFailMessage_AppendsFixHint(t *testing.T) {
	t.Helper()
	got := failMessage(ReasonInvalidSpec, "topology.replicas invalid")
	require.Contains(t, got, "topology.replicas invalid")
	require.Contains(t, got, "fix:")
	require.Contains(t, got, fixFor(ReasonInvalidSpec))
}

func TestFailMessage_PrefersEmbeddedFix(t *testing.T) {
	t.Helper()
	got := failMessage(ReasonInvalidSpec, "bad value; fix: use kubectl apply")
	require.Contains(t, got, "bad value")
	require.Contains(t, got, "use kubectl apply")
}

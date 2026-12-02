package addons

import tdbv1alpha1 "tarantool-operator/operators/tdb/api/v1alpha1"

func extReplReadyFromSpec(er *tdbv1alpha1.ExternalReplicationSpec, extReady bool) bool {
	if er == nil || !er.Enabled {
		return false
	}
	if tdbv1alpha1.ExtReplStrategyResolved(er) == tdbv1alpha1.ExtReplStrategyDeclareOnly {
		return true
	}
	return extReady
}

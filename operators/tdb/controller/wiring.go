package controller

import (
	tdbwiring "tarantool-operator/operators/tdb/internal/wiring"
	ttcontroller "tarantool-operator/operators/tt/controller"
)

// TtClusterWiring returns platform wiring for TDB multi-CR.
//
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbclusters/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbstorages,verbs=get;list;watch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbrouters,verbs=get;list;watch
func TtClusterWiring() ttcontroller.ClusterWiring {
	return tdbwiring.TtCluster()
}

// TtReplicasetWiring returns platform wiring for TDB TtReplicaset workloads.
//
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbstorages,verbs=get;list;watch
// +kubebuilder:rbac:groups=tarantool.example.org,resources=tdbrouters,verbs=get;list;watch
func TtReplicasetWiring() ttcontroller.ReplicasetWiring {
	return tdbwiring.TtReplicaset()
}

package controller

import (
	tcswiring "tarantool-operator/operators/tcs/internal/wiring"
	ttcontroller "tarantool-operator/operators/tt/controller"
)

// TtClusterWiring returns platform wiring for TCS multi-CR.
//
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsaggregators,verbs=get;list;watch
func TtClusterWiring() ttcontroller.ClusterWiring {
	return tcswiring.TtCluster()
}

// TtReplicasetWiring returns platform wiring for TCS TtReplicaset workloads.
//
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=columnstore.dataplatform.vk.team,resources=tcsaggregators,verbs=get;list;watch
func TtReplicasetWiring() ttcontroller.ReplicasetWiring {
	return tcswiring.TtReplicaset()
}

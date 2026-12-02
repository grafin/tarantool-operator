package controller

import (
	tqewiring "tarantool-operator/operators/tqe/internal/wiring"
	ttcontroller "tarantool-operator/operators/tt/controller"
)

// TtClusterWiring returns platform wiring for TQE multi-CR.
//
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqeclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqestorages,verbs=get;list;watch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqerouters,verbs=get;list;watch
func TtClusterWiring() ttcontroller.ClusterWiring {
	return tqewiring.TtCluster()
}

// TtReplicasetWiring returns platform wiring for TQE TtReplicaset workloads.
//
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqeclusters,verbs=get;list;watch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqestorages,verbs=get;list;watch
// +kubebuilder:rbac:groups=queue.dataplatform.vk.team,resources=tqerouters,verbs=get;list;watch
func TtReplicasetWiring() ttcontroller.ReplicasetWiring {
	return tqewiring.TtReplicaset()
}

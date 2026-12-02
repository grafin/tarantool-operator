package workload

import (
	"context"
	"fmt"

	"tarantool-operator/pkg/sdk/cluster"
)

// ReconcileCluster ensures cluster-wide workloads (credentials, etcd, config, services, PDBs, TCM).
// Per-replicaset Pod/PVC ensure uses ReplicasetEnsurer / ReconcileReplicaset (multi-CR).
func (r *Reconciler) ReconcileCluster(ctx context.Context, h *cluster.Handle) error {
	r.BeginWorkloadsPass()
	if err := r.ReconcileCredentials(ctx, h); err != nil {
		return fmt.Errorf("credentials: %w", err)
	}
	if err := r.ReconcileEtcd(ctx, h); err != nil {
		return fmt.Errorf("etcd: %w", err)
	}
	if err := r.ReconcileConfigStorage(ctx, h); err != nil {
		return fmt.Errorf("config-storage: %w", err)
	}
	if err := r.ReconcileClusterConfig(ctx, h); err != nil {
		return fmt.Errorf("configmap: %w", err)
	}
	if err := r.ReconcileManagedServices(ctx, h); err != nil {
		return fmt.Errorf("managed services: %w", err)
	}
	if err := r.ReconcilePDBs(ctx, h); err != nil {
		return fmt.Errorf("pdb: %w", err)
	}
	if err := r.ReconcileTCM(ctx, h); err != nil {
		return fmt.Errorf("tcm: %w", err)
	}
	return nil
}

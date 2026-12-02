package wiring

import (
	"context"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	tcsadapt "tarantool-operator/operators/tcs/adapt"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	ttcontroller "tarantool-operator/operators/tt/controller"
	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/workload"
	"tarantool-operator/pkg/sdk/workload/meta"
)

// TtReplicaset returns platform wiring for TCS TtReplicaset workloads.
func TtReplicaset() ttcontroller.ReplicasetWiring {
	return ttcontroller.ReplicasetWiring{Build: buildReplicaset}
}

func buildReplicaset(
	ctx context.Context,
	c client.Client,
	clusterCR *ttv2alpha1.TtCluster,
	rs *ttv2alpha1.TtReplicaset,
) (*cluster.Handle, string, workload.ReplicasetPersistence, error) {
	var product tcsv1.TcsCluster
	_ = c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.ClusterName}, &product)

	var aggregators []*tcsv1.TcsAggregator
	persist := workload.ReplicasetPersistence{}

	var agg tcsv1.TcsAggregator
	if err := c.Get(ctx, types.NamespacedName{Namespace: rs.Namespace, Name: rs.Spec.Group}, &agg); err != nil {
		if !apierrors.IsNotFound(err) {
			return nil, "", persist, err
		}
	} else {
		aggregators = []*tcsv1.TcsAggregator{&agg}
		persist = groupPersistence(&agg)
	}

	if rs.Spec.PodTemplate != nil {
		persist = ttcontroller.ApplyReplicasetPodTemplate(rs, persist)
	}

	h := tcsadapt.AggregateMultiCR(tcsadapt.MultiCRInput{
		Cluster:     clusterCR,
		Product:     optionalProduct(&product),
		Aggregators: aggregators,
		Replicasets: []ttv2alpha1.TtReplicaset{*rs},
	})
	return h, meta.RoleStorage, persist, nil
}

func optionalProduct(p *tcsv1.TcsCluster) *tcsv1.TcsCluster {
	if p == nil || p.Name == "" {
		return nil
	}
	return p
}

func groupPersistence(a *tcsv1.TcsAggregator) workload.ReplicasetPersistence {
	if a == nil {
		return workload.ReplicasetPersistence{}
	}
	return ttcontroller.GroupPersistenceFromCommon(a.Spec.Persistence, a.Spec.PodTemplate)
}

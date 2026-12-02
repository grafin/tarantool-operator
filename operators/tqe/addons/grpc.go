// Package addons holds TQE product steps after platform workloads (gRPC Producer/Consumer/PubSub).
package addons

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	sdkconfig "tarantool-operator/pkg/sdk/config"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// GRPC reconciles producer/consumer/pubsub StatefulSets + ConfigMaps + Services.
type GRPC struct {
	Client client.Client
	Scheme *runtime.Scheme
}

var _ sdktypes.AddonReconciler = (*GRPC)(nil)

// ReconcileAddons ensures gRPC workloads when the TqeCluster Spec.GRPC is set.
func (a *GRPC) ReconcileAddons(ctx context.Context, obj sdktypes.ClusterObject, plat sdktypes.PlatformSpec) (ctrl.Result, error) {
	cr, ok := obj.(*tqev1.TqeCluster)
	if !ok || cr == nil {
		return ctrl.Result{}, nil
	}
	return a.reconcileProduct(ctx, cr, plat)
}

func (a *GRPC) reconcileProduct(ctx context.Context, cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec) (ctrl.Result, error) {
	if cr.Spec.GRPC == nil {
		return ctrl.Result{}, a.deleteAll(ctx, cr)
	}
	grpc := cr.Spec.GRPC
	image := resolveImage(cr, grpc)

	if err := a.reconcileProducer(ctx, cr, plat, grpc, image); err != nil {
		return ctrl.Result{}, err
	}
	wantConsumers, err := a.reconcileConsumers(ctx, cr, plat, grpc, image)
	if err != nil {
		return ctrl.Result{}, err
	}
	if err := a.reconcilePubSub(ctx, cr, plat, grpc, image); err != nil {
		return ctrl.Result{}, err
	}
	if err := a.deleteStaleConsumers(ctx, cr, wantConsumers); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (a *GRPC) reconcileProducer(ctx context.Context, cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, image string) error {
	if grpc.ProducerReplicas > 0 {
		return a.ensureEndpoint(ctx, cr, plat, grpc, endpointDesire{
			Name: producerName(cr.Name), ConfigSecretName: producerConfigSecretName(cr.Name),
			Role: roleProducer, Replicas: grpc.ProducerReplicas, Image: image,
			InitWaitHost: fmt.Sprintf("%s-router-0-0.%s-router", cr.Name, cr.Name),
			ReadyNeedle:  needleProducerReady,
			LiveNeedle:   needleProducerReady,
		})
	}
	return a.deleteNamed(ctx, cr.Namespace, producerName(cr.Name), producerConfigSecretName(cr.Name))
}

func (a *GRPC) reconcileConsumers(ctx context.Context, cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, image string) (int, error) {
	shards := storageShards(plat)
	wantConsumers := ConsumerSTSCount(shards, int(grpc.ConsumerCapacity))
	consumerReplicas := grpc.ConsumerReplicas
	if consumerReplicas <= 0 && grpc.ConsumerCapacity > 0 {
		consumerReplicas = 1
	}
	if consumerReplicas <= 0 {
		return 0, nil
	}
	for i := 0; i < wantConsumers; i++ {
		if err := a.ensureEndpoint(ctx, cr, plat, grpc, endpointDesire{
			Name: consumerName(cr.Name, i), ConfigSecretName: consumerConfigSecretName(cr.Name, i),
			Role: roleConsumer, Replicas: consumerReplicas, Image: image,
			InitWaitHost: fmt.Sprintf("%s-storage-0-0.%s-storage-0", cr.Name, cr.Name),
			ReadyNeedle:  needleConsumerReady,
			LiveNeedle:   needleConsumerReady,
		}); err != nil {
			return 0, err
		}
	}
	return wantConsumers, nil
}

func (a *GRPC) reconcilePubSub(ctx context.Context, cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, image string) error {
	if !pubsubEnabled(grpc) {
		return a.deleteNamed(ctx, cr.Namespace, pubsubName(cr.Name), pubsubConfigSecretName(cr.Name))
	}
	reps := grpc.PubSub.Replicas
	if reps <= 0 {
		reps = 1
	}
	return a.ensureEndpoint(ctx, cr, plat, grpc, endpointDesire{
		Name: pubsubName(cr.Name), ConfigSecretName: pubsubConfigSecretName(cr.Name),
		Role: rolePubSub, Replicas: reps, Image: image,
		InitWaitHost: fmt.Sprintf("%s-storage-0-0.%s-storage-0", cr.Name, cr.Name),
		ReadyNeedle:  needleStartedOK,
		LiveNeedle:   needleStartedOK,
	})
}

func (a *GRPC) deleteStaleConsumers(ctx context.Context, cr *tqev1.TqeCluster, wantConsumers int) error {
	items, err := a.listConsumerSTS(ctx, cr)
	if err != nil {
		return err
	}
	for _, sts := range items {
		idx, ok := ConsumerSTSIndex(cr.Name, sts.Name)
		if !ok || idx < wantConsumers {
			continue
		}
		if err := a.deleteNamed(ctx, cr.Namespace, sts.Name, consumerConfigSecretName(cr.Name, idx)); err != nil {
			return err
		}
	}
	return nil
}

func (a *GRPC) listConsumerSTS(ctx context.Context, cr *tqev1.TqeCluster) ([]appsv1.StatefulSet, error) {
	var list appsv1.StatefulSetList
	err := a.Client.List(ctx, &list, client.InNamespace(cr.Namespace), client.MatchingLabels{
		tqev1.LabelInstance: cr.Name,
		tqev1.LabelRole:     roleConsumer,
	})
	return list.Items, err
}

type endpointDesire struct {
	Name, ConfigSecretName, Role, Image string
	Replicas                            int32
	InitWaitHost                        string
	ReadyNeedle, LiveNeedle             string
}

func (a *GRPC) ensureEndpoint(ctx context.Context, cr *tqev1.TqeCluster, plat sdktypes.PlatformSpec, grpc *tqev1.GRPCSpec, d endpointDesire) error {
	passwords, err := a.resolveGRPCPasswords(ctx, cr)
	if err != nil {
		return err
	}
	cfgYAML, err := RenderGRPCConfig(cr, plat, grpc, d.Role, passwords)
	if err != nil {
		return err
	}
	if err := a.ensureConfigSecret(ctx, cr, d.ConfigSecretName, cfgYAML); err != nil {
		return err
	}
	if err := a.ensureService(ctx, cr, d.Name, d.Role); err != nil {
		return err
	}
	return a.ensureSTS(ctx, cr, d)
}

func (a *GRPC) resolveGRPCPasswords(ctx context.Context, cr *tqev1.TqeCluster) (GRPCPasswords, error) {
	ref := passwordSecretRef(cr)
	if ref == nil {
		return GRPCPasswords{}, nil
	}
	pass, err := sdkconfig.ResolveSecretKey(ctx, a.Client, cr.Namespace, ref)
	if err != nil {
		return GRPCPasswords{}, err
	}
	return GRPCPasswords{Producer: pass, Consumer: pass}, nil
}

func (a *GRPC) ensureConfigSecret(ctx context.Context, cr *tqev1.TqeCluster, name, yaml string) error {
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cr.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, a.Client, sec, func() error {
		if err := controllerutil.SetControllerReference(cr, sec, a.Scheme); err != nil {
			return err
		}
		sec.Labels = map[string]string{
			tqev1.LabelAppName:  tqev1.LabelAppNameVal,
			tqev1.LabelInstance: cr.Name,
		}
		if sec.Data == nil {
			sec.Data = map[string][]byte{}
		}
		sec.Data[configSubPath] = []byte(yaml)
		return nil
	})
	return err
}

func (a *GRPC) ensureService(ctx context.Context, cr *tqev1.TqeCluster, name, role string) error {
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cr.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, a.Client, svc, func() error {
		if err := controllerutil.SetControllerReference(cr, svc, a.Scheme); err != nil {
			return err
		}
		svc.Labels = map[string]string{
			tqev1.LabelAppName:  tqev1.LabelAppNameVal,
			tqev1.LabelInstance: cr.Name,
			tqev1.LabelRole:     role,
		}
		svc.Spec.ClusterIP = corev1.ClusterIPNone
		svc.Spec.Selector = map[string]string{
			tqev1.LabelInstance: cr.Name,
			tqev1.LabelRole:     role,
		}
		svc.Spec.Ports = []corev1.ServicePort{
			{Name: "grpc", Port: tqev1.GRPCPort, TargetPort: intstr.FromString("grpc")},
			{Name: portMonitoring, Port: tqev1.GRPCMonitorPort, TargetPort: intstr.FromString(portMonitoring)},
		}
		return nil
	})
	return err
}

func (a *GRPC) ensureSTS(ctx context.Context, cr *tqev1.TqeCluster, d endpointDesire) error {
	grpc := cr.Spec.GRPC
	sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: d.Name, Namespace: cr.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, a.Client, sts, func() error {
		if err := controllerutil.SetControllerReference(cr, sts, a.Scheme); err != nil {
			return err
		}
		grpcSTSSpec(sts, cr, d)
		vols, mounts := grpcSTSVolumesMounts(grpc, d)
		sts.Spec.Template.Spec.InitContainers = grpcSTSInitContainers(d)
		sts.Spec.Template.Spec.Containers = []corev1.Container{grpcSTSMainContainer(grpc, d, mounts)}
		sts.Spec.Template.Spec.Volumes = vols
		return nil
	})
	return err
}

func (a *GRPC) deleteAll(ctx context.Context, cr *tqev1.TqeCluster) error {
	if err := a.deleteNamed(ctx, cr.Namespace, producerName(cr.Name), producerConfigSecretName(cr.Name)); err != nil {
		return err
	}
	if err := a.deleteNamed(ctx, cr.Namespace, pubsubName(cr.Name), pubsubConfigSecretName(cr.Name)); err != nil {
		return err
	}
	return a.deleteAllConsumers(ctx, cr)
}

func (a *GRPC) deleteAllConsumers(ctx context.Context, cr *tqev1.TqeCluster) error {
	items, err := a.listConsumerSTS(ctx, cr)
	if err != nil {
		return err
	}
	for _, sts := range items {
		idx, ok := ConsumerSTSIndex(cr.Name, sts.Name)
		if !ok {
			continue
		}
		if err := a.deleteNamed(ctx, cr.Namespace, sts.Name, consumerConfigSecretName(cr.Name, idx)); err != nil {
			return err
		}
	}
	return nil
}

func (a *GRPC) deleteNamed(ctx context.Context, ns, stsName, configSecretName string) error {
	for _, obj := range []client.Object{
		&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: stsName, Namespace: ns}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: stsName, Namespace: ns}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: configSecretName, Namespace: ns}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: configSecretName, Namespace: ns}},
	} {
		err := a.Client.Delete(ctx, obj)
		if err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

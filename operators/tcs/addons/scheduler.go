// Package addons holds TCS product steps (scheduler Deployment + ConfigMap).
package addons

import (
	"context"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	tcsh "tarantool-operator/operators/tcs/hooks"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdkmeta "tarantool-operator/pkg/sdk/meta"
	"tarantool-operator/pkg/sdk/placement"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

const (
	schedulerCMKey = "config-scheduler.yml"
	schedulerMount = "/config-scheduler.yml"
	schedulerVol   = "tcs-configmap-scheduler"
	roleScheduler  = "scheduler"
)

// Scheduler reconciles the TCS scheduler Deployment + ConfigMap.
type Scheduler struct {
	Client client.Client
	Scheme *runtime.Scheme
}

var _ sdktypes.AddonReconciler = (*Scheduler)(nil)

func (a *Scheduler) ReconcileAddons(ctx context.Context, obj sdktypes.ClusterObject, plat sdktypes.PlatformSpec) (ctrl.Result, error) {
	cr, ok := obj.(*tcsv1.TcsCluster)
	if !ok || cr == nil {
		return ctrl.Result{}, nil
	}
	return a.reconcileProduct(ctx, cr, plat)
}

func (a *Scheduler) reconcileProduct(ctx context.Context, cr *tcsv1.TcsCluster, plat sdktypes.PlatformSpec) (ctrl.Result, error) {
	name := fmt.Sprintf("%s-scheduler", cr.Name)
	cmName := fmt.Sprintf("%s-configmap-scheduler", cr.Name)
	spec := cr.Spec.Scheduler
	if spec == nil || (spec.Enabled != nil && !*spec.Enabled) {
		_ = a.deleteNamed(ctx, cr.Namespace, cmName, &corev1.ConfigMap{})
		_ = a.deleteNamed(ctx, cr.Namespace, name, &corev1.Service{})
		return ctrl.Result{}, a.deleteNamed(ctx, cr.Namespace, name, &appsv1.Deployment{})
	}
	replicas := spec.Replicas
	if replicas <= 0 {
		replicas = 1
	}
	port := spec.Port
	if port <= 0 {
		port = 9999
	}
	image, err := schedulerImage(spec.Image, plat.Images.App, tcsh.DefaultImage)
	if err != nil {
		return ctrl.Result{}, err
	}
	yaml := RenderSchedulerConfig(cr, plat, port)
	if err := a.ensureConfigMap(ctx, cr, cmName, yaml); err != nil {
		return ctrl.Result{}, err
	}
	if err := a.ensureService(ctx, cr, name, port); err != nil {
		return ctrl.Result{}, err
	}
	dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cr.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, a.Client, dep, func() error {
		if err := controllerutil.SetControllerReference(cr, dep, a.Scheme); err != nil {
			return err
		}
		dep.Labels = map[string]string{
			tcsv1.LabelAppName:  tcsv1.LabelAppNameVal,
			tcsv1.LabelInstance: cr.Name,
			tcsv1.LabelRole:     roleScheduler,
		}
		dep.Spec.Replicas = &replicas
		dep.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{
			tcsv1.LabelInstance: cr.Name,
			tcsv1.LabelRole:     roleScheduler,
		}}
		dep.Spec.Template.ObjectMeta.Labels = dep.Spec.Selector.MatchLabels
		dep.Spec.Template.Spec.Containers = []corev1.Container{{
			Name:    roleScheduler,
			Image:   image,
			Command: []string{tcsh.DefaultSchedulerBin},
			Args:    []string{"-c", schedulerMount},
			Ports:   []corev1.ContainerPort{{Name: "http", ContainerPort: port}},
			VolumeMounts: []corev1.VolumeMount{{
				Name: schedulerVol, MountPath: schedulerMount, SubPath: schedulerCMKey,
			}},
		}}
		dep.Spec.Template.Spec.Volumes = []corev1.Volume{{
			Name: schedulerVol,
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: cmName},
					Items:                []corev1.KeyToPath{{Key: schedulerCMKey, Path: schedulerCMKey}},
				},
			},
		}}
		placement.Apply(&dep.Spec.Template.Spec, plat, placement.RoleStorage)
		return nil
	})
	return ctrl.Result{}, err
}

// RenderSchedulerConfig builds config-scheduler.yml (chart-aligned).
func RenderSchedulerConfig(cr *tcsv1.TcsCluster, plat sdktypes.PlatformSpec, port int32) string {
	prefix := plat.Etcd.Prefix
	if prefix == "" {
		prefix = tcsh.DefaultEtcdPrefix
	}
	n := plat.Topology.EtcdCount
	if n <= 0 {
		n = 3
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("listen: 0.0.0.0:%d\n", port))
	b.WriteString("config_storage: etcd\n")
	b.WriteString("group: storages\n")
	b.WriteString("replicaset: replicaset-storage-0\n")
	b.WriteString("etcd:\n")
	b.WriteString("  prefix: " + prefix + "\n")
	b.WriteString("  endpoints:\n")
	headless := cr.Name + "-etcd-headless"
	for i := 0; i < n; i++ {
		ep := fmt.Sprintf("http://%s-etcd-%d.%s:%d", cr.Name, i, headless, sdkmeta.DefaultEtcdPort)
		b.WriteString("  - " + ep + "\n")
	}
	return b.String()
}

func (a *Scheduler) ensureService(ctx context.Context, cr *tcsv1.TcsCluster, name string, port int32) error {
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cr.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, a.Client, svc, func() error {
		if err := controllerutil.SetControllerReference(cr, svc, a.Scheme); err != nil {
			return err
		}
		svc.Labels = map[string]string{
			tcsv1.LabelAppName:  tcsv1.LabelAppNameVal,
			tcsv1.LabelInstance: cr.Name,
			tcsv1.LabelRole:     roleScheduler,
		}
		svc.Spec.Selector = map[string]string{
			tcsv1.LabelInstance: cr.Name,
			tcsv1.LabelRole:     roleScheduler,
		}
		svc.Spec.Ports = []corev1.ServicePort{{
			Name:       "http",
			Port:       port,
			TargetPort: intstr.FromString("http"),
		}}
		return nil
	})
	return err
}

func (a *Scheduler) ensureConfigMap(ctx context.Context, cr *tcsv1.TcsCluster, name, yaml string) error {
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: cr.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, a.Client, cm, func() error {
		if err := controllerutil.SetControllerReference(cr, cm, a.Scheme); err != nil {
			return err
		}
		cm.Labels = map[string]string{
			tcsv1.LabelAppName:  tcsv1.LabelAppNameVal,
			tcsv1.LabelInstance: cr.Name,
		}
		cm.Data = map[string]string{schedulerCMKey: yaml}
		return nil
	})
	return err
}

func schedulerImage(img *commonv1.ImageSpec, platformImage, defaultImage string) (string, error) {
	if img != nil && img.Repository != "" {
		out := img.Repository
		if img.Tag != "" {
			out += ":" + img.Tag
		}
		return out, nil
	}
	if platformImage != "" {
		return platformImage, nil
	}
	if defaultImage != "" {
		return defaultImage, nil
	}
	return "", fmt.Errorf("scheduler: image.repository or platform default required")
}

func (a *Scheduler) deleteNamed(ctx context.Context, ns, name string, proto client.Object) error {
	proto.SetNamespace(ns)
	proto.SetName(name)
	err := a.Client.Get(ctx, types.NamespacedName{Namespace: ns, Name: name}, proto)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return a.Client.Delete(ctx, proto)
}

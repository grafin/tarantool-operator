package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"os"
	"strings"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	tqeadapt "tarantool-operator/operators/tqe/adapt"
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	"tarantool-operator/operators/tqe/controller"
	tqewebhook "tarantool-operator/operators/tqe/webhook"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	ttcontroller "tarantool-operator/operators/tt/controller"
	"tarantool-operator/pkg/sdk/edition"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(tqev1.AddToScheme(scheme))
	utilruntime.Must(ttv2alpha1.AddToScheme(scheme))
}

func main() {
	var metricsAddr, probeAddr, jobsImage, imImage string
	var enableLeaderElection, enableWebhook, enableHTTP2 bool
	var shardParallelism int
	zapOpts := zap.Options{Development: false}
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "metrics bind address")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "health probe bind address")
	flag.BoolVar(&enableLeaderElection, "leader-elect", true, "enable leader election")
	flag.BoolVar(&enableWebhook, "webhook-enabled", false, "enable validating admission webhook server")
	flag.BoolVar(&enableHTTP2, "enable-http2", false, "enable HTTP/2 for webhook server")
	flag.StringVar(&jobsImage, "jobs-image", "", "default image for tt Jobs (env TQE_JOBS_IMAGE)")
	flag.StringVar(&imImage, "instance-manager-image", "", "image with /tdb-im for storage/router pods")
	flag.IntVar(&shardParallelism, "shard-parallelism", 4, "max concurrent storage-shard workers per reconcile")
	zapOpts.BindFlags(flag.CommandLine)
	flag.Parse()
	if strings.TrimSpace(jobsImage) == "" {
		jobsImage = strings.TrimSpace(os.Getenv("TQE_JOBS_IMAGE"))
	}
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&zapOpts)))

	tlsOpts := []func(*tls.Config){}
	if !enableHTTP2 {
		tlsOpts = append(tlsOpts, func(c *tls.Config) { c.NextProtos = []string{"http/1.1"} })
	}
	tlsOpts = append(tlsOpts, func(c *tls.Config) { c.MinVersion = tls.VersionTLS12 })

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: metricsAddr},
		WebhookServer:          webhook.NewServer(webhook.Options{Port: 9443, TLSOpts: tlsOpts}),
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "tqe-operator.tarantool.example.org",
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}
	ctx := ctrl.SetupSignalHandler()
	if err := setupReconcilers(ctx, mgr, jobsImage, imImage, shardParallelism); err != nil {
		setupLog.Error(err, "unable to create controllers")
		os.Exit(1)
	}
	if enableWebhook {
		dec := admission.NewDecoder(mgr.GetScheme())
		mgr.GetWebhookServer().Register("/validate-queue-dataplatform-vk-team-v1alpha1-tqecluster", &admission.Webhook{
			Handler: tqewebhook.NewTqeClusterValidator(dec),
		})
	}
	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		setupLog.Error(err, "healthz")
		os.Exit(1)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		setupLog.Error(err, "readyz")
		os.Exit(1)
	}
	setupLog.Info("starting tqe-manager", "webhook", enableWebhook)
	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "manager stopped")
		os.Exit(1)
	}
}

func setupReconcilers(ctx context.Context, mgr ctrl.Manager, jobsImage, imImage string, _ int) error {
	reg := edition.NewRegistry(edition.CE, mgr.GetClient())
	if err := ttcontroller.EnsureTtReplicasetClusterIndex(ctx, mgr); err != nil {
		return fmt.Errorf("TtReplicaset index: %w", err)
	}
	wiring := ttcontroller.MergeWiring(ttcontroller.ProductWiring{
		ID:     tqeadapt.ProductTQE,
		Wiring: controller.TtClusterWiring(),
	})
	pipeline := ttcontroller.ClusterPipelineRunner{
		Client:                      mgr.GetClient(),
		Scheme:                      mgr.GetScheme(),
		Edition:                     reg,
		Wiring:                      wiring,
		DefaultJobsImage:            jobsImage,
		DefaultInstanceManagerImage: imImage,
	}
	if err := (&controller.TqeClusterReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(ctx, mgr); err != nil {
		return err
	}
	if err := (&controller.TqeStorageReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(ctx, mgr); err != nil {
		return err
	}
	if err := (&controller.TqeRoutersReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}).SetupWithManager(ctx, mgr); err != nil {
		return err
	}
	ops := controller.NewOpsReconciler(mgr, jobsImage)
	if err := (&controller.TqeBackupReconciler{OpsReconciler: ops}).SetupWithManager(ctx, mgr); err != nil {
		return fmt.Errorf("TqeBackup: %w", err)
	}
	if err := (&controller.TqeRestoreReconciler{OpsReconciler: ops}).SetupWithManager(ctx, mgr); err != nil {
		return fmt.Errorf("TqeRestore: %w", err)
	}
	if err := (&ttcontroller.TtClusterReconciler{
		Client:                      mgr.GetClient(),
		Scheme:                      mgr.GetScheme(),
		Edition:                     reg,
		Pipeline:                    pipeline,
		DefaultJobsImage:            jobsImage,
		DefaultInstanceManagerImage: imImage,
		ManagedProduct:              "tqe",
	}).SetupWithManager(ctx, mgr); err != nil {
		return err
	}
	return (&ttcontroller.TtReplicasetReconciler{
		Client:                      mgr.GetClient(),
		Scheme:                      mgr.GetScheme(),
		DefaultInstanceManagerImage: imImage,
		ManagedProduct:              "tqe",
		Wiring:                      controller.TtReplicasetWiring(),
	}).SetupWithManager(ctx, mgr)
}

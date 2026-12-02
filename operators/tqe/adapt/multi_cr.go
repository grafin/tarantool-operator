package adapt

import (
	"strings"

	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	tqeh "tarantool-operator/operators/tqe/hooks"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

const (
	// AnnotationProduct marks TtCluster as TQE-managed for aggregate/pipeline.
	AnnotationProduct = "queue.dataplatform.vk.team/product"
	ProductTQE        = "tqe"
)

// MultiCRInput is the CR graph for one TQE cluster.
type MultiCRInput struct {
	Cluster     *ttv2alpha1.TtCluster
	Product     *tqev1.TqeCluster
	Storages    []*tqev1.TqeStorage
	Routers     []*tqev1.TqeRouters
	Replicasets []ttv2alpha1.TtReplicaset
}

// AggregateMultiCR maps TQE multi-CR graph into a single SDK Handle.
func AggregateMultiCR(in MultiCRInput) *cluster.Handle {
	if in.Cluster == nil {
		return nil
	}
	cfg := configDesireFromMultiCR(in)
	plat := platformSpecFromMultiCR(in)
	hooks := tqeh.Hooks{}
	ext := tqeh.Extensions{}
	if in.Product != nil {
		hooks.Queues = append([]tqev1.QueueSpec(nil), in.Product.Spec.Queues...)
		if in.Product.Spec.GRPC != nil {
			ext.GRPC = *in.Product.Spec.GRPC
		}
	}
	if eu := hooks.ExtraUsers(); len(eu) > 0 {
		plat.Credentials.ExtraUsers = eu
		wireTQEExtraUserSecrets(&plat)
	}
	return &cluster.Handle{
		Object: in.Cluster,
		Plat:   plat,
		Config: cfg,
		Ops:    opsDesireFromMultiCR(in),
		Hooks:  hooks,
		Labels: LabelScheme(),
		Mutator: &sdkadapt.AppCommandMutator{
			Default: tqeh.DefaultAppCommand,
			AllowedRoles: map[string]struct{}{
				sdktypes.RoleStorage: {},
				sdktypes.RoleRouter:  {},
			},
		},
		Product: ext,
	}
}

func platformSpecFromMultiCR(in MultiCRInput) sdktypes.PlatformSpec {
	topo := sdkadapt.TopologyFromNativeConfig(productNativeConfig(in.Product), sdkadapt.DefaultTopologyHA())
	plat := sdkadapt.PlatformFromTopology(topo, nil)
	if in.Product == nil {
		return plat
	}
	clusterName := ""
	if in.Cluster != nil {
		clusterName = in.Cluster.Name
	}
	sdkadapt.ApplyProductPlatform(&plat, sdkadapt.ProductPlatformInput{
		ClusterName:   clusterName,
		Image:         in.Product.Spec.Image,
		JobsImage:     in.Product.Spec.JobsImage,
		ConfigStorage: in.Product.Spec.ConfigStorage,
		TLS:           in.Product.Spec.TLS,
		TrustBundle:   in.Product.Spec.TrustBundle,
		CredSecret:    in.Product.Spec.CredentialsSecret,
		ClientUser:    tqeh.ProducerUser,
		Annotations:   in.Product.Annotations,
	})
	return plat
}

func opsDesireFromMultiCR(in MultiCRInput) sdktypes.OpsDesire {
	var ops sdktypes.OpsDesire
	if in.Product == nil || in.Product.Spec.Backup == nil {
		return ops
	}
	b := in.Product.Spec.Backup
	ops.Backup = sdkadapt.ScheduledBackupSpec(sdkadapt.ScheduledBackupInput{
		Enabled:     b.Enabled,
		Schedule:    b.Schedule,
		Destination: b.Destination,
		S3SecretRef: b.S3SecretRef,
		Retention:   b.Retention,
	})
	return ops
}

func productNativeConfig(product *tqev1.TqeCluster) *commonv1.NativeConfig {
	if product == nil {
		return nil
	}
	return product.Spec.Config
}

func wireTQEExtraUserSecrets(plat *sdktypes.PlatformSpec) {
	clientSec := strings.TrimSpace(plat.Credentials.ClientSecretName)
	if clientSec == "" {
		return
	}
	consumerSec := strings.TrimSuffix(clientSec, "-client-password") + "-consumer-password"
	for i := range plat.Credentials.ExtraUsers {
		if plat.Credentials.ExtraUsers[i].Name != tqeh.ConsumerUser {
			continue
		}
		if plat.Credentials.ExtraUsers[i].PasswordSecretName == "" {
			plat.Credentials.ExtraUsers[i].PasswordSecretName = consumerSec
		}
	}
}

func configDesireFromMultiCR(in MultiCRInput) sdktypes.ConfigDesire {
	groups := make([]sdkadapt.NamedNativeConfig, 0, len(in.Storages))
	for _, s := range in.Storages {
		if s != nil {
			groups = append(groups, sdkadapt.NamedNativeConfig{Name: s.Name, Config: s.Spec.Config})
		}
	}
	var spec tqev1.TqeClusterSpec
	if in.Product != nil {
		spec = in.Product.Spec
	}
	return sdkadapt.BuildConfigDesire(sdkadapt.ConfigDesireInput{
		BootstrapEnabled: true,
		Cluster:          in.Cluster,
		ProductConfig:    spec.Config,
		Groups:           groups,
		Replicasets:      in.Replicasets,
		ConfigStorage:    spec.ConfigStorage,
	})
}

package adapt

import (
	"encoding/json"
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/runtime"
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	tcsh "tarantool-operator/operators/tcs/hooks"
	ttv2alpha1 "tarantool-operator/operators/tt/api/v2alpha1"
	sdkadapt "tarantool-operator/pkg/sdk/adapt"
	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	"tarantool-operator/pkg/sdk/cluster"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

const (
	// AnnotationProduct marks TtCluster as TCS-managed for aggregate/pipeline.
	AnnotationProduct = "columnstore.dataplatform.vk.team/product"
	ProductTCS        = "tcs"
)

// MultiCRInput is the CR graph for one TCS cluster.
type MultiCRInput struct {
	Cluster     *ttv2alpha1.TtCluster
	Product     *tcsv1.TcsCluster
	Aggregators []*tcsv1.TcsAggregator
	Replicasets []ttv2alpha1.TtReplicaset
}

// AggregateMultiCR maps TCS multi-CR graph into a single SDK Handle.
func AggregateMultiCR(in MultiCRInput) *cluster.Handle {
	if in.Cluster == nil {
		return nil
	}
	cfg := configDesireFromMultiCR(in)
	plat := platformSpecFromMultiCR(in)
	cmd := tcsh.DefaultCommand
	ext := tcsh.Extensions{Command: cmd}
	hooks := tcsh.Hooks{}
	if in.Product != nil {
		if c := strings.TrimSpace(in.Product.Spec.Command); c != "" {
			cmd = c
			ext.Command = c
		}
		if in.Product.Spec.Scheduler != nil {
			ext.Scheduler = *in.Product.Spec.Scheduler
		}
		hooks.AggregatorSchema = decodeSchema(in.Product.Spec.AggregatorSchema)
	}
	if eu := hooks.ExtraUsers(); len(eu) > 0 {
		plat.Credentials.ExtraUsers = eu
		wireTCSExtraUserSecrets(&plat)
	}
	return &cluster.Handle{
		Object: in.Cluster,
		Plat:   plat,
		Config: cfg,
		Ops:    opsDesireFromMultiCR(in),
		Hooks:  hooks,
		Labels: LabelScheme(),
		Mutator: &sdkadapt.AppCommandMutator{
			Command: cmd,
			AllowedRoles: map[string]struct{}{
				sdktypes.RoleStorage: {},
			},
		},
		Product: ext,
	}
}

func platformSpecFromMultiCR(in MultiCRInput) sdktypes.PlatformSpec {
	topo := sdkadapt.TopologyFromNativeConfig(productNativeConfig(in.Product), sdkadapt.DefaultTopologyStorageOnly())
	routerOff := false
	plat := sdkadapt.PlatformFromTopology(topo, &routerOff)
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

func productNativeConfig(product *tcsv1.TcsCluster) *commonv1.NativeConfig {
	if product == nil {
		return nil
	}
	return product.Spec.Config
}

func configDesireFromMultiCR(in MultiCRInput) sdktypes.ConfigDesire {
	groups := make([]sdkadapt.NamedNativeConfig, 0, len(in.Aggregators))
	for _, a := range in.Aggregators {
		if a != nil {
			groups = append(groups, sdkadapt.NamedNativeConfig{Name: a.Name, Config: a.Spec.Config})
		}
	}
	manualLeaders := map[string]string(nil)
	var spec tcsv1.TcsClusterSpec
	if in.Product != nil {
		spec = in.Product.Spec
		manualLeaders = spec.ManualLeaders
	}
	if len(manualLeaders) == 0 {
		manualLeaders = defaultManualLeaders(in)
	}
	return sdkadapt.BuildConfigDesire(sdkadapt.ConfigDesireInput{
		BootstrapEnabled: true,
		ManualLeaders:    manualLeaders,
		Cluster:          in.Cluster,
		ProductConfig:    spec.Config,
		Groups:           groups,
		Replicasets:      in.Replicasets,
		ConfigStorage:    spec.ConfigStorage,
	})
}

func defaultManualLeaders(in MultiCRInput) map[string]string {
	name := "cluster"
	shards := 1
	if in.Cluster != nil && strings.TrimSpace(in.Cluster.Name) != "" {
		name = in.Cluster.Name
	}
	for _, a := range in.Aggregators {
		if a != nil && a.Spec.Replicasets > 0 {
			shards = int(a.Spec.Replicasets)
			break
		}
	}
	out := make(map[string]string, shards)
	for s := 0; s < shards; s++ {
		rs := fmt.Sprintf("storages/replicaset-storage-%d", s)
		out[rs] = fmt.Sprintf("%s-storage-%d-0", name, s)
	}
	return out
}

func decodeSchema(raw *runtime.RawExtension) map[string]any {
	if raw == nil || len(raw.Raw) == 0 {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw.Raw, &out); err != nil {
		return nil
	}
	return out
}

func wireTCSExtraUserSecrets(plat *sdktypes.PlatformSpec) {
	clientSec := strings.TrimSpace(plat.Credentials.ClientSecretName)
	if clientSec == "" {
		return
	}
	for i := range plat.Credentials.ExtraUsers {
		if plat.Credentials.ExtraUsers[i].Name != tcsh.ReplicatorUser {
			continue
		}
		if plat.Credentials.ExtraUsers[i].PasswordSecretName == "" {
			plat.Credentials.ExtraUsers[i].PasswordSecretName = clientSec
		}
	}
}

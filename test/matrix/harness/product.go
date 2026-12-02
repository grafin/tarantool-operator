//go:build matrix

package harness

import (
	"fmt"
	"os"
	"strings"
)

// ManagerBin is a go build output copied into the operator image.
type ManagerBin struct {
	Out string
	Pkg string
}

// Product describes one matrix product (tdb / tnt / tqe / tcs).
type Product struct {
	Name                   string
	NSPrefix               string
	ClusterChart           string
	OperatorChart          string
	OperatorNS             string
	OperatorRelease        string
	ManagerBins            []ManagerBin
	Entrypoint             string
	ExtraDockerCopy        []string
	CRKind                 string
	RestoreCRKind          string
	RoleLabel              string
	AnnotationDomain       string
	PVCReplaceAnn          string
	RestoreFPAnn           string
	ValuesDir              string
	BaseTmpl               string
	AppImageRepo           string
	AppTag                 string
	OperatorImage          string
	WebhookEnabled         bool
	WebhookValidate        string
	WebhookMutate          string
	SecretNamespacesRBAC   bool
	TTPath                 string
	TLSSpecJSONPath        string
	OperatorDeploySelector string
	JobsImage              string
	EtcdRepo               string
	EtcdTag                string
}

// OperatorEdition returns matrix operator edition (ce|ee); default ce.
func OperatorEdition() string {
	return envOr("MATRIX_OPERATOR_EDITION", "ce")
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func img(reg, repo, tag string) string {
	return reg + "/" + repo + ":" + tag
}

var (
	registry = envOr("REGISTRY", "push-stage-public-registry.infra.devmail.ru")
	prefix   = envOr("IMAGE_PATH_PREFIX", "infra/paas/data-platform/data-images")

	jobsRepo  = envOr("JOBS_REPO", prefix+"/tarantool-tt-2.14.0-redos8")
	jobsTag   = envOr("JOBS_TAG", "v0.1.0")
	jobsImage = envOr("JOBS_IMAGE", img(registry, jobsRepo, jobsTag))

	etcdRepo  = envOr("ETCD_REPO", prefix+"/etcd-3.5.15-redos8")
	etcdTag   = envOr("ETCD_TAG", "v0.1.0")
	etcdImage = envOr("ETCD_IMAGE", img(registry, etcdRepo, etcdTag))

	appRegistry = envOr("APP_REGISTRY", "registry-gitlab.corp.mail.ru")
)

// PlatformAnnotationDomain is the shared operator label/annotation prefix for all products.
const PlatformAnnotationDomain = "tarantool.example.org"

func platformProductFields() (domain, roleLabel, pvcReplace, restoreFP string) {
	domain = PlatformAnnotationDomain
	return domain, domain + "/role", domain + "/pvc-replace", domain + "/restore-fingerprint"
}

func ProductTDB() Product {
	operatorRepo := envOr("OPERATOR_REPO", prefix+"/tarantooldb-operator-0.1.0-redos8")
	operatorTag := envOr("OPERATOR_TAG", "v0.1.0")
	operatorImage := envOr("OPERATOR_IMAGE", img(registry, operatorRepo, operatorTag))

	appRepo := envOr("APP_REPO", "tarantool/tdb/tarantooldb/tarantooldb")
	appTag := envOr("APP_TAG", "3.2.0")
	appImageRepository := envOr("APP_IMAGE_REPOSITORY", appRegistry+"/"+appRepo)

	domain, roleLabel, pvcReplace, restoreFP := platformProductFields()
	return Product{
		Name:            "tdb",
		NSPrefix:        "tdb-mx",
		ClusterChart:    "charts/tarantooldb",
		OperatorChart:   "charts/tdb-operator",
		OperatorNS:      envOr("OP_NS", "tdb-system"),
		OperatorRelease: envOr("OP_RELEASE", "tdb-op"),
		ManagerBins: []ManagerBin{
			{Out: "manager", Pkg: "./cmd/manager"},
			{Out: "tdb-im", Pkg: "./cmd/instance-manager"},
		},
		Entrypoint:             "/manager",
		ExtraDockerCopy:        nil,
		CRKind:                 "tdbcluster",
		RestoreCRKind:          "tdbrestore",
		RoleLabel:              roleLabel,
		AnnotationDomain:       domain,
		PVCReplaceAnn:          pvcReplace,
		RestoreFPAnn:           restoreFP,
		ValuesDir:              "test/matrix/tdb/values",
		BaseTmpl:               "base-cluster.yaml.tmpl",
		AppImageRepo:           appImageRepository,
		AppTag:                 appTag,
		OperatorImage:          operatorImage,
		WebhookEnabled:         true,
		WebhookValidate:        "tdb-operator-validate",
		WebhookMutate:          "tdb-operator-mutate",
		SecretNamespacesRBAC:   true,
		TTPath:                 "/app/tarantooldb/tt",
		TLSSpecJSONPath:        `{.spec.tls.enabled}`,
		OperatorDeploySelector: "app.kubernetes.io/name=tdb-operator",
		JobsImage:              jobsImage,
		EtcdRepo:               etcdRepo,
		EtcdTag:                etcdTag,
	}
}

// ProductTNT returns the plain Tarantool matrix product (charts/tarantool-sample).
// Same Kind + tdb-operator as ProductTDB; empty application roles and etcd prefix /tnt.
func ProductTNT() Product {
	p := ProductTDB()
	p.Name = "tnt"
	p.NSPrefix = "tnt-mx"
	p.ClusterChart = "charts/tarantool-sample"
	p.ValuesDir = "test/matrix/tnt/values"
	// Same operator install as TDB (shared secretNamespaces via OperatorNS/Release).
	p.OperatorNS = envOr("OP_NS", p.OperatorNS)
	p.OperatorRelease = envOr("OP_RELEASE", p.OperatorRelease)
	if v := envOr("TNT_APP_IMAGE_REPOSITORY", ""); v != "" {
		p.AppImageRepo = v
	}
	if v := envOr("TNT_APP_TAG", ""); v != "" {
		p.AppTag = v
	}
	return p
}

func ProductTQE() Product {
	operatorRepo := envOr("TQE_OPERATOR_REPO", prefix+"/tqe-operator-0.1.0-redos8")
	operatorTag := envOr("TQE_OPERATOR_TAG", "v0.1.0")
	operatorImage := envOr("TQE_OPERATOR_IMAGE", img(registry, operatorRepo, operatorTag))

	// Latest EE queue app lives under CDC registry (message-queue-ee), not tarantool/tqe/message-queue.
	appImageRepository := envOr("TQE_APP_IMAGE_REPOSITORY", appRegistry+"/tarantool/cdc/v9/tarantool-cdc/message-queue-ee")
	appTag := envOr("TQE_APP_TAG", "v3.6.0-matrix")

	domain, roleLabel, pvcReplace, restoreFP := platformProductFields()
	return Product{
		Name:            "tqe",
		NSPrefix:        "tqe-mx",
		ClusterChart:    "charts/tarantool-queue",
		OperatorChart:   "charts/tqe-operator",
		OperatorNS:      envOr("TQE_OP_NS", "tqe-system"),
		OperatorRelease: envOr("TQE_OP_RELEASE", "tqe-op"),
		ManagerBins: []ManagerBin{
			{Out: "tqe-manager", Pkg: "./cmd/tqe-manager"},
			{Out: "tdb-im", Pkg: "./cmd/instance-manager"},
		},
		Entrypoint:           "/tqe-manager",
		CRKind:               "tqecluster",
		RestoreCRKind:        "tqerestore",
		RoleLabel:            roleLabel,
		AnnotationDomain:     domain,
		PVCReplaceAnn:        pvcReplace,
		RestoreFPAnn:         restoreFP,
		ValuesDir:            "test/matrix/tqe/values",
		BaseTmpl:             "base-cluster.yaml.tmpl",
		AppImageRepo:         appImageRepository,
		AppTag:               appTag,
		OperatorImage:        operatorImage,
		WebhookEnabled:       false,
		WebhookValidate:      "tqe-operator-validate",
		WebhookMutate:        "tqe-operator-mutate",
		SecretNamespacesRBAC: false,
		TTPath:               "/message-queue-ee/tt",
		JobsImage:            jobsImage,
		EtcdRepo:             etcdRepo,
		EtcdTag:              etcdTag,
	}
}

func ProductTCS() Product {
	operatorRepo := envOr("TCS_OPERATOR_REPO", prefix+"/tcs-operator-0.1.0-redos8")
	operatorTag := envOr("TCS_OPERATOR_TAG", "v0.1.0")
	operatorImage := envOr("TCS_OPERATOR_IMAGE", img(registry, operatorRepo, operatorTag))

	appImageRepository := envOr("TCS_APP_IMAGE_REPOSITORY", appRegistry+"/tarantool/tcs/tcs/tarantool_column_store")
	// 1.3.1-matrix: default on amd64; override TCS_APP_TAG=0.32.0-matrix for qemu/arm64 smoke.
	appTag := envOr("TCS_APP_TAG", "1.3.1-matrix")

	domain, roleLabel, pvcReplace, restoreFP := platformProductFields()
	return Product{
		Name:            "tcs",
		NSPrefix:        "tcs-mx",
		ClusterChart:    "charts/tarantool-columnstore",
		OperatorChart:   "charts/tcs-operator",
		OperatorNS:      envOr("TCS_OP_NS", "tcs-system"),
		OperatorRelease: envOr("TCS_OP_RELEASE", "tcs-op"),
		ManagerBins: []ManagerBin{
			{Out: "tcs-manager", Pkg: "./cmd/tcs-manager"},
			{Out: "tdb-im", Pkg: "./cmd/instance-manager"},
		},
		Entrypoint:             "/tcs-manager",
		CRKind:                 "tcscluster",
		RestoreCRKind:          "tcsrestore",
		RoleLabel:              roleLabel,
		AnnotationDomain:       domain,
		PVCReplaceAnn:          pvcReplace,
		RestoreFPAnn:           restoreFP,
		ValuesDir:              "test/matrix/tcs/values",
		BaseTmpl:               "base-cluster.yaml.tmpl",
		AppImageRepo:           appImageRepository,
		AppTag:                 appTag,
		OperatorImage:          operatorImage,
		WebhookEnabled:         false,
		WebhookValidate:        "tcs-operator-validate",
		WebhookMutate:          "tcs-operator-mutate",
		SecretNamespacesRBAC:   false,
		TTPath:                 "/sdk/tt",
		TLSSpecJSONPath:        `{.spec.tls.enabled}`,
		OperatorDeploySelector: "app.kubernetes.io/name=tcs-operator",
		JobsImage:              jobsImage,
		EtcdRepo:               etcdRepo,
		EtcdTag:                etcdTag,
	}
}

// HelmAnnotSet returns a helm --set fragment for an annotation key under AnnotationDomain.
func (p Product) HelmAnnotSet(suffix, value string) string {
	key := p.AnnotationDomain + "/" + suffix
	escaped := strings.ReplaceAll(key, ".", `\.`)
	return fmt.Sprintf("annotations.%s=%s", escaped, value)
}

func (p Product) RestoreFPJSONPath() string {
	return `{.metadata.annotations.` + jsonPathAnnotKey(p.RestoreFPAnn) + `}`
}

func (p Product) PVCReplaceJSONPath() string {
	return `{.metadata.annotations.` + jsonPathAnnotKey(p.PVCReplaceAnn) + `}`
}

func jsonPathAnnotKey(full string) string {
	return strings.ReplaceAll(full, ".", `\.`)
}

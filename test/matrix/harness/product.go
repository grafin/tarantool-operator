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

// Product describes one matrix product (tdb / tnt).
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

	appRegistry = envOr("APP_REGISTRY", "registry-gitlab.corp.mail.ru")
)

// PlatformAnnotationDomain is the shared operator label/annotation prefix for all products.
const PlatformAnnotationDomain = "tarantool.example.org"

func platformProductFields() (domain, roleLabel, pvcReplace, restoreFP string) {
	domain = PlatformAnnotationDomain
	return domain, domain + "/role", domain + "/pvc-replace", domain + "/restore-fingerprint"
}

func ProductTarantool() Product {
	operatorRepo := envOr("OPERATOR_REPO", prefix+"/tarantool-operator-0.1.0-redos8")
	operatorTag := envOr("OPERATOR_TAG", "v0.1.0")
	operatorImage := envOr("OPERATOR_IMAGE", img(registry, operatorRepo, operatorTag))

	appRepo := envOr("APP_REPO", "tarantool/tdb/tarantooldb/tarantooldb")
	appTag := envOr("APP_TAG", "3.2.0")
	appImageRepository := envOr("APP_IMAGE_REPOSITORY", appRegistry+"/"+appRepo)

	domain, roleLabel, pvcReplace, restoreFP := platformProductFields()
	return Product{
		Name:            "tdb",
		NSPrefix:        "tdb-mx",
		ClusterChart:    "charts/tarantool-cluster",
		OperatorChart:   "charts/tarantool-operator",
		OperatorNS:      envOr("OP_NS", "tarantool-system"),
		OperatorRelease: envOr("OP_RELEASE", "tarantool-op"),
		ManagerBins: []ManagerBin{
			{Out: "manager", Pkg: "./cmd/manager"},
			{Out: "tdb-im", Pkg: "./cmd/instance-manager"},
		},
		Entrypoint:             "/manager",
		ExtraDockerCopy:        nil,
		CRKind:                 "tarantoolcluster",
		RestoreCRKind:          "tarantoolrestore",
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
		WebhookValidate:        "tarantool-operator-validate",
		WebhookMutate:          "tarantool-operator-mutate",
		SecretNamespacesRBAC:   true,
		TTPath:                 "/app/tarantooldb/tt",
		TLSSpecJSONPath:        `{.spec.tls.enabled}`,
		OperatorDeploySelector: "app.kubernetes.io/name=tarantool-operator",
		JobsImage:              jobsImage,
	}
}

// ProductTNT returns the plain Tarantool matrix product (charts/tarantool-cluster).
// Same Kind + tarantool-operator as ProductTarantool; empty application roles.
func ProductTNT() Product {
	p := ProductTarantool()
	p.Name = "tnt"
	p.NSPrefix = "tnt-mx"
	p.ClusterChart = "charts/tarantool-cluster"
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

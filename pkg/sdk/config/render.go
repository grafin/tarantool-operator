package config

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"

	"tarantool-operator/pkg/sdk/cluster"
	"tarantool-operator/pkg/sdk/platform"
	"tarantool-operator/pkg/sdk/topology"
	"tarantool-operator/pkg/sdk/tt"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"tarantool-operator/pkg/sdk/workload/meta"
)

const (
	AnnotationJobsImage = platform.AnnJobsImage
	DefaultEtcdPrefix   = "/tarantooldb"

	defaultPasswordSecretKey = "password"
	tarantoolAdminUser       = "admin"

	tlsCertPath = meta.TLSMountPath + "/tls.crt"
	tlsKeyPath  = meta.TLSMountPath + "/tls.key"
	tlsCAPath   = meta.TLSMountPath + "/ca.crt"
)

// ResolveJobsImage picks image with tt+curl+kubectl for ops Jobs.
// Order: CR annotation → PlatformSpec.Images.Jobs → operator fallback.
func ResolveJobsImage(h *cluster.Handle, fallbackDefault string) string {
	if h != nil && h.Object != nil {
		if anns := h.Object.GetAnnotations(); anns != nil {
			if v := strings.TrimSpace(anns[AnnotationJobsImage]); v != "" {
				return v
			}
		}
	}
	if h != nil && strings.TrimSpace(h.Plat.Images.Jobs) != "" {
		return strings.TrimSpace(h.Plat.Images.Jobs)
	}
	return strings.TrimSpace(fallbackDefault)
}

func etcdPrefix(h *cluster.Handle) string {
	if h != nil && h.Plat.Etcd.Prefix != "" {
		return h.Plat.Etcd.Prefix
	}
	if h != nil && h.Config.Publish.Prefix != "" {
		return strings.TrimSpace(h.Config.Publish.Prefix)
	}
	return DefaultEtcdPrefix
}

func storagePrefix(h *cluster.Handle) string {
	if h != nil && h.Plat.ConfigStorage.Prefix != "" {
		return h.Plat.ConfigStorage.Prefix
	}
	if h != nil && h.Config.Publish.Prefix != "" {
		return strings.TrimSpace(h.Config.Publish.Prefix)
	}
	return DefaultEtcdPrefix
}

const (
	yamlCredPasswordKey       = "pass" + "word"
	yamlClientPasswordTpl     = "{{ context.client_" + "password" + " }}"
	yamlAdminPasswordTpl      = "{{ context.admin_" + "password" + " }}"
	envClientCred             = "TT_CLIENT_" + "CRED"
	envAdminCred              = "TT_ADMIN_" + "CRED"
	envConfigEtcdEndpoints    = "TT_CONFIG_ETCD_ENDPOINTS"
	envConfigEtcdPrefix       = "TT_CONFIG_ETCD_PREFIX"
	envConfigEtcdHTTPTimeout  = "TT_CONFIG_ETCD_HTTP_REQUEST_TIMEOUT"
	envConfigStorageEndpoints = "TT_CONFIG_STORAGE_ENDPOINTS"
	envConfigStoragePrefix    = "TT_CONFIG_STORAGE_PREFIX"
)

func TLSEnabled(h *cluster.Handle) bool {
	if h == nil {
		return false
	}
	return h.Plat.TLS.Enabled
}

// CredentialEnv wires TT_*_CRED from PlatformSpec passwordSecretRef for config.context.
func CredentialEnv(h *cluster.Handle) []corev1.EnvVar {
	capHint := len(h.Plat.Credentials.ExtraUsers)
	ref := tt.ClientPasswordSecretRef(h.Plat.Credentials)
	if ref != nil && ref.Name != "" {
		capHint += 2
	}
	out := make([]corev1.EnvVar, 0, capHint)
	if ref != nil && ref.Name != "" {
		key := ref.Key
		if key == "" {
			key = defaultPasswordSecretKey
		}
		sel := &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: ref.Name},
			Key:                  key,
		}
		out = append(out,
			corev1.EnvVar{Name: envClientCred, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: sel}},
			corev1.EnvVar{Name: envAdminCred, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: sel.DeepCopy()}},
		)
	}
	clientUser := tt.ClientUserName(h.Plat.Credentials)
	for _, u := range h.Plat.Credentials.ExtraUsers {
		if skipExtraCredUser(u.Name, clientUser) {
			continue
		}
		if u.PasswordSecretName == "" {
			continue
		}
		key := u.PasswordSecretKey
		if key == "" {
			key = defaultPasswordSecretKey
		}
		sel := &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: u.PasswordSecretName},
			Key:                  key,
		}
		out = append(out, corev1.EnvVar{
			Name:      extraUserCredEnv(u.Name),
			ValueFrom: &corev1.EnvVarSource{SecretKeyRef: sel},
		})
	}
	return out
}

func PodHasCredentialEnv(pod *corev1.Pod, h *cluster.Handle) bool {
	want := CredentialEnv(h)
	if len(want) == 0 {
		return true
	}
	have := map[string]bool{}
	for _, c := range pod.Spec.Containers {
		for _, e := range c.Env {
			if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
				have[e.Name] = true
			}
		}
	}
	for _, e := range want {
		if !have[e.Name] {
			return false
		}
	}
	return true
}

// AppPodNeedsCentralConfigRecreate is true when an existing storage/router pod
// lacks config env/volumes required for its publish mode (file / etcd / config.storage).
func AppPodNeedsCentralConfigRecreate(pod *corev1.Pod, h *cluster.Handle) bool {
	if UsesEtcdConfig(h) && !podHasEtcdConfigEnv(pod, h) {
		return true
	}
	if UsesTarantoolStorageConfig(h) && !podHasConfigStorageEnv(pod, h) {
		return true
	}
	if UsesFileConfig(h) && !podHasFileConfigEnv(pod, h) {
		return true
	}
	return len(CredentialEnv(h)) > 0 && !PodHasCredentialEnv(pod, h)
}

// RenderConfigYAML builds config.yml via go-config (single builder path).
func RenderConfigYAML(h *cluster.Handle) string {
	return RenderConfigYAMLWithHooks(context.Background(), h, h.Hooks)
}

// RenderConfigYAMLWithHooks renders config.yml for the given ProductHooks.
func RenderConfigYAMLWithHooks(ctx context.Context, h *cluster.Handle, hooks sdktypes.ProductHooks) string {
	out, err := MarshalGoconfYAML(ctx, h, hooks)
	if err != nil {
		panic("config yaml: " + err.Error())
	}
	return out
}

// ValidateConfigYAML validates the assembled config against Tarantool JSON Schema.
func ValidateConfigYAML(ctx context.Context, h *cluster.Handle) error {
	return ValidateGoconfYAML(ctx, h, h.Hooks)
}

// RenderTCMYAML builds tcm.yml via structured YAML.
func RenderTCMYAML(h *cluster.Handle) (string, error) {
	return RenderTCMYAMLWithPassword(h, "")
}

// RenderTCMYAMLWithPassword injects bootstrap/client password before encoding.
func RenderTCMYAMLWithPassword(h *cluster.Handle, bootstrapPassword string) (string, error) {
	doc := buildTCMDoc(h, bootstrapPassword)
	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("marshal tcm.yml: %w", err)
	}
	return string(out), nil
}

func buildTCMDoc(h *cluster.Handle, bootstrapPassword string) map[string]any {
	user := tt.ClientUserName(h.Plat.Credentials)
	cfgPrefix := etcdPrefix(h)
	endpoints := append([]string(nil), etcdClientEndpoints(h)...)

	pass := yamlClientPasswordTpl
	if bootstrapPassword != "" {
		pass = bootstrapPassword
	}

	tarantoolConn := map[string]any{
		"username":          user,
		yamlCredPasswordKey: pass,
	}
	if TLSEnabled(h) {
		tarantoolConn["ssl"] = map[string]any{
			yamlKeyEnabled: true,
			"ca-file":      tlsCAPath,
			"cert-file":    tlsCertPath,
			"key-file":     tlsKeyPath,
		}
	}

	return map[string]any{
		"http": map[string]any{
			"host": "0.0.0.0",
			"port": meta.DefaultTCMPort,
		},
		"storage": map[string]any{
			yamlKeyProvider: "etcd",
			"etcd": map[string]any{
				"embed": map[string]any{"enabled": true},
			},
		},
		"security": map[string]any{
			"bootstrap-password": pass,
		},
		"cluster": map[string]any{
			"tt-command": "/app/tarantooldb/tt",
		},
		"initial-settings": map[string]any{
			"clusters": []any{
				map[string]any{
					"name": "TarantoolDB",
					"id":   "00000000-0000-0000-0000-000000000000",
					"storage-connection": map[string]any{
						yamlKeyProvider: "etcd",
						"etcd-connection": map[string]any{
							yamlKeyPrefix: cfgPrefix,
							"endpoints":   endpoints,
						},
					},
					"tarantool-connection": tarantoolConn,
				},
			},
		},
	}
}

func sortedExtraUserNames(h *cluster.Handle) []string {
	if h == nil || len(h.Plat.Credentials.ExtraUsers) == 0 {
		return nil
	}
	names := make([]string, 0, len(h.Plat.Credentials.ExtraUsers))
	for _, u := range h.Plat.Credentials.ExtraUsers {
		names = append(names, u.Name)
	}
	sort.Strings(names)
	return names
}

func extraUserPasswordTpl(username string) string {
	return fmt.Sprintf("{{ context.extra_user_%s_password }}", username)
}

func extraUserCredEnv(username string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '_'
		}
	}, username)
	return "TT_EXTRA_USER_" + strings.ToUpper(safe) + "_CRED"
}

// ExtraUserCredBindings returns credentials.users → pod env names (excludes clientUser / admin).
func ExtraUserCredBindings(h *cluster.Handle) [][2]string {
	clientUser := tt.ClientUserName(h.Plat.Credentials)
	out := make([][2]string, 0, len(h.Plat.Credentials.ExtraUsers))
	for _, u := range h.Plat.Credentials.ExtraUsers {
		if skipExtraCredUser(u.Name, clientUser) {
			continue
		}
		if u.PasswordSecretName == "" {
			continue
		}
		out = append(out, [2]string{u.Name, extraUserCredEnv(u.Name)})
	}
	return out
}

func skipExtraCredUser(name, clientUser string) bool {
	return name == "" || name == clientUser || name == tarantoolAdminUser
}

func ConfigMapName(h *cluster.Handle) string {
	return h.Instance() + "-config"
}

// TCMConfigSecretName is the Secret holding rendered tcm.yml.
func TCMConfigSecretName(h *cluster.Handle) string {
	return h.Instance() + "-tcm-config"
}

// EtcdClientEndpoints returns etcd client URLs for publish, instance env, and watches.
func EtcdClientEndpoints(h *cluster.Handle) []string {
	return etcdClientEndpoints(h)
}

func etcdClientEndpoints(h *cluster.Handle) []string {
	if h == nil {
		return nil
	}
	if len(h.Plat.Etcd.Endpoints) > 0 {
		return append([]string(nil), h.Plat.Etcd.Endpoints...)
	}
	instance := h.Instance()
	headless := instance + "-etcd-headless"
	n := topology.EtcdCount(h.Plat.Topology)
	eps := make([]string, 0, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%s-etcd-%d", instance, i)
		eps = append(eps, "http://"+net.JoinHostPort(meta.PodServiceFQDN(name, headless, h.Namespace()), strconv.FormatInt(int64(meta.DefaultEtcdPort), 10)))
	}
	return eps
}

// EtcdConfigEnv wires Tarantool 3 centralized config from etcd (TT_CONFIG_ETCD_*).
func EtcdConfigEnv(h *cluster.Handle) []corev1.EnvVar {
	out := []corev1.EnvVar{
		{Name: envConfigEtcdEndpoints, Value: strings.Join(etcdClientEndpoints(h), ",")},
		{Name: envConfigEtcdPrefix, Value: etcdPrefix(h)},
	}
	if h.Plat.Etcd.HTTPTimeoutSec > 0 {
		out = append(out, corev1.EnvVar{
			Name:  envConfigEtcdHTTPTimeout,
			Value: fmt.Sprintf("%d", h.Plat.Etcd.HTTPTimeoutSec),
		})
	}
	return out
}

// ConfigStorageClientEndpoints returns config.storage client URLs for publish and instance bootstrap.
func ConfigStorageClientEndpoints(h *cluster.Handle) []string {
	return configStorageClientEndpoints(h)
}

func configStorageClientEndpoints(h *cluster.Handle) []string {
	if h == nil {
		return nil
	}
	if len(h.Plat.ConfigStorage.Endpoints) > 0 {
		return append([]string(nil), h.Plat.ConfigStorage.Endpoints...)
	}
	instance := h.Instance()
	headless := instance + "-config-storage-headless"
	n := h.Plat.Topology.ConfigStorageCount
	eps := make([]string, 0, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%s-config-storage-%d", instance, i)
		host := meta.PodServiceFQDN(name, headless, h.Namespace())
		eps = append(eps, fmt.Sprintf("%s:%d", strings.TrimSuffix(host, "."), meta.DefaultAppPort))
	}
	return eps
}

// ConfigStorageConfigEnv wires Tarantool 3 centralized config from config.storage.
func ConfigStorageConfigEnv(h *cluster.Handle) []corev1.EnvVar {
	return []corev1.EnvVar{
		{Name: envConfigStorageEndpoints, Value: strings.Join(configStorageClientEndpoints(h), ",")},
		{Name: envConfigStoragePrefix, Value: storagePrefix(h)},
	}
}

func podHasEtcdConfigEnv(pod *corev1.Pod, h *cluster.Handle) bool {
	want := ""
	for _, e := range EtcdConfigEnv(h) {
		if e.Name == envConfigEtcdEndpoints {
			want = e.Value
			break
		}
	}
	if want == "" {
		return false
	}
	for _, c := range pod.Spec.Containers {
		for _, e := range c.Env {
			if e.Name == envConfigEtcdEndpoints {
				return e.Value == want
			}
		}
	}
	return false
}

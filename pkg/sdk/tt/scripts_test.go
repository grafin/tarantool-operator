package tt

import (
	"strings"
	sdktypes "tarantool-operator/pkg/sdk/types"
	"testing"
)

func TestClientUserNameAndRouterURI(t *testing.T) {
	creds := sdktypes.CredentialsRuntime{
		ClientUser:       "u",
		ClientSecretName: "cred",
		ClientSecretKey:  "password",
	}
	if got := ClientUserName(creds); got != "u" {
		t.Fatalf("name=%s", got)
	}
	uri := RouterURI("u", "p", "demo", "ns")
	if uri != "u:p@demo-router.ns.svc.cluster.local:3301" {
		t.Fatalf("uri=%s", uri)
	}
}

func TestClientPasswordSecretRefNilPaths(t *testing.T) {
	if ClientPasswordSecretRef(sdktypes.CredentialsRuntime{}) != nil {
		t.Fatal("empty creds")
	}
	if ClientUserName(sdktypes.CredentialsRuntime{}) != "client" {
		t.Fatal("default name")
	}
	if ClientUserName(sdktypes.CredentialsRuntime{ClientUser: ""}) != "client" {
		t.Fatal("empty name defaults to client")
	}
	creds := sdktypes.CredentialsRuntime{
		ClientUser:       "u",
		ClientSecretName: "s",
		ClientSecretKey:  "password",
	}
	if got := ClientPasswordSecretRef(creds); got == nil || got.Name != "s" {
		t.Fatalf("got=%v", got)
	}
	if got := ClientPasswordSecretRef(creds); got.Key != "password" {
		t.Fatalf("key=%v", got.Key)
	}
}

func TestRouterURIWithoutPassword(t *testing.T) {
	uri := RouterURI("client", "", "demo", "ns")
	if uri != "client@demo-router.ns.svc.cluster.local:3301" {
		t.Fatalf("uri=%s", uri)
	}
}

func TestScriptsContainTT(t *testing.T) {
	if !strings.Contains(SpacesScript(`[{"name":"x"}]`), "box.schema.space.create") {
		t.Fatal("spaces script missing create")
	}
	if strings.Contains(SpacesScript(`[{"name":"x","indexes":[{"name":"pk"}]}]`), "create_index") {
		t.Fatal("spaces script must not invent index application yet")
	}
	if !strings.Contains(BackupMemberScript(), "box.backup.start") {
		t.Fatal("backup member script missing box.backup")
	}
	if !strings.Contains(BackupOrchestrateScript(), "tt_ssl_args") {
		t.Fatal("backup orchestrate script missing TLS helpers")
	}
	if !strings.Contains(BackupOrchestrateScript(), "backup-member.sh") {
		t.Fatal("backup orchestrate missing member fan-out")
	}
	orch := BackupOrchestrateScript()
	if !strings.Contains(orch, "\n        - name: scripts\n          configMap:") {
		t.Fatal("backup orchestrate vol_yaml indent broken")
	}
	if !strings.Contains(orch, "\n            - name: scripts\n              mountPath: /scripts") {
		t.Fatal("backup orchestrate mount_yaml indent broken")
	}
	if strings.Contains(orch, "persistentVolumeClaim") {
		t.Fatal("backup orchestrate member Jobs must not mount storage PVCs")
	}
}

func TestRestoreScriptCNTDBNotSTS(t *testing.T) {
	s := RestoreScript()
	for _, want := range []string{"RESTORE_SHARD", "storage-", "rclone", "INSTANCE", "runs/"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(s, "kubectl scale statefulset") {
		t.Fatal("cntdb restore must not scale STS")
	}
}

func TestRestoreCredsScript(t *testing.T) {
	s := RestoreCredsScript()
	for _, want := range []string{"TT_ADMIN_CRED", "box.ctl.promote", "EXTRA_USER_BINDINGS", "CLIENT_USER", "passwd"} {
		if !strings.Contains(s, want) {
			t.Fatalf("restore_creds missing %q", want)
		}
	}
	if strings.Contains(s, "passwd_vkdata") {
		t.Fatal("must not hardcode vkdata")
	}
}

func TestBackupOrchestrateMountsTLSOnMemberJobs(t *testing.T) {
	t.Parallel()
	s := BackupOrchestrateScript()
	if !strings.Contains(s, "TLS_SECRET") || !strings.Contains(s, "tdb-tls") {
		t.Fatal("orchestrate must mount TLS secret on member Jobs when TT_SSL_CA is set")
	}
	if !strings.Contains(s, "MEMBER_SCHED_YAML") || !strings.Contains(s, "sched_block") {
		t.Fatal("orchestrate must inject MEMBER_SCHED_YAML into member Jobs")
	}
}

func TestEmbeddedPodScripts(t *testing.T) {
	t.Parallel()
	pre := ElectionPreStopScript()
	if !strings.Contains(pre, "box.ctl.demote()") || !strings.HasPrefix(pre, "#!") {
		t.Fatalf("election preStop: %q", pre)
	}
	probe := GRPCHealthProbeScript(8080, "/readyz", `"started": "OK"`)
	if !strings.Contains(probe, "8080") || !strings.Contains(probe, `/readyz`) || !strings.Contains(probe, `"started": "OK"`) {
		t.Fatalf("grpc probe: %q", probe)
	}
	wait := WaitIprotoPortScript("demo-router", 3301)
	if !strings.Contains(wait, "demo-router") || !strings.Contains(wait, "3301") {
		t.Fatalf("wait iproto: %q", wait)
	}
}

func TestShellCommandHelpers(t *testing.T) {
	t.Parallel()
	if got := ShellFileCommand("/scripts/restore.sh", RestoreScript()); len(got) != 2 || got[0] != "/bin/sh" || got[1] != "/scripts/restore.sh" {
		t.Fatalf("file restore: %#v", got)
	}
	if got := ShellFileCommand("/scripts/x.sh", BackupOrchestrateScript()); len(got) != 2 || got[0] != "/bin/bash" {
		t.Fatalf("file backup: %#v", got)
	}
	inline := "echo ok"
	if got := ShellInlineCommand(inline); len(got) != 3 || got[0] != "/bin/sh" || got[2] != inline {
		t.Fatalf("inline: %#v", got)
	}
	if got := ShellInlineEvalCommand(ExtReplicationScript()); len(got) != 3 || got[0] != "/bin/bash" || got[1] != "-ec" {
		t.Fatalf("inline eval: %#v", got)
	}
}

func TestAssembledScriptsLeadWithShebang(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"orchestrate", BackupOrchestrateScript(), "/bin/bash"},
		{"member", BackupMemberScript(), "/bin/bash"},
		{"restore", RestoreScript(), "/bin/sh"},
		{"restore-creds", RestoreCredsScript(), "/bin/sh"},
		{"extrepl", ExtReplicationScript(), "/bin/bash"},
	}
	for _, tc := range cases {
		if !strings.HasPrefix(tc.body, "#!") {
			t.Fatalf("%s: missing shebang prefix", tc.name)
		}
		if got := ShellInterp(tc.body); got != tc.want {
			t.Fatalf("%s: ShellInterp=%s want %s", tc.name, got, tc.want)
		}
	}
}

func TestStripTakeShebangEdges(t *testing.T) {
	t.Parallel()
	if stripShebang("no shebang\n") != "no shebang\n" {
		t.Fatal("passthrough")
	}
	if stripShebang("#!/bin/sh\nbody") != "body" {
		t.Fatal("strip")
	}
	shebang, rest := takeShebang("#!/usr/bin/env bash\nrest")
	if shebang != "#!/usr/bin/env bash\n" || rest != "rest" {
		t.Fatalf("%q %q", shebang, rest)
	}
	s, r := takeShebang("plain")
	if s != "#!/bin/sh\n" || r != "plain" {
		t.Fatalf("%q %q", s, r)
	}
	if stripShebang("#!/bin/sh") != "" {
		t.Fatal("strip no newline")
	}
	if ShellInterp("#!/bin/bash\nx") != "/bin/bash" {
		t.Fatal("interp bash")
	}
	if ShellInterp("nope") != "/bin/sh" {
		t.Fatal("interp default")
	}
}

package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"tarantool-operator/pkg/sdk/cluster"
	sdkmeta "tarantool-operator/pkg/sdk/meta"
)

const syncRoleWorkers = 8

type imRoleResponse struct {
	Role string `json:"role"`
	RO   *bool  `json:"ro,omitempty"`
	Err  string `json:"error,omitempty"`
}

// SyncObservedRoles GETs each Ready storage pod's tdb-im /role and patches
// observed-role + LabelVShardRole when known. Per-pod probe failures are skipped;
// list/patch errors are returned.
func SyncObservedRoles(ctx context.Context, c client.Client, h *cluster.Handle, httpClient *http.Client) (int, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Second}
	}
	targets, err := listRunningStoragePods(ctx, c, h)
	if err != nil || len(targets) == 0 {
		return 0, err
	}
	return syncObservedRolesParallel(ctx, c, httpClient, targets)
}

func listRunningStoragePods(ctx context.Context, c client.Client, h *cluster.Handle) ([]*corev1.Pod, error) {
	instanceName := h.Instance()
	match := sdkmeta.BaseLabels(h.Labels, instanceName, RoleStorage)
	var pods corev1.PodList
	if err := c.List(ctx, &pods, client.InNamespace(h.Namespace()),
		client.MatchingLabels(match)); err != nil {
		return nil, err
	}
	targets := make([]*corev1.Pod, 0, len(pods.Items))
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.Status.Phase != corev1.PodRunning || p.Status.PodIP == "" {
			continue
		}
		targets = append(targets, p)
	}
	return targets, nil
}

func syncObservedRolesParallel(ctx context.Context, c client.Client, httpClient *http.Client, targets []*corev1.Pod) (int, error) {
	workers := syncRoleWorkers
	if workers > len(targets) {
		workers = len(targets)
	}
	ch := make(chan *corev1.Pod, len(targets))
	for _, p := range targets {
		ch <- p
	}
	close(ch)

	var (
		wg       sync.WaitGroup
		upd      atomic.Int32
		errOnce  sync.Once
		firstErr error
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range ch {
				if ctx.Err() != nil {
					return
				}
				n, patchErr := syncOneObservedRole(ctx, c, httpClient, p)
				if patchErr != nil {
					errOnce.Do(func() { firstErr = patchErr })
					return
				}
				if n > 0 {
					upd.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return int(upd.Load()), firstErr
	}
	return int(upd.Load()), nil
}

func syncOneObservedRole(ctx context.Context, c client.Client, httpClient *http.Client, p *corev1.Pod) (int, error) {
	logger := log.FromContext(ctx)
	role, probeErr := fetchIMRole(ctx, httpClient, p.Status.PodIP)
	if probeErr != nil {
		logger.V(1).Info("im role probe skipped", "pod", p.Name, "error", probeErr.Error())
		return 0, nil
	}
	if role == "" || role == "unknown" {
		return 0, nil
	}
	if p.Annotations != nil && p.Annotations[AnnotationObservedRole] == role &&
		p.Labels[LabelVShardRole] == role {
		return 0, nil
	}
	base := p.DeepCopy()
	if p.Annotations == nil {
		p.Annotations = map[string]string{}
	}
	if p.Labels == nil {
		p.Labels = map[string]string{}
	}
	p.Annotations[AnnotationObservedRole] = role
	p.Labels[LabelVShardRole] = role
	if patchErr := c.Patch(ctx, p, client.MergeFrom(base)); patchErr != nil {
		logger.Error(patchErr, "patch observed role", "pod", p.Name)
		return 0, fmt.Errorf("patch observed role %s: %w", p.Name, patchErr)
	}
	return 1, nil
}

func fetchIMRole(ctx context.Context, httpClient *http.Client, podIP string) (string, error) {
	url := "http://" + net.JoinHostPort(podIP, strconv.Itoa(8083)) + "/role"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return "", err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", fmt.Errorf("http get /role: nil response")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	var out imRoleResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("decode /role: %w", err)
	}
	return out.Role, nil
}

package controller

import (
	"context"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

func ListByClusterName[T any, PT *T, L client.ObjectList](
	ctx context.Context,
	c client.Client,
	ns, clusterName string,
	list L,
	items func(L) []T,
	clusterNameOf func(PT) string,
) ([]PT, error) {
	if err := c.List(ctx, list, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	src := items(list)
	out := make([]PT, 0, len(src))
	for i := range src {
		p := PT(&src[i])
		if strings.TrimSpace(clusterNameOf(p)) == clusterName {
			out = append(out, p)
		}
	}
	return out, nil
}

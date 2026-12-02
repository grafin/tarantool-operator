package discovery

import (
	"context"
	"fmt"

	godiscovery "github.com/tarantool/go-discovery"
	"github.com/tarantool/go-discovery/discoverer"
	"github.com/tarantool/go-discovery/scheduler"
	"github.com/tarantool/go-discovery/subscriber"
	clientv3 "go.etcd.io/etcd/client/v3"

	sdkmeta "tarantool-operator/pkg/sdk/meta"
)

// EnqueueFunc re-enqueues a cluster reconcile (wired from controller).
type EnqueueFunc func()

// EtcdConfig is etcd-backed instance discovery.
type EtcdConfig struct {
	Client clientv3.KV
	Prefix string
}

// Watcher subscribes to etcd config changes and calls enqueue on updates.
type Watcher struct {
	Schedule *subscriber.Schedule
	enqueue  EnqueueFunc
}

// NewEtcdWatcher creates a watcher on etcd config prefix.
func NewEtcdWatcher(kv clientv3.KV, watcher clientv3.Watcher, prefix string, enqueue EnqueueFunc) *Watcher {
	sched := scheduler.NewEtcdWatch(watcher, prefix)
	disc := discoverer.NewEtcd(kv, prefix)
	return &Watcher{
		Schedule: subscriber.NewSchedule(sched, disc),
		enqueue:  enqueue,
	}
}

// Run blocks until ctx is cancelled; calls enqueue on topology events.
func (w *Watcher) Run(ctx context.Context) error {
	if w == nil || w.Schedule == nil || w.enqueue == nil {
		return fmt.Errorf("discovery watcher: not configured")
	}
	obs := &enqueueObserver{enqueue: w.enqueue}
	return w.Schedule.Subscribe(ctx, obs)
}

type enqueueObserver struct {
	enqueue EnqueueFunc
}

func (o *enqueueObserver) Observe(_ []godiscovery.Event, err error) {
	if err != nil || o == nil || o.enqueue == nil {
		return
	}
	o.enqueue()
}

// DefaultIprotoPort is the default Tarantool iproto port for static instances.
const DefaultIprotoPort = sdkmeta.DefaultAppPort

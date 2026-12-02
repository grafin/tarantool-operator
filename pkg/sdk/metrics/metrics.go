package metrics

import (
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
)

const (
	labelUnknownTitle = "Unknown"
	labelUnknownLower = "unknown"
	labelPhase        = "phase"
	labelMode         = "mode"
	labelResult       = "result"
	labelReason       = "reason"
)

var (
	// ClusterPhase is an aggregate gauge: count of clusters in (phase, mode).
	// Per-cluster ns+name labels are intentionally avoided (cardinality).
	ClusterPhase = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "tarantooldb_cluster_phase",
		Help: "Count of TarantoolDB clusters in each phase/mode",
	}, []string{labelPhase, labelMode})

	// ReconcileTotal counts reconcile outcomes.
	ReconcileTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tarantooldb_reconcile_total",
		Help: "TarantoolDB reconciles by result",
	}, []string{labelMode, labelResult})

	// ReconcileDuration seconds per Reconcile call.
	ReconcileDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "tarantooldb_reconcile_duration_seconds",
		Help:    "TarantoolDB reconcile wall time",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
	}, []string{labelMode, labelResult})

	// OperationTotal counts pipeline step transitions (status.lastOperation).
	OperationTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tarantooldb_operation_total",
		Help: "TarantoolDB pipeline operations by step and result",
	}, []string{"step", "result"})

	// PodRecreateTotal counts intentional pod deletes for recreate.
	PodRecreateTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tarantooldb_pod_recreate_total",
		Help: "App/TCM pods deleted so the operator can recreate them",
	}, []string{labelReason})

	// RebalanceTotal counts rebalance FSM transitions observed at status patch time.
	RebalanceTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tarantooldb_rebalance_total",
		Help: "TarantoolDB rebalance events by phase",
	}, []string{labelPhase})

	// PrimaryFlips counts designated primary membership changes (status.primaries).
	PrimaryFlips = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "tarantooldb_primary_flips_total",
		Help: "Designated primary membership changes",
	})

	// ReconcileSkipTotal counts reconcile paths that skipped full workload ensure.
	ReconcileSkipTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tarantooldb_reconcile_skip_total",
		Help: "TarantoolDB reconciles that skipped expensive work",
	}, []string{labelReason})
)

var (
	phaseMu   sync.Mutex
	lastPhase = map[string]struct{ phase, mode string }{}
)

func init() {
	metrics.Registry.MustRegister(
		ClusterPhase, ReconcileTotal, ReconcileDuration, OperationTotal, PodRecreateTotal,
		RebalanceTotal, PrimaryFlips, ReconcileSkipTotal,
	)
}

// SetClusterPhase updates aggregate phase gauges for one cluster (keyed by ns/name internally).
func SetClusterPhase(namespace, name, phase, mode string) {
	key := namespace + "/" + name
	phaseMu.Lock()
	defer phaseMu.Unlock()
	if prev, ok := lastPhase[key]; ok {
		ClusterPhase.WithLabelValues(prev.phase, prev.mode).Dec()
		delete(lastPhase, key)
	}
	if phase == "" {
		return
	}
	lastPhase[key] = struct{ phase, mode string }{phase, mode}
	ClusterPhase.WithLabelValues(phase, mode).Inc()
}

// ObserveReconcile records reconcile outcome + duration.
func ObserveReconcile(mode, result string, d time.Duration) {
	ReconcileTotal.WithLabelValues(mode, result).Inc()
	ReconcileDuration.WithLabelValues(mode, result).Observe(d.Seconds())
}

// ObserveOperation increments the pipeline step counter.
func ObserveOperation(step, result string) {
	if step == "" {
		step = labelUnknownTitle
	}
	if result == "" {
		result = labelUnknownTitle
	}
	OperationTotal.WithLabelValues(step, result).Inc()
}

// ObservePodRecreate increments pod recreate counter.
func ObservePodRecreate(reason string) {
	if reason == "" {
		reason = labelUnknownLower
	}
	PodRecreateTotal.WithLabelValues(reason).Inc()
}

// ObservePrimaryFlip increments primary membership change counter.
func ObservePrimaryFlip() {
	PrimaryFlips.Inc()
}

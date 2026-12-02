package adapt

import (
	tqev1 "tarantool-operator/operators/tqe/api/v1alpha1"
	sdktypes "tarantool-operator/pkg/sdk/types"
	wmeta "tarantool-operator/pkg/sdk/workload/meta"
)

// LabelScheme returns the platform label scheme with the TQE app name.
func LabelScheme() sdktypes.LabelScheme {
	return wmeta.DefaultLabelScheme().WithAppName(tqev1.LabelAppNameVal)
}

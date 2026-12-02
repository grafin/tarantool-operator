package adapt

import (
	tcsv1 "tarantool-operator/operators/tcs/api/v1alpha1"
	sdktypes "tarantool-operator/pkg/sdk/types"
	wmeta "tarantool-operator/pkg/sdk/workload/meta"
)

// LabelScheme returns the platform label scheme with the TCS app name.
func LabelScheme() sdktypes.LabelScheme {
	return wmeta.DefaultLabelScheme().WithAppName(tcsv1.LabelAppNameVal)
}

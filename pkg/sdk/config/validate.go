package config

import (
	"context"
	"errors"
	"fmt"
	"strings"

	goconfvalidator "github.com/tarantool/go-config/v2/validator"

	commonv1 "tarantool-operator/pkg/sdk/api/common/v1alpha1"
	sdkgoconf "tarantool-operator/pkg/sdk/config/goconf"
	sdktypes "tarantool-operator/pkg/sdk/types"
)

// InvalidConfigReason is the pipeline/status reason for schema validation failures.
const InvalidConfigReason = "InvalidConfig"

// InvalidConfigError wraps go-config schema validation failures before publish.
type InvalidConfigError struct {
	KeyPath string
	Cause   error
}

func (e *InvalidConfigError) Error() string {
	if e.KeyPath != "" {
		return fmt.Sprintf("invalid config at %s: %s", e.KeyPath, formatValidationCause(e.Cause))
	}
	return "invalid config: " + formatValidationCause(e.Cause)
}

func (e *InvalidConfigError) Unwrap() error { return e.Cause }

// IsInvalidConfig reports whether err is a pre-publish schema validation failure.
func IsInvalidConfig(err error) bool {
	var ice *InvalidConfigError
	return errors.As(err, &ice)
}

// ValidateConfigHierarchySpec checks tier-2/3 overlay deny rules (admission + reconcile).
func ValidateConfigHierarchySpec(cfg *commonv1.ConfigHierarchySpec) error {
	if cfg == nil {
		return nil
	}
	_, err := ParseConfigHierarchy(cfg.Global, cfg.Groups, cfg.Replicasets, cfg.Instances, cfg.Document)
	return err
}

// ValidateConfigHierarchySchema validates user config overlays against Tarantool JSON Schema.
func ValidateConfigHierarchySchema(ctx context.Context, cfg *commonv1.ConfigHierarchySpec, imageTag string) error {
	if cfg == nil {
		return nil
	}
	hier, err := ParseConfigHierarchy(cfg.Global, cfg.Groups, cfg.Replicasets, cfg.Instances, cfg.Document)
	if err != nil {
		return err
	}
	sources := hierarchyCollectorSources(hier)
	if len(sources) == 0 {
		return nil
	}
	schemaVersion := SchemaVersionForImageTag(imageTag)
	if err := sdkgoconf.ValidateFromMapsVersion(ctx, sources, schemaVersion); err != nil {
		return WrapValidationError(err)
	}
	return nil
}

// ValidateConfigHierarchy runs deny rules and JSON Schema validation (webhook + reconcile guard).
func ValidateConfigHierarchy(ctx context.Context, cfg *commonv1.ConfigHierarchySpec, imageTag string) error {
	if err := ValidateConfigHierarchySpec(cfg); err != nil {
		return err
	}
	return ValidateConfigHierarchySchema(ctx, cfg, imageTag)
}

func hierarchyCollectorSources(hier sdktypes.ConfigHierarchy) []sdkgoconf.NamedMap {
	return hierarchyCollectorNamedMaps(hier)
}

// WrapValidationError converts go-config validation errors into InvalidConfigError.
func WrapValidationError(err error) error {
	if err == nil {
		return nil
	}
	return &InvalidConfigError{
		KeyPath: firstValidationKeyPath(err),
		Cause:   err,
	}
}

func firstValidationKeyPath(err error) string {
	var ve *goconfvalidator.ValidationError
	if errors.As(err, &ve) && ve != nil && len(ve.Path) > 0 {
		return ve.Path.String()
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return ""
	}
	for _, sub := range joined.Unwrap() {
		if kp := firstValidationKeyPath(sub); kp != "" {
			return kp
		}
	}
	return ""
}

func formatValidationCause(err error) string {
	if err == nil {
		return ""
	}
	var parts []string
	collectValidationMessages(err, &parts)
	if len(parts) == 0 {
		return err.Error()
	}
	return strings.Join(parts, "; ")
}

func collectValidationMessages(err error, parts *[]string) {
	if err == nil {
		return
	}
	var ve *goconfvalidator.ValidationError
	if errors.As(err, &ve) && ve != nil {
		*parts = append(*parts, ve.Error())
		return
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		*parts = append(*parts, err.Error())
		return
	}
	for _, sub := range joined.Unwrap() {
		collectValidationMessages(sub, parts)
	}
}

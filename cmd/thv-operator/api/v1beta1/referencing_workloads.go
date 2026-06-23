// SPDX-FileCopyrightText: Copyright 2025 Stacklok, Inc.
// SPDX-License-Identifier: Apache-2.0

package v1beta1

// These getters let shared controller utilities read Status.ReferencingWorkloads
// generically across the config-CRD types (see controllerutil.ReferencingWorkloadLister).

// GetReferencingWorkloads returns the workloads recorded as referencing this config.
func (c *MCPOIDCConfig) GetReferencingWorkloads() []WorkloadReference {
	return c.Status.ReferencingWorkloads
}

// GetReferencingWorkloads returns the workloads recorded as referencing this config.
func (c *MCPAuthzConfig) GetReferencingWorkloads() []WorkloadReference {
	return c.Status.ReferencingWorkloads
}

// GetReferencingWorkloads returns the workloads recorded as referencing this config.
func (c *MCPExternalAuthConfig) GetReferencingWorkloads() []WorkloadReference {
	return c.Status.ReferencingWorkloads
}

// GetReferencingWorkloads returns the workloads recorded as referencing this config.
func (c *MCPTelemetryConfig) GetReferencingWorkloads() []WorkloadReference {
	return c.Status.ReferencingWorkloads
}

// GetReferencingWorkloads returns the workloads recorded as referencing this config.
func (c *MCPToolConfig) GetReferencingWorkloads() []WorkloadReference {
	return c.Status.ReferencingWorkloads
}

// SPDX-FileCopyrightText: Copyright 2025 Stacklok, Inc.
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import mcpv1beta1 "github.com/stacklok/toolhive/cmd/thv-operator/api/v1beta1"

// GetReferencingWorkloads returns the workloads recorded as referencing this
// config. The status struct is the v1beta1 type, so the references are v1beta1
// values (see controllerutil.ReferencingWorkloadLister).
func (c *MCPWebhookConfig) GetReferencingWorkloads() []mcpv1beta1.WorkloadReference {
	return c.Status.ReferencingWorkloads
}

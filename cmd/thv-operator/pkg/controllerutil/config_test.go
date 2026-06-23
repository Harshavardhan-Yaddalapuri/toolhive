// SPDX-FileCopyrightText: Copyright 2025 Stacklok, Inc.
// SPDX-License-Identifier: Apache-2.0

package controllerutil

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	mcpv1alpha1 "github.com/stacklok/toolhive/cmd/thv-operator/api/v1alpha1"
	mcpv1beta1 "github.com/stacklok/toolhive/cmd/thv-operator/api/v1beta1"
	"github.com/stacklok/toolhive/cmd/thv-operator/api/v1beta1/v1beta1test"
	"github.com/stacklok/toolhive/cmd/thv-operator/internal/testutil"
)

func TestCalculateConfigHash(t *testing.T) {
	t.Parallel()

	t.Run("consistent hashing for same spec", func(t *testing.T) {
		t.Parallel()

		spec := mcpv1beta1.MCPToolConfigSpec{
			ToolsFilter: []string{"tool1", "tool2"},
		}

		hash1 := CalculateConfigHash(spec)
		hash2 := CalculateConfigHash(spec)

		assert.Equal(t, hash1, hash2, "Same spec should produce same hash")
		assert.NotEmpty(t, hash1, "Hash should not be empty")
	})

	t.Run("different hashes for different specs", func(t *testing.T) {
		t.Parallel()

		spec1 := mcpv1beta1.MCPToolConfigSpec{
			ToolsFilter: []string{"tool1"},
		}
		spec2 := mcpv1beta1.MCPToolConfigSpec{
			ToolsFilter: []string{"tool2"},
		}

		hash1 := CalculateConfigHash(spec1)
		hash2 := CalculateConfigHash(spec2)

		assert.NotEqual(t, hash1, hash2, "Different specs should produce different hashes")
	})

	t.Run("works with different config types", func(t *testing.T) {
		t.Parallel()

		toolConfigSpec := mcpv1beta1.MCPToolConfigSpec{
			ToolsFilter: []string{"tool1"},
		}
		externalAuthSpec := mcpv1beta1.MCPExternalAuthConfigSpec{
			Type: mcpv1beta1.ExternalAuthTypeTokenExchange,
			TokenExchange: &mcpv1beta1.TokenExchangeConfig{
				TokenURL: "https://oauth.example.com/token",
				ClientID: "test-client",
				ClientSecretRef: &mcpv1beta1.SecretKeyRef{
					Name: "test-secret",
					Key:  "client-secret",
				},
				Audience: "backend-service",
			},
		}

		hash1 := CalculateConfigHash(toolConfigSpec)
		hash2 := CalculateConfigHash(externalAuthSpec)

		assert.NotEmpty(t, hash1)
		assert.NotEmpty(t, hash2)
		// Hashes should be different for different types
		assert.NotEqual(t, hash1, hash2)
	})

	t.Run("empty spec produces consistent hash", func(t *testing.T) {
		t.Parallel()

		spec := mcpv1beta1.MCPToolConfigSpec{}

		hash1 := CalculateConfigHash(spec)
		hash2 := CalculateConfigHash(spec)

		assert.Equal(t, hash1, hash2)
		assert.NotEmpty(t, hash1)
	})
}

func TestFindReferencingMCPServers(t *testing.T) {
	t.Parallel()

	scheme := testutil.NewScheme(t)

	t.Run("finds servers referencing toolconfig", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()

		server1 := v1beta1test.NewMCPServer("server1", "default",
			v1beta1test.WithImage("test-image"),
			v1beta1test.WithToolConfigRef("test-config"),
		)

		server2 := v1beta1test.NewMCPServer("server2", "default",
			v1beta1test.WithImage("test-image"),
			v1beta1test.WithToolConfigRef("test-config"),
		)

		server3 := v1beta1test.NewMCPServer("server3", "default",
			v1beta1test.WithImage("test-image"),
			v1beta1test.WithToolConfigRef("other-config"),
		)

		server4 := v1beta1test.NewMCPServer("server4", "default",
			v1beta1test.WithImage("test-image"),
			// No ToolConfigRef
		)

		fakeClient := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(server1, server2, server3, server4).
			Build()

		servers, err := FindReferencingMCPServers(ctx, fakeClient, "default", "test-config",
			func(server *mcpv1beta1.MCPServer) *string {
				if server.Spec.ToolConfigRef != nil {
					return &server.Spec.ToolConfigRef.Name
				}
				return nil
			})

		require.NoError(t, err)
		assert.Len(t, servers, 2, "Should find 2 referencing servers")

		serverNames := make([]string, len(servers))
		for i, s := range servers {
			serverNames[i] = s.Name
		}
		assert.Contains(t, serverNames, "server1")
		assert.Contains(t, serverNames, "server2")
		assert.NotContains(t, serverNames, "server3")
		assert.NotContains(t, serverNames, "server4")
	})

	t.Run("finds servers referencing external auth config", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()

		server1 := v1beta1test.NewMCPServer("server1", "default",
			v1beta1test.WithImage("test-image"),
			v1beta1test.WithExternalAuthConfigRef("auth-config"),
		)

		server2 := v1beta1test.NewMCPServer("server2", "default",
			v1beta1test.WithImage("test-image"),
			// No ExternalAuthConfigRef
		)

		fakeClient := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(server1, server2).
			Build()

		servers, err := FindReferencingMCPServers(ctx, fakeClient, "default", "auth-config",
			func(server *mcpv1beta1.MCPServer) *string {
				if server.Spec.ExternalAuthConfigRef != nil {
					return &server.Spec.ExternalAuthConfigRef.Name
				}
				return nil
			})

		require.NoError(t, err)
		assert.Len(t, servers, 1, "Should find 1 referencing server")
		assert.Equal(t, "server1", servers[0].Name)
	})

	t.Run("returns empty list when no servers reference config", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()

		server := v1beta1test.NewMCPServer("server1", "default",
			v1beta1test.WithImage("test-image"),
		)

		fakeClient := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(server).
			Build()

		servers, err := FindReferencingMCPServers(ctx, fakeClient, "default", "non-existent-config",
			func(server *mcpv1beta1.MCPServer) *string {
				if server.Spec.ToolConfigRef != nil {
					return &server.Spec.ToolConfigRef.Name
				}
				return nil
			})

		require.NoError(t, err)
		assert.Empty(t, servers, "Should return empty list")
	})

	t.Run("only finds servers in same namespace", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()

		server1 := v1beta1test.NewMCPServer("server1", "namespace1",
			v1beta1test.WithImage("test-image"),
			v1beta1test.WithToolConfigRef("test-config"),
		)

		server2 := v1beta1test.NewMCPServer("server2", "namespace2",
			v1beta1test.WithImage("test-image"),
			v1beta1test.WithToolConfigRef("test-config"),
		)

		fakeClient := fake.NewClientBuilder().
			WithScheme(scheme).
			WithObjects(server1, server2).
			Build()

		servers, err := FindReferencingMCPServers(ctx, fakeClient, "namespace1", "test-config",
			func(server *mcpv1beta1.MCPServer) *string {
				if server.Spec.ToolConfigRef != nil {
					return &server.Spec.ToolConfigRef.Name
				}
				return nil
			})

		require.NoError(t, err)
		assert.Len(t, servers, 1, "Should only find servers in namespace1")
		assert.Equal(t, "server1", servers[0].Name)
		assert.Equal(t, "namespace1", servers[0].Namespace)
	})
}

func TestSortWorkloadRefs(t *testing.T) {
	t.Parallel()

	t.Run("sorts by kind then name", func(t *testing.T) {
		t.Parallel()

		refs := []mcpv1beta1.WorkloadReference{
			{Kind: "VirtualMCPServer", Name: "beta"},
			{Kind: "MCPServer", Name: "gamma"},
			{Kind: "MCPServer", Name: "alpha"},
			{Kind: "VirtualMCPServer", Name: "alpha"},
		}

		SortWorkloadRefs(refs)

		assert.Equal(t, []mcpv1beta1.WorkloadReference{
			{Kind: "MCPServer", Name: "alpha"},
			{Kind: "MCPServer", Name: "gamma"},
			{Kind: "VirtualMCPServer", Name: "alpha"},
			{Kind: "VirtualMCPServer", Name: "beta"},
		}, refs)
	})

	t.Run("empty slice is a no-op", func(t *testing.T) {
		t.Parallel()
		var refs []mcpv1beta1.WorkloadReference
		SortWorkloadRefs(refs)
		assert.Empty(t, refs)
	})

	t.Run("single element is unchanged", func(t *testing.T) {
		t.Parallel()
		refs := []mcpv1beta1.WorkloadReference{{Kind: "MCPServer", Name: "only"}}
		SortWorkloadRefs(refs)
		assert.Equal(t, []mcpv1beta1.WorkloadReference{{Kind: "MCPServer", Name: "only"}}, refs)
	})
}

func TestWorkloadRefsEqual(t *testing.T) {
	t.Parallel()

	t.Run("equal slices", func(t *testing.T) {
		t.Parallel()
		a := []mcpv1beta1.WorkloadReference{
			{Kind: "MCPServer", Name: "alpha"},
			{Kind: "MCPServer", Name: "beta"},
		}
		b := []mcpv1beta1.WorkloadReference{
			{Kind: "MCPServer", Name: "alpha"},
			{Kind: "MCPServer", Name: "beta"},
		}
		assert.True(t, WorkloadRefsEqual(a, b))
	})

	t.Run("different order is not equal", func(t *testing.T) {
		t.Parallel()
		a := []mcpv1beta1.WorkloadReference{
			{Kind: "MCPServer", Name: "alpha"},
			{Kind: "MCPServer", Name: "beta"},
		}
		b := []mcpv1beta1.WorkloadReference{
			{Kind: "MCPServer", Name: "beta"},
			{Kind: "MCPServer", Name: "alpha"},
		}
		assert.False(t, WorkloadRefsEqual(a, b))
	})

	t.Run("different lengths", func(t *testing.T) {
		t.Parallel()
		a := []mcpv1beta1.WorkloadReference{{Kind: "MCPServer", Name: "alpha"}}
		b := []mcpv1beta1.WorkloadReference{
			{Kind: "MCPServer", Name: "alpha"},
			{Kind: "MCPServer", Name: "beta"},
		}
		assert.False(t, WorkloadRefsEqual(a, b))
	})

	t.Run("both nil", func(t *testing.T) {
		t.Parallel()
		assert.True(t, WorkloadRefsEqual(nil, nil))
	})

	t.Run("nil vs empty", func(t *testing.T) {
		t.Parallel()
		assert.True(t, WorkloadRefsEqual(nil, []mcpv1beta1.WorkloadReference{}))
	})
}

func TestFindWorkloadRefsFromMCPServers(t *testing.T) {
	t.Parallel()

	scheme := testutil.NewScheme(t)

	t.Run("returns sorted refs", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		// Create servers in reverse alphabetical order to verify sorting
		servers := []mcpv1beta1.MCPServer{
			*v1beta1test.NewMCPServer("charlie", "ns",
				v1beta1test.WithImage("img"), v1beta1test.WithToolConfigRef("cfg")),
			*v1beta1test.NewMCPServer("alpha", "ns",
				v1beta1test.WithImage("img"), v1beta1test.WithToolConfigRef("cfg")),
			*v1beta1test.NewMCPServer("bravo", "ns",
				v1beta1test.WithImage("img"), v1beta1test.WithToolConfigRef("cfg")),
		}

		builder := fake.NewClientBuilder().WithScheme(scheme)
		for i := range servers {
			builder = builder.WithObjects(&servers[i])
		}
		fakeClient := builder.Build()

		refs, err := FindWorkloadRefsFromMCPServers(ctx, fakeClient, "ns", "cfg",
			func(s *mcpv1beta1.MCPServer) *string {
				if s.Spec.ToolConfigRef != nil {
					return &s.Spec.ToolConfigRef.Name
				}
				return nil
			})

		require.NoError(t, err)
		require.Len(t, refs, 3)
		assert.Equal(t, "alpha", refs[0].Name)
		assert.Equal(t, "bravo", refs[1].Name)
		assert.Equal(t, "charlie", refs[2].Name)
		for _, ref := range refs {
			assert.Equal(t, "MCPServer", ref.Kind)
		}
	})

	t.Run("returns empty for no matches", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()

		refs, err := FindWorkloadRefsFromMCPServers(ctx, fakeClient, "ns", "cfg",
			func(_ *mcpv1beta1.MCPServer) *string {
				return nil
			})

		require.NoError(t, err)
		assert.Empty(t, refs)
	})
}

func TestFindStaleConfigRefs(t *testing.T) {
	t.Parallel()

	scheme := testutil.NewScheme(t)

	oidcConfig := func(name, namespace string, refs ...mcpv1beta1.WorkloadReference) *mcpv1beta1.MCPOIDCConfig {
		return &mcpv1beta1.MCPOIDCConfig{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Status:     mcpv1beta1.MCPOIDCConfigStatus{ReferencingWorkloads: refs},
		}
	}

	serverRef := func(name string) mcpv1beta1.WorkloadReference {
		return mcpv1beta1.WorkloadReference{Kind: mcpv1beta1.WorkloadKindMCPServer, Name: name}
	}

	requestNames := func(reqs []reconcile.Request) []string {
		names := make([]string, len(reqs))
		for i, r := range reqs {
			names[i] = r.Name
		}
		return names
	}

	t.Run("enqueues configs that still list the workload", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			oidcConfig("cfg-a", "default", serverRef("server1")),
			oidcConfig("cfg-b", "default", serverRef("server1")),
			oidcConfig("cfg-c", "default", serverRef("other-server")),
		).Build()

		reqs := FindStaleConfigRefs(ctx, fakeClient, &mcpv1beta1.MCPOIDCConfigList{},
			"default", mcpv1beta1.WorkloadKindMCPServer, "server1",
			map[types.NamespacedName]struct{}{})

		names := requestNames(reqs)
		assert.ElementsMatch(t, []string{"cfg-a", "cfg-b"}, names,
			"only configs referencing server1 should be enqueued")
	})

	t.Run("skips configs already in seen", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			oidcConfig("cfg-a", "default", serverRef("server1")),
			oidcConfig("cfg-b", "default", serverRef("server1")),
		).Build()

		seen := map[types.NamespacedName]struct{}{
			{Name: "cfg-a", Namespace: "default"}: {},
		}
		reqs := FindStaleConfigRefs(ctx, fakeClient, &mcpv1beta1.MCPOIDCConfigList{},
			"default", mcpv1beta1.WorkloadKindMCPServer, "server1", seen)

		assert.Equal(t, []string{"cfg-b"}, requestNames(reqs),
			"the config already in seen must not be returned again")
	})

	t.Run("filters by workload kind and name", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			// Right name, wrong kind.
			oidcConfig("wrong-kind", "default",
				mcpv1beta1.WorkloadReference{Kind: mcpv1beta1.WorkloadKindVirtualMCPServer, Name: "server1"}),
			// Right kind, wrong name.
			oidcConfig("wrong-name", "default", serverRef("server2")),
			// Exact match.
			oidcConfig("match", "default", serverRef("server1")),
		).Build()

		reqs := FindStaleConfigRefs(ctx, fakeClient, &mcpv1beta1.MCPOIDCConfigList{},
			"default", mcpv1beta1.WorkloadKindMCPServer, "server1",
			map[types.NamespacedName]struct{}{})

		assert.Equal(t, []string{"match"}, requestNames(reqs),
			"only an exact kind+name match should be enqueued")
	})

	t.Run("is scoped to the namespace", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			oidcConfig("here", "ns1", serverRef("server1")),
			oidcConfig("there", "ns2", serverRef("server1")),
		).Build()

		reqs := FindStaleConfigRefs(ctx, fakeClient, &mcpv1beta1.MCPOIDCConfigList{},
			"ns1", mcpv1beta1.WorkloadKindMCPServer, "server1",
			map[types.NamespacedName]struct{}{})

		require.Len(t, reqs, 1)
		assert.Equal(t, "here", reqs[0].Name)
		assert.Equal(t, "ns1", reqs[0].Namespace)
	})

	t.Run("returns nil on list error", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		// A List failure must drop the stale-ref tail (return nil) rather than
		// propagate — callers append the result, so nil is a no-op that leaves
		// the already-enqueued current ref intact.
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).
			WithInterceptorFuncs(interceptor.Funcs{
				List: func(_ context.Context, _ client.WithWatch, _ client.ObjectList, _ ...client.ListOption) error {
					return assert.AnError
				},
			}).Build()

		reqs := FindStaleConfigRefs(ctx, fakeClient, &mcpv1beta1.MCPOIDCConfigList{},
			"default", mcpv1beta1.WorkloadKindMCPServer, "server1",
			map[types.NamespacedName]struct{}{})

		assert.Nil(t, reqs, "a List error must yield nil so the caller's append is a no-op")
	})

	t.Run("works across API versions (v1alpha1 webhook list)", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()

		// MCPWebhookConfig is a v1alpha1 type whose status still records
		// v1beta1 WorkloadReferences — the helper must handle it via the
		// GetReferencingWorkloads getter on the v1alpha1 type.
		fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
			&mcpv1alpha1.MCPWebhookConfig{
				ObjectMeta: metav1.ObjectMeta{Name: "hook", Namespace: "default"},
				Status: mcpv1beta1.MCPWebhookConfigStatus{
					ReferencingWorkloads: []mcpv1beta1.WorkloadReference{serverRef("server1")},
				},
			},
		).Build()

		reqs := FindStaleConfigRefs(ctx, fakeClient, &mcpv1alpha1.MCPWebhookConfigList{},
			"default", mcpv1beta1.WorkloadKindMCPServer, "server1",
			map[types.NamespacedName]struct{}{})

		require.Len(t, reqs, 1)
		assert.Equal(t, "hook", reqs[0].Name)
	})
}

func TestGetTelemetryConfigForMCPRemoteProxy(t *testing.T) {
	t.Parallel()

	scheme := testutil.NewScheme(t)

	tests := []struct {
		name            string
		proxy           *mcpv1beta1.MCPRemoteProxy
		telemetryConfig *mcpv1beta1.MCPTelemetryConfig
		expectNil       bool
		expectError     bool
		expectedName    string
	}{
		{
			name:        "nil ref returns nil without error",
			proxy:       v1beta1test.NewMCPRemoteProxy("test-proxy", "default"),
			expectNil:   true,
			expectError: false,
		},
		{
			name: "fetches referenced config",
			proxy: v1beta1test.NewMCPRemoteProxy("test-proxy", "default",
				v1beta1test.WithRemoteProxyTelemetryConfigRef("my-telemetry"),
			),
			telemetryConfig: &mcpv1beta1.MCPTelemetryConfig{
				ObjectMeta: metav1.ObjectMeta{Name: "my-telemetry", Namespace: "default"},
			},
			expectNil:    false,
			expectError:  false,
			expectedName: "my-telemetry",
		},
		{
			name: "not found returns nil without error",
			proxy: v1beta1test.NewMCPRemoteProxy("test-proxy", "default",
				v1beta1test.WithRemoteProxyTelemetryConfigRef("missing"),
			),
			expectNil:   true,
			expectError: false,
		},
		{
			name: "cross-namespace returns nil (not found)",
			proxy: v1beta1test.NewMCPRemoteProxy("test-proxy", "namespace-b",
				v1beta1test.WithRemoteProxyTelemetryConfigRef("shared-config"),
			),
			telemetryConfig: &mcpv1beta1.MCPTelemetryConfig{
				ObjectMeta: metav1.ObjectMeta{Name: "shared-config", Namespace: "namespace-a"},
			},
			expectNil:   true,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()

			builder := fake.NewClientBuilder().WithScheme(scheme)
			if tt.telemetryConfig != nil {
				builder = builder.WithObjects(tt.telemetryConfig)
			}
			fakeClient := builder.Build()

			result, err := GetTelemetryConfigForMCPRemoteProxy(ctx, fakeClient, tt.proxy)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			if tt.expectNil {
				assert.Nil(t, result)
			} else {
				require.NotNil(t, result)
				assert.Equal(t, tt.expectedName, result.Name)
			}
		})
	}
}

func TestGetTelemetryConfigForVirtualMCPServer(t *testing.T) {
	t.Parallel()

	scheme := testutil.NewScheme(t)

	tests := []struct {
		name            string
		vmcp            *mcpv1beta1.VirtualMCPServer
		telemetryConfig *mcpv1beta1.MCPTelemetryConfig
		expectNil       bool
		expectError     bool
		expectedName    string
	}{
		{
			name:        "nil ref returns nil without error",
			vmcp:        v1beta1test.NewVirtualMCPServer("test-vmcp", "default"),
			expectNil:   true,
			expectError: false,
		},
		{
			name: "fetches referenced config",
			vmcp: v1beta1test.NewVirtualMCPServer("test-vmcp", "default",
				v1beta1test.WithVMCPTelemetryConfigRef("my-telemetry"),
			),
			telemetryConfig: &mcpv1beta1.MCPTelemetryConfig{
				ObjectMeta: metav1.ObjectMeta{Name: "my-telemetry", Namespace: "default"},
			},
			expectNil:    false,
			expectError:  false,
			expectedName: "my-telemetry",
		},
		{
			name: "not found returns nil without error",
			vmcp: v1beta1test.NewVirtualMCPServer("test-vmcp", "default",
				v1beta1test.WithVMCPTelemetryConfigRef("missing"),
			),
			expectNil:   true,
			expectError: false,
		},
		{
			name: "cross-namespace returns nil (not found)",
			vmcp: v1beta1test.NewVirtualMCPServer("test-vmcp", "namespace-b",
				v1beta1test.WithVMCPTelemetryConfigRef("shared-config"),
			),
			telemetryConfig: &mcpv1beta1.MCPTelemetryConfig{
				ObjectMeta: metav1.ObjectMeta{Name: "shared-config", Namespace: "namespace-a"},
			},
			expectNil:   true,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()

			builder := fake.NewClientBuilder().WithScheme(scheme)
			if tt.telemetryConfig != nil {
				builder = builder.WithObjects(tt.telemetryConfig)
			}
			fakeClient := builder.Build()

			result, err := GetTelemetryConfigForVirtualMCPServer(ctx, fakeClient, tt.vmcp)

			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			if tt.expectNil {
				assert.Nil(t, result)
			} else {
				require.NotNil(t, result)
				assert.Equal(t, tt.expectedName, result.Name)
			}
		})
	}
}

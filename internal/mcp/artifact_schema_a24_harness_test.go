package mcp

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	mcplib "github.com/mark3labs/mcp-go/mcp"

	"github.com/softwaresalt/backlogit/internal/core"
	"github.com/softwaresalt/backlogit/internal/events"
	"github.com/softwaresalt/backlogit/internal/hooks"
)

func TestU223A24_SectionSurfacesRouteThroughCoreRewrite(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{name: "CLI", path: "../cli/update.go"},
		{name: "MCP", path: "tools.go"},
		{name: "templates", path: "../core/templates/service.go"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), tt.path, nil, 0)
			if !assert.NoError(t, err, "parse %s", tt.path) {
				return
			}

			routesThroughCore := false
			ast.Inspect(file, func(node ast.Node) bool {
				selector, ok := node.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == "WriteArtifactSections" {
					routesThroughCore = true
				}
				return true
			})
			assert.True(t, routesThroughCore,
				"%s section writes must use core.WriteArtifactSections so stamp and refusal semantics are identical", tt.name)
		})
	}
}

func TestU223A24_SectionOnlyMCPMatchesCoreEventAndHookBehavior(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*testing.T, context.Context, *Server, *core.Workspace, string, map[string]string)
	}{
		{
			name: "MCP",
			mutate: func(t *testing.T, ctx context.Context, server *Server, _ *core.Workspace, id string, sections map[string]string) {
				request := mcplib.CallToolRequest{}
				request.Params.Name = "backlogit_update_item"
				arguments := make(map[string]any, len(sections))
				for name, value := range sections {
					arguments[name] = value
				}
				request.Params.Arguments = map[string]any{
					"id":       id,
					"sections": arguments,
				}
				result, err := server.handleUpdateItem(ctx, request)
				require.NoError(t, err)
				require.NotNil(t, result)
				require.False(t, result.IsError)
			},
		},
		{
			name: "core",
			mutate: func(t *testing.T, ctx context.Context, _ *Server, ws *core.Workspace, id string, sections map[string]string) {
				_, err := core.WriteArtifactSections(ctx, ws, id, sections)
				require.NoError(t, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, ws := setupBugFixServer(t)
			ctx := context.Background()
			artifact := seedArtifactWithSections(t, ws)

			preCalls := 0
			postCalls := 0
			ws.HookRunner.Register(hooks.HookUpdateArtifact, hooks.PhasePre, hooks.HookRegistration{
				Name: "section_parity_pre",
				Fn: func(context.Context, hooks.HookContext) error {
					preCalls++
					return nil
				},
			})
			ws.HookRunner.Register(hooks.HookUpdateArtifact, hooks.PhasePost, hooks.HookRegistration{
				Name: "section_parity_post",
				Fn: func(context.Context, hooks.HookContext) error {
					postCalls++
					return nil
				},
			})
			writer := events.NewHookEventWriter(core.WorkspaceStorageRoot(ws.RootPath))
			before, err := writer.ReadHookEvents(ctx)
			require.NoError(t, err)

			tt.mutate(t, ctx, server, ws, artifact.ID, map[string]string{
				"description": "section-only parity",
			})

			after, err := writer.ReadHookEvents(ctx)
			require.NoError(t, err)
			assert.Zero(t, preCalls, "section-only rewrite must not fire update pre-hooks")
			assert.Zero(t, postCalls, "section-only rewrite must not fire update post-hooks")
			assert.Len(t, after, len(before), "section-only rewrite must not emit an update event")
		})
	}
}

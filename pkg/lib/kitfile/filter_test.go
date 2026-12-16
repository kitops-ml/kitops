// Copyright 2024 The KitOps Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0

package kitfile

import (
	"testing"

	"github.com/kitops-ml/kitops/pkg/artifact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFilter_EdgeCases(t *testing.T) {
	tests := []struct {
		name            string
		filter          string
		expectError     bool
		errorContains   string
		expectedTypes   []BaseType
		expectedFilters []string
	}{
		{
			name:          "simple model filter",
			filter:        "model",
			expectedTypes: []BaseType{"model"},
		},
		{
			name:            "model with specific filters",
			filter:          "model:llama-7b,gpt-3",
			expectedTypes:   []BaseType{"model"},
			expectedFilters: []string{"llama-7b", "gpt-3"},
		},
		{
			name:          "multiple types",
			filter:        "model,datasets,code",
			expectedTypes: []BaseType{"model", "datasets", "code"},
		},
		{
			name:            "multiple types with filters",
			filter:          "datasets:training-data,validation",
			expectedTypes:   []BaseType{"datasets"},
			expectedFilters: []string{"training-data", "validation"},
		},
		{
			name:            "trailing comma is ignored",
			filter:          "datasets:train,",
			expectedTypes:   []BaseType{"datasets"},
			expectedFilters: []string{"train"},
		},
		{
			name:            "leading comma is ignored",
			filter:          "datasets:,train",
			expectedTypes:   []BaseType{"datasets"},
			expectedFilters: []string{"train"},
		},
		{
			name:          "spaces around types",
			filter:        "model, datasets",
			expectedTypes: []BaseType{"model", "datasets"},
		},
		{
			name:            "spaces around filters",
			filter:          "datasets: train , validation",
			expectedTypes:   []BaseType{"datasets"},
			expectedFilters: []string{"train", "validation"},
		},
		{
			name:          "too many colons",
			filter:        "model:filter1:filter2:extra",
			expectError:   true,
			errorContains: "invalid filter: should be in format",
		},
		{
			name:          "invalid type",
			filter:        "invalidtype",
			expectError:   true,
			errorContains: "invalid filter type",
		},
		{
			name:          "empty filter",
			filter:        "",
			expectError:   true,
			errorContains: "invalid filter",
		},
		{
			name:          "filter with empty type",
			filter:        ":filter1,filter2",
			expectError:   true,
			errorContains: "invalid filter type",
		},
		{
			name:          "colon without filters",
			filter:        "code:",
			expectError:   true,
			errorContains: `use "code" to select every layer`,
		},
		{
			name:          "colon with only commas",
			filter:        "code:,",
			expectError:   true,
			errorContains: "no filters after ':'",
		},
		{
			name:          "colon with only commas and spaces",
			filter:        "code: , ",
			expectError:   true,
			errorContains: "no filters after ':'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ParseFilter(tt.filter)

			if tt.expectError {
				require.Error(t, err)
				if tt.errorContains != "" {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)

			// Verify base types
			if tt.expectedTypes != nil {
				assert.Equal(t, tt.expectedTypes, result.BaseTypes)
			}

			// Verify filters
			if tt.expectedFilters != nil {
				assert.Equal(t, tt.expectedFilters, result.Filters)
			} else {
				// If no specific filters expected, should be empty
				assert.Empty(t, result.Filters)
			}
		})
	}
}

func TestShouldUnpackLayer_PromptByName(t *testing.T) {
	tests := []struct {
		name   string
		prompt artifact.Prompt
		filter string
		expect bool
	}{
		{
			name:   "match by name",
			prompt: artifact.Prompt{Name: "docx", Path: "skills/docx"},
			filter: "prompts:docx",
			expect: true,
		},
		{
			name:   "match by path fallback",
			prompt: artifact.Prompt{Path: "skills/docx"},
			filter: "prompts:skills/docx",
			expect: true,
		},
		{
			name:   "no match",
			prompt: artifact.Prompt{Name: "docx", Path: "skills/docx"},
			filter: "prompts:xlsx",
			expect: false,
		},
		{
			name:   "prompts type without specific filter matches all",
			prompt: artifact.Prompt{Name: "docx", Path: "skills/docx"},
			filter: "prompts",
			expect: true,
		},
		{
			name:   "empty name matches by path",
			prompt: artifact.Prompt{Path: "SKILL.md"},
			filter: "prompts:SKILL.md",
			expect: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc, err := ParseFilter(tt.filter)
			require.NoError(t, err)
			result := LayerMatchesAnyFilter(tt.prompt, []FilterConf{*fc})
			assert.Equal(t, tt.expect, result)
		})
	}
}

func TestShouldUnpackLayer_MCPServerByName(t *testing.T) {
	tests := []struct {
		name   string
		server artifact.MCPServer
		filter string
		expect bool
	}{
		{
			name:   "match by name",
			server: artifact.MCPServer{Name: "filesystem", Path: "filesystem.mcpb"},
			filter: "mcpservers:filesystem",
			expect: true,
		},
		{
			name:   "match by path",
			server: artifact.MCPServer{Name: "filesystem", Path: "filesystem.mcpb"},
			filter: "mcpservers:filesystem.mcpb",
			expect: true,
		},
		{
			name:   "no match",
			server: artifact.MCPServer{Name: "filesystem", Path: "filesystem.mcpb"},
			filter: "mcpservers:postgres",
			expect: false,
		},
		{
			name:   "mcpservers type without specific filter matches all",
			server: artifact.MCPServer{Name: "filesystem", Path: "filesystem.mcpb"},
			filter: "mcpservers",
			expect: true,
		},
		{
			name:   "other type does not match",
			server: artifact.MCPServer{Name: "filesystem", Path: "filesystem.mcpb"},
			filter: "datasets",
			expect: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc, err := ParseFilter(tt.filter)
			require.NoError(t, err)
			result := LayerMatchesAnyFilter(tt.server, []FilterConf{*fc})
			assert.Equal(t, tt.expect, result)
		})
	}
}

func TestFiltersFromUnpackConf(t *testing.T) {
	tests := []struct {
		name              string
		unpackKitfile     bool
		unpackModels      bool
		unpackCode        bool
		unpackDatasets    bool
		unpackDocs        bool
		expectedTypeCount int
		expectedTypes     []BaseType
	}{
		{
			name:              "only models",
			unpackModels:      true,
			expectedTypeCount: 1,
			expectedTypes:     []BaseType{"model"},
		},
		{
			name:              "models and datasets",
			unpackModels:      true,
			unpackDatasets:    true,
			expectedTypeCount: 2,
			expectedTypes:     []BaseType{"model", "datasets"},
		},
		{
			name:              "all legacy types (no prompts)",
			unpackKitfile:     true,
			unpackModels:      true,
			unpackCode:        true,
			unpackDatasets:    true,
			unpackDocs:        true,
			expectedTypeCount: 5,
			expectedTypes:     []BaseType{"kitfile", "model", "code", "datasets", "docs"},
		},
		{
			name:              "none selected",
			expectedTypeCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FiltersFromUnpackConf(
				tt.unpackKitfile,
				tt.unpackModels,
				tt.unpackCode,
				tt.unpackDatasets,
				tt.unpackDocs,
			)

			require.Len(t, result, 1, "Should return exactly one filter config")

			filterConf := result[0]
			assert.Len(t, filterConf.BaseTypes, tt.expectedTypeCount)

			if tt.expectedTypes != nil {
				// Check that all expected types are present (order may vary)
				for _, expectedType := range tt.expectedTypes {
					assert.Contains(t, filterConf.BaseTypes, expectedType)
				}
			}

			// Filters should be empty for deprecated config conversion
			assert.Empty(t, filterConf.Filters)
		})
	}
}

func TestLayerMatchesAnyFilter_EquivalentPaths(t *testing.T) {
	tests := []struct {
		name   string
		filter string
		layer  any
		want   bool
	}{
		{"dot-slash filter, plain path", "docs:./README.md", artifact.Docs{Path: "README.md"}, true},
		{"plain filter, dot-slash path", "docs:README.md", artifact.Docs{Path: "./README.md"}, true},
		{"trailing slash", "code:src/", artifact.Code{Path: "src"}, true},
		{"redundant separators", "datasets:data//train.csv", artifact.DataSet{Path: "./data/train.csv"}, true},
		{"different path", "docs:./LICENSE", artifact.Docs{Path: "README.md"}, false},
		{"exact name still matches", "datasets:my-dataset", artifact.DataSet{Name: "my-dataset", Path: "data"}, true},
		{"names are not path-normalised", "datasets:./bar", artifact.DataSet{Name: "bar", Path: "other.csv"}, false},
		{"path still normalised next to a name", "datasets:./bar", artifact.DataSet{Name: "other", Path: "bar"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf, err := ParseFilter(tt.filter)
			require.NoError(t, err)
			assert.Equal(t, tt.want, LayerMatchesAnyFilter(tt.layer, []FilterConf{*conf}))
		})
	}
}

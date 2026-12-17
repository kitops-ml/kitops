// Copyright 2026 The KitOps Authors.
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

package util

import (
	"path/filepath"
	"testing"

	"github.com/kitops-ml/kitops/pkg/artifact"
	"github.com/stretchr/testify/assert"
)

func TestLayerPathsFromKitfile(t *testing.T) {
	assert.Nil(t, LayerPathsFromKitfile(&artifact.KitFile{}))

	kitfile := &artifact.KitFile{
		Model: &artifact.Model{
			Path: "  models/weights.gguf  ",
			Parts: []artifact.ModelPart{
				{Path: "models/part-1.gguf"},
				{Path: "./models/./part-2.gguf"},
			},
		},
		Code:       []artifact.Code{{Path: "src/"}},
		DataSets:   []artifact.DataSet{{Path: "data/../data/train.csv"}},
		Docs:       []artifact.Docs{{Path: "docs/README.md"}},
		Prompts:    []artifact.Prompt{{Path: "prompts/system.txt"}},
		MCPServers: []artifact.MCPServer{{Path: "mcp/server.json"}},
	}
	want := []string{
		"src",
		filepath.FromSlash("data/train.csv"),
		filepath.FromSlash("docs/README.md"),
		filepath.FromSlash("prompts/system.txt"),
		filepath.FromSlash("mcp/server.json"),
		filepath.FromSlash("models/weights.gguf"),
		filepath.FromSlash("models/part-1.gguf"),
		filepath.FromSlash("models/part-2.gguf"),
	}
	assert.Equal(t, want, LayerPathsFromKitfile(kitfile))

	partsOnly := &artifact.KitFile{
		Model: &artifact.Model{
			Parts: []artifact.ModelPart{{Path: "parts/a.bin"}},
		},
	}
	assert.Equal(t, []string{filepath.FromSlash("parts/a.bin")}, LayerPathsFromKitfile(partsOnly))
}

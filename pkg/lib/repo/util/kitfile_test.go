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

package util

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kitops-ml/kitops/pkg/artifact"
)

func TestLayerPathsFromKitfile(t *testing.T) {
	tests := []struct {
		name    string
		kitfile *artifact.KitFile
		want    []string
	}{
		{
			name:    "empty kitfile returns nil slice",
			kitfile: &artifact.KitFile{},
			want:    nil,
		},
		{
			name: "collects and cleans all artifact paths",
			kitfile: &artifact.KitFile{
				Model: &artifact.Model{
					Path: "  models/weights.gguf  ",
					Parts: []artifact.ModelPart{
						{Path: "models/part-1.gguf"},
						{Path: "./models/./part-2.gguf"},
					},
				},
				Code: []artifact.Code{
					{Path: "src/"},
				},
				DataSets: []artifact.DataSet{
					{Path: "data/../data/train.csv"},
				},
				Docs: []artifact.Docs{
					{Path: "docs/README.md"},
				},
				Prompts: []artifact.Prompt{
					{Path: "prompts/system.txt"},
				},
				MCPServers: []artifact.MCPServer{
					{Path: "mcp/server.json"},
				},
			},
			want: []string{
				filepath.Clean("src/"),
				filepath.Clean("data/../data/train.csv"),
				filepath.Clean("docs/README.md"),
				filepath.Clean("prompts/system.txt"),
				filepath.Clean("mcp/server.json"),
				filepath.Clean("models/weights.gguf"),
				filepath.Clean("models/part-1.gguf"),
				filepath.Clean("models/./part-2.gguf"),
			},
		},
		{
			name: "model with empty path still includes parts",
			kitfile: &artifact.KitFile{
				Model: &artifact.Model{
					Path: "",
					Parts: []artifact.ModelPart{
						{Path: "parts/a.bin"},
					},
				},
			},
			want: []string{
				filepath.Clean("parts/a.bin"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := LayerPathsFromKitfile(tc.kitfile)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("LayerPathsFromKitfile() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

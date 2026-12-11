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

func TestParseFilter_EmptyAndSpacedValues(t *testing.T) {
	tests := []struct {
		filter          string
		expectedTypes   []BaseType
		expectedFilters []string
	}{
		{"datasets:train,", []BaseType{"datasets"}, []string{"train"}},
		{"datasets:,train", []BaseType{"datasets"}, []string{"train"}},
		{"model:", []BaseType{"model"}, nil},
		{"model, datasets", []BaseType{"model", "datasets"}, nil},
		{"datasets: train , validation", []BaseType{"datasets"}, []string{"train", "validation"}},
	}
	for _, tt := range tests {
		t.Run(tt.filter, func(t *testing.T) {
			conf, err := ParseFilter(tt.filter)
			require.NoError(t, err)
			assert.Equal(t, tt.expectedTypes, conf.BaseTypes)
			assert.Equal(t, tt.expectedFilters, conf.Filters)
		})
	}
}

func TestParseFilter_TrailingCommaDoesNotSelectUnnamedLayers(t *testing.T) {
	conf, err := ParseFilter("datasets:train,")
	require.NoError(t, err)
	filters := []FilterConf{*conf}

	assert.True(t, LayerMatchesAnyFilter(artifact.DataSet{Name: "train", Path: "data/train"}, filters))
	// A dataset without a name must not be selected by the stray empty value.
	assert.False(t, LayerMatchesAnyFilter(artifact.DataSet{Path: "data/other"}, filters))
}

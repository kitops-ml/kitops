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
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/kitops-ml/kitops/pkg/artifact"
)

// BaseType identifies one of the well-known Kitfile layer categories that
// filters may target. Values are restricted to the constants declared below.
type BaseType string

const (
	BaseTypeKitfile    BaseType = "kitfile"
	BaseTypeModel      BaseType = "model"
	BaseTypeDatasets   BaseType = "datasets"
	BaseTypeCode       BaseType = "code"
	BaseTypePrompts    BaseType = "prompts"
	BaseTypeDocs       BaseType = "docs"
	BaseTypeMCPServers BaseType = "mcpservers"
)

var validFilterTypes = []string{"kitfile", "model", "datasets", "code", "prompts", "docs", "mcpservers"}

type FilterConf struct {
	BaseTypes []BaseType
	Filters   []string
}

func (fc *FilterConf) Matches(baseType BaseType, field string) bool {
	return fc.MatchesBaseType(baseType) && fc.MatchesField(field)
}

func (fc *FilterConf) MatchesBaseType(baseType BaseType) bool {
	return slices.Contains(fc.BaseTypes, baseType)
}

func (fc *FilterConf) MatchesField(field string) bool {
	if len(fc.Filters) == 0 {
		return true
	}
	return slices.Contains(fc.Filters, field)
}

// MatchesPath is like MatchesField for a layer path: Kitfile paths are
// relative to the context directory, so "./README.md", "README.md" and
// "data/" vs "data" name the same layer.
func (fc *FilterConf) MatchesPath(layerPath string) bool {
	if len(fc.Filters) == 0 {
		return true
	}
	if layerPath == "" {
		return false
	}
	layerPath = cleanLayerPath(layerPath)
	return slices.ContainsFunc(fc.Filters, func(filter string) bool {
		return cleanLayerPath(filter) == layerPath
	})
}

func cleanLayerPath(p string) string {
	return path.Clean(filepath.ToSlash(p))
}

// ParseFilter parses a filter string and returns a FilterConf.
func ParseFilter(filter string) (*FilterConf, error) {
	typesAndIds := strings.Split(filter, ":")

	if len(typesAndIds) > 2 {
		return nil, fmt.Errorf("invalid filter: should be in format <type1>,<type2>[:<filter1>,<filter2>]")
	}

	conf := &FilterConf{}

	for filterType := range strings.SplitSeq(typesAndIds[0], ",") {
		filterType = strings.TrimSpace(filterType)
		if !slices.Contains(validFilterTypes, filterType) {
			return nil, fmt.Errorf("invalid filter type %s (must be one of %s)", filterType, strings.Join(validFilterTypes, ", "))
		}
		conf.BaseTypes = append(conf.BaseTypes, BaseType(filterType))
	}

	// Check for additional filtering based on name/path
	if len(typesAndIds) == 1 {
		return conf, nil
	}

	for value := range strings.SplitSeq(typesAndIds[1], ",") {
		// An empty value (from "datasets:train,") would match every layer
		// that has no name, so skip it.
		if value = strings.TrimSpace(value); value != "" {
			conf.Filters = append(conf.Filters, value)
		}
	}
	if len(conf.Filters) == 0 {
		return nil, fmt.Errorf("invalid filter: no filters after ':'; use %q to select every layer of that type", strings.TrimSpace(typesAndIds[0]))
	}
	return conf, nil
}

// LayerMatchesAnyFilter determines if we should unpack a layer in a Kitfile by matching
// fields against the filters. Matching is done against path and name (if present).
// If filters is empty, we assume everything should be unpacked
func LayerMatchesAnyFilter(layer any, filters []FilterConf) bool {
	if len(filters) == 0 {
		return true
	}
	// The type switch below checks for concrete (non-pointer) types. We need to use
	// reflect to dereference the pointer and get a new interface{} (any) type.
	if val := reflect.ValueOf(layer); val.Kind() == reflect.Ptr {
		layer = val.Elem().Interface()
	}

	switch l := layer.(type) {
	case artifact.KitFile:
		for _, filter := range filters {
			if filter.MatchesBaseType(BaseTypeKitfile) {
				return true
			}
		}
		return false
	case artifact.Model:
		return matchesFilters(BaseTypeModel, l.Name, filters) || matchesPathFilters(BaseTypeModel, l.Path, filters)
	case artifact.ModelPart:
		return matchesFilters(BaseTypeModel, l.Name, filters) || matchesPathFilters(BaseTypeModel, l.Path, filters)
	case artifact.Docs:
		// Docs does not have an ID/name field so we can only match on path
		return matchesPathFilters(BaseTypeDocs, l.Path, filters)
	case artifact.DataSet:
		return matchesFilters(BaseTypeDatasets, l.Name, filters) || matchesPathFilters(BaseTypeDatasets, l.Path, filters)
	case artifact.Code:
		// Code does not have a ID/name field so we can only match on path
		return matchesPathFilters(BaseTypeCode, l.Path, filters)
	case artifact.Prompt:
		return matchesFilters(BaseTypePrompts, l.Name, filters) || matchesPathFilters(BaseTypePrompts, l.Path, filters)
	case artifact.MCPServer:
		return matchesFilters(BaseTypeMCPServers, l.Name, filters) || matchesPathFilters(BaseTypeMCPServers, l.Path, filters)
	default:
		return false
	}
}

func matchesFilters(baseType BaseType, field string, filterConfs []FilterConf) bool {
	for _, filterConf := range filterConfs {
		if filterConf.Matches(baseType, field) {
			return true
		}
	}
	return false
}

func matchesPathFilters(baseType BaseType, layerPath string, filterConfs []FilterConf) bool {
	for _, filterConf := range filterConfs {
		if filterConf.MatchesBaseType(baseType) && filterConf.MatchesPath(layerPath) {
			return true
		}
	}
	return false
}

// KitfileContainsMatchingLayer returns true if the given Kitfile contains at least one layer
// that matches any of the provided filters. If filters is empty, returns true.
// This reuses shouldUnpackLayer to ensure identical matching semantics.
func KitfileContainsMatchingLayer(kf *artifact.KitFile, filters []FilterConf) bool {
	if len(filters) == 0 {
		return true
	}
	if kf == nil {
		return false
	}

	if LayerMatchesAnyFilter(*kf, filters) {
		return true
	}

	if kf.Model != nil {
		if LayerMatchesAnyFilter(*kf.Model, filters) {
			return true
		}
		for _, part := range kf.Model.Parts {
			if LayerMatchesAnyFilter(part, filters) {
				return true
			}
		}
	}

	for _, ds := range kf.DataSets {
		if LayerMatchesAnyFilter(ds, filters) {
			return true
		}
	}

	for _, code := range kf.Code {
		if LayerMatchesAnyFilter(code, filters) {
			return true
		}
	}

	for _, doc := range kf.Docs {
		if LayerMatchesAnyFilter(doc, filters) {
			return true
		}
	}

	for _, prompt := range kf.Prompts {
		if LayerMatchesAnyFilter(prompt, filters) {
			return true
		}
	}

	for _, server := range kf.MCPServers {
		if LayerMatchesAnyFilter(server, filters) {
			return true
		}
	}

	return false
}

// FiltersFromUnpackConf converts a (deprecated) unpackConf to a set of filters to enable supporting the old flags
func FiltersFromUnpackConf(unpackKitfile, unpackModels, unpackCode, unpackDatasets, unpackDocs bool) []FilterConf {
	filter := FilterConf{}

	if unpackKitfile {
		filter.BaseTypes = append(filter.BaseTypes, BaseTypeKitfile)
	}
	if unpackModels {
		filter.BaseTypes = append(filter.BaseTypes, BaseTypeModel)
	}
	if unpackDocs {
		filter.BaseTypes = append(filter.BaseTypes, BaseTypeDocs)
	}
	if unpackDatasets {
		filter.BaseTypes = append(filter.BaseTypes, BaseTypeDatasets)
	}
	if unpackCode {
		filter.BaseTypes = append(filter.BaseTypes, BaseTypeCode)
	}
	return []FilterConf{filter}
}

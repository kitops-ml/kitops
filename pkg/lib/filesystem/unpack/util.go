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

package unpack

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/kitops-ml/kitops/pkg/artifact"
	"github.com/kitops-ml/kitops/pkg/lib/constants"
	"github.com/kitops-ml/kitops/pkg/lib/constants/mediatype"
	"github.com/kitops-ml/kitops/pkg/lib/index"
	kfutils "github.com/kitops-ml/kitops/pkg/lib/kitfile"
	"github.com/kitops-ml/kitops/pkg/lib/repo/local"
	"github.com/kitops-ml/kitops/pkg/lib/repo/remote"
	"github.com/kitops-ml/kitops/pkg/output"
	modelspecv1 "github.com/modelpack/model-spec/specs-go/v1"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry"
)

type unpackStep struct {
	desc        ocispec.Descriptor
	mediatype   mediatype.MediaType
	userMessage string
}

// slashPath cleans a path in slash-separated form on every host, so that comparing paths does
// not depend on the separators the host would use.
func slashPath(p string) string {
	return path.Clean(strings.ReplaceAll(p, `\`, "/"))
}

func generateUnpackPlan(manifest *ocispec.Manifest, kitfile *artifact.KitFile, filters []kfutils.FilterConf) ([]unpackStep, error) {
	var steps []unpackStep

	messageFor := func(layerType, name, path string) string {
		if name != "" {
			return fmt.Sprintf("Unpacking %s %s to %s", layerType, name, path)
		}
		return fmt.Sprintf("Unpacking %s to %s", layerType, path)
	}

	layersByDigest := make(map[string][]ocispec.Descriptor, len(manifest.Layers))
	for _, layerDesc := range manifest.Layers {
		layersByDigest[layerDesc.Digest.String()] = append(layersByDigest[layerDesc.Digest.String()], layerDesc)
	}

	addStep := func(digest, layerType, name, filePath string) error {
		descs, ok := layersByDigest[digest]
		if !ok {
			return fmt.Errorf("digest %s not found in manifest", digest)
		}
		// Identical files at different paths share a digest; the filepath annotation tells them
		// apart. Both are compared as slash-separated paths, since the annotation always is while
		// a Kitfile keeps whichever separator it was written with.
		desc := descs[0]
		wantPath := slashPath(filePath)
		for _, d := range descs {
			if slashPath(d.Annotations[modelspecv1.AnnotationFilepath]) == wantPath {
				desc = d
				break
			}
		}
		mt, err := mediatype.ParseMediaType(desc.MediaType)
		if err != nil {
			return err
		}
		steps = append(steps, unpackStep{
			desc:        desc,
			mediatype:   mt,
			userMessage: messageFor(layerType, name, filePath),
		})
		return nil
	}

	if kitfile.Model != nil {
		// Like a ModelKit reference, a model without a path has no layer of its own
		if kitfile.Model.Path != "" && !artifact.IsModelKitReference(kitfile.Model.Path) && kfutils.LayerMatchesAnyFilter(kitfile.Model, filters) {
			if err := addStep(kitfile.Model.Digest, "model", kitfile.Model.Name, kitfile.Model.Path); err != nil {
				return nil, err
			}
		}
		for _, modelpart := range kitfile.Model.Parts {
			if kfutils.LayerMatchesAnyFilter(modelpart, filters) {
				if err := addStep(modelpart.Digest, "modelpart", modelpart.Name, modelpart.Path); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, dataset := range kitfile.DataSets {
		if dataset.RemotePath != "" {
			continue
		}
		if kfutils.LayerMatchesAnyFilter(dataset, filters) {
			if err := addStep(dataset.Digest, "dataset", dataset.Name, dataset.Path); err != nil {
				return nil, err
			}
		}
	}
	for _, code := range kitfile.Code {
		if kfutils.LayerMatchesAnyFilter(code, filters) {
			if err := addStep(code.Digest, "code", "", code.Path); err != nil {
				return nil, err
			}
		}
	}
	for _, doc := range kitfile.Docs {
		if kfutils.LayerMatchesAnyFilter(doc, filters) {
			if err := addStep(doc.Digest, "docs", "", doc.Path); err != nil {
				return nil, err
			}
		}
	}
	for _, prompt := range kitfile.Prompts {
		if kfutils.LayerMatchesAnyFilter(prompt, filters) {
			if err := addStep(prompt.Digest, "prompt", prompt.Name, prompt.Path); err != nil {
				return nil, err
			}
		}
	}
	for _, server := range kitfile.MCPServers {
		if kfutils.LayerMatchesAnyFilter(server, filters) {
			if err := addStep(server.Digest, "MCP server", server.Name, server.Path); err != nil {
				return nil, err
			}
		}
	}

	return steps, nil
}

// getStoreForRef returns the appropriate store (local or remote) for a ModelKit reference.
func getStoreForRef(ctx context.Context, opts *UnpackOptions) (oras.Target, error) {
	return getStore(ctx, opts, local.NewLocalRepo)
}

// getIndexStoreForRef finds a ModelKit index for the reference, in local index storage or
// the registry; a local ModelKit with the same name is not considered.
func getIndexStoreForRef(ctx context.Context, opts *UnpackOptions) (oras.Target, error) {
	return getStore(ctx, opts, local.NewLocalIndexRepo)
}

// localIndexExists reports whether the reference names a ModelKit index in local storage.
func localIndexExists(ctx context.Context, opts *UnpackOptions) bool {
	indexRepo, err := local.NewLocalIndexRepo(constants.StoragePath(opts.ConfigHome), opts.ModelRef)
	if err != nil {
		return false
	}
	_, err = indexRepo.Resolve(ctx, opts.ModelRef.Reference)
	return err == nil
}

func errIndexNeedsLabels(ref *registry.Reference) error {
	return fmt.Errorf("reference %s is a ModelKit index; select the ModelKit to unpack with --label (-l). 'kit index info' lists its ModelKits and their labels",
		artifact.FormatRepositoryForDisplay(ref.String()))
}

func getStore(ctx context.Context, opts *UnpackOptions, openLocal func(string, *registry.Reference) (local.LocalRepo, error)) (oras.Target, error) {
	storageHome := constants.StoragePath(opts.ConfigHome)
	localRepo, err := openLocal(storageHome, opts.ModelRef)
	if err != nil {
		return nil, fmt.Errorf("failed to read local storage: %w", err)
	}

	if _, err := localRepo.Resolve(ctx, opts.ModelRef.Reference); err == nil {
		// Reference is present in local storage
		return localRepo, nil
	}

	if opts.ModelRef.Registry == artifact.DefaultRegistry {
		return nil, fmt.Errorf("not found")
	}
	// Not in local storage, check remote
	repo, err := remote.NewRepository(ctx, opts.ModelRef.Registry, opts.ModelRef.Repository, &opts.NetworkOptions)
	if err != nil {
		return nil, fmt.Errorf("could not resolve repository %s in registry %s", opts.ModelRef.Repository, opts.ModelRef.Registry)
	}
	if _, err := repo.Resolve(ctx, opts.ModelRef.Reference); err != nil {
		if errors.Is(err, errdef.ErrNotFound) {
			return nil, fmt.Errorf("reference %s is not present in local storage and could not be found in remote", opts.ModelRef.String())
		}
		return nil, fmt.Errorf("unexpected error retrieving reference from remote: %w", err)
	}

	return repo, nil
}

// resolveIndexEntry swaps a reference to a ModelKit index for the entry its labels select,
// returning options and a store for the ModelKit to unpack. Anything that is not a ModelKit
// index is returned untouched, with a warning when labels were given for it.
func resolveIndexEntry(ctx context.Context, opts *UnpackOptions, store oras.Target) (*UnpackOptions, oras.Target, error) {
	desc, err := store.Resolve(ctx, opts.ModelRef.Reference)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to resolve %s: %w", opts.ModelRef.String(), err)
	}
	if desc.MediaType != ocispec.MediaTypeImageIndex {
		if len(opts.Labels) > 0 {
			output.Logf(output.LogLevelWarn, "Labels are ignored: %s is a ModelKit, not a ModelKit index",
				artifact.FormatRepositoryForDisplay(opts.ModelRef.String()))
		}
		return opts, store, nil
	}

	indexBytes, err := content.FetchAll(ctx, store, desc)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read index %s: %w", opts.ModelRef.String(), err)
	}
	idx, err := index.ParseIndex(indexBytes)
	if errors.Is(err, index.ErrNotAKitIndex) {
		return nil, nil, fmt.Errorf("reference %s is not a ModelKit", opts.ModelRef.String())
	} else if err != nil {
		return nil, nil, err
	}
	if len(opts.Labels) == 0 {
		return nil, nil, errIndexNeedsLabels(opts.ModelRef)
	}
	entry, err := index.SelectEntry(idx, opts.Labels, opts.ModelRef)
	if err != nil {
		return nil, nil, err
	}
	named := index.EntryReference(entry, opts.ModelRef)
	if named == "" {
		named = entry.Digest.String()
	}
	output.Infof("Index %s refers to ModelKit %s", artifact.FormatRepositoryForDisplay(opts.ModelRef.String()), named)

	entryRef := *opts.ModelRef
	entryRef.Reference = entry.Digest.String()
	entryOpts := *opts
	entryOpts.ModelRef = &entryRef

	entryStore, err := getStoreForRef(ctx, &entryOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to find ModelKit %s: %w", entry.Digest, err)
	}
	return &entryOpts, entryStore, nil
}

func getIndex(list []string, s string) int {
	for idx, item := range list {
		if s == item {
			return idx
		}
	}
	return -1
}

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

package filesystem

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/kitops-ml/kitops/pkg/artifact"
	"github.com/kitops-ml/kitops/pkg/lib/constants/mediatype"
	"github.com/kitops-ml/kitops/pkg/lib/filesystem/cache"
	"github.com/kitops-ml/kitops/pkg/lib/filesystem/ignore"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/require"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/content/memory"
)

// TestSaveModelToNonLocalTarget verifies that SaveModel can write directly to an arbitrary
// oras.Target (such as a remote registry) without requiring a local.LocalRepo, which is what
// allows `kit pack --push` to stream a modelkit straight to a registry without persisting it
// to local storage first.
func TestSaveModelToNonLocalTarget(t *testing.T) {
	tmpDir := t.TempDir()
	cache.SetCacheHome(t.TempDir())
	t.Cleanup(func() { cache.SetCacheHome(os.TempDir()) })
	codeDir := filepath.Join(tmpDir, "code")
	require.NoError(t, os.Mkdir(codeDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(codeDir, "main.py"), []byte("print('hi')"), 0644))

	kitfile := &artifact.KitFile{
		ManifestVersion: "1.0.0",
		Code:            []artifact.Code{{Path: "code"}},
	}
	ignorePaths, err := ignore.NewFromContext(tmpDir, kitfile)
	require.NoError(t, err)

	target := memory.New()
	ctx := context.Background()
	manifestDesc, err := SaveModel(ctx, target, kitfile, ignorePaths, &SaveModelOptions{
		ModelFormat: mediatype.KitFormat,
		Compression: mediatype.NoneCompression,
		LayerFormat: mediatype.TarFormat,
		ContextDir:  tmpDir,
	})
	require.NoError(t, err)

	exists, err := target.Exists(ctx, *manifestDesc)
	require.NoError(t, err)
	require.True(t, exists, "manifest should be pushed directly to the target")
}

func TestSaveModelWithNoLayers(t *testing.T) {
	tmpDir := t.TempDir()
	cache.SetCacheHome(t.TempDir())
	t.Cleanup(func() { cache.SetCacheHome(os.TempDir()) })

	kitfile := &artifact.KitFile{ManifestVersion: "1.0.0"}
	ignorePaths, err := ignore.NewFromContext(tmpDir, kitfile)
	require.NoError(t, err)

	target := memory.New()
	ctx := context.Background()
	manifestDesc, err := SaveModel(ctx, target, kitfile, ignorePaths, &SaveModelOptions{
		ModelFormat: mediatype.KitFormat,
		Compression: mediatype.NoneCompression,
		LayerFormat: mediatype.TarFormat,
		ContextDir:  tmpDir,
	})
	require.NoError(t, err)

	manifestBytes, err := content.FetchAll(ctx, target, *manifestDesc)
	require.NoError(t, err)
	var manifest ocispec.Manifest
	require.NoError(t, json.Unmarshal(manifestBytes, &manifest))
	require.NotNil(t, manifest.Layers)
	require.Empty(t, manifest.Layers)
}

func TestSaveModelUsesContextDir(t *testing.T) {
	tmpDir := t.TempDir()
	cache.SetCacheHome(t.TempDir())
	t.Cleanup(func() { cache.SetCacheHome(os.TempDir()) })
	contextDir := filepath.Join(tmpDir, "context")
	require.NoError(t, os.MkdirAll(filepath.Join(contextDir, "code"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(contextDir, "code", "main.py"), []byte("print('hi')"), 0644))
	symlinkDir := filepath.Join(tmpDir, "context-link")
	require.NoError(t, os.Symlink(contextDir, symlinkDir))

	// The current directory must have no effect on which files are packed
	t.Chdir(t.TempDir())

	kitfile := &artifact.KitFile{
		ManifestVersion: "1.0.0",
		Code:            []artifact.Code{{Path: "code"}},
	}
	ignorePaths, err := ignore.NewFromContext(contextDir, kitfile)
	require.NoError(t, err)

	target := memory.New()
	ctx := context.Background()
	opts := &SaveModelOptions{
		ModelFormat: mediatype.KitFormat,
		Compression: mediatype.NoneCompression,
		LayerFormat: mediatype.TarFormat,
		ContextDir:  symlinkDir,
	}
	manifestDesc, err := SaveModel(ctx, target, kitfile, ignorePaths, opts)
	require.NoError(t, err)
	require.Equal(t, symlinkDir, opts.ContextDir, "SaveModel should not modify the provided options")

	manifestBytes, err := content.FetchAll(ctx, target, *manifestDesc)
	require.NoError(t, err)
	var manifest ocispec.Manifest
	require.NoError(t, json.Unmarshal(manifestBytes, &manifest))
	require.Len(t, manifest.Layers, 1)

	layerBytes, err := content.FetchAll(ctx, target, manifest.Layers[0])
	require.NoError(t, err)
	var names []string
	tr := tar.NewReader(bytes.NewReader(layerBytes))
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		names = append(names, header.Name)
	}
	require.Contains(t, names, "code/main.py")
}

func TestSaveModelRequiresContextDir(t *testing.T) {
	kitfile := &artifact.KitFile{ManifestVersion: "1.0.0"}
	_, err := SaveModel(context.Background(), memory.New(), kitfile, nil, &SaveModelOptions{
		ModelFormat: mediatype.KitFormat,
		Compression: mediatype.NoneCompression,
		LayerFormat: mediatype.TarFormat,
	})
	require.ErrorContains(t, err, "context directory must be specified")
}

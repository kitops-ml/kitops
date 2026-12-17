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
	"bytes"
	"encoding/json"
	"testing"

	"github.com/kitops-ml/kitops/pkg/artifact"
	"github.com/kitops-ml/kitops/pkg/lib/constants"
	"github.com/kitops-ml/kitops/pkg/lib/constants/mediatype"
	modelspecv1 "github.com/modelpack/model-spec/specs-go/v1"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"oras.land/oras-go/v2/content/memory"
)

func pushBlob(t *testing.T, store *memory.Store, mediaType string, content []byte) ocispec.Descriptor {
	t.Helper()
	desc := ocispec.Descriptor{
		MediaType: mediaType,
		Digest:    digest.FromBytes(content),
		Size:      int64(len(content)),
	}
	exists, err := store.Exists(t.Context(), desc)
	require.NoError(t, err)
	if !exists {
		require.NoError(t, store.Push(t.Context(), desc, bytes.NewReader(content)))
	}
	return desc
}

func pushJSON(t *testing.T, store *memory.Store, mediaType string, v any) ocispec.Descriptor {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return pushBlob(t, store, mediaType, data)
}

func TestGetConfig(t *testing.T) {
	ctx := t.Context()
	store := memory.New()
	kf := &artifact.KitFile{
		ManifestVersion: "1.0",
		Package:         artifact.Package{Name: "test-model"},
	}

	kfDesc := pushJSON(t, store, mediatype.KitConfigMediaType.String(), kf)
	gotKF, err := GetConfig(ctx, store, kfDesc)
	require.NoError(t, err)
	assert.Equal(t, "test-model", gotKF.Package.Name)

	// Push "{}" so FetchAll succeeds and only the media type checks reject empty/wrong descriptors.
	emptyDesc := pushBlob(t, store, "", []byte("{}"))
	emptyJSONDesc := pushBlob(t, store, ocispec.MediaTypeEmptyJSON, []byte("{}"))
	for _, desc := range []ocispec.Descriptor{emptyDesc, emptyJSONDesc, ocispec.DescriptorEmptyJSON} {
		_, err = GetConfig(ctx, store, desc)
		require.ErrorContains(t, err, "does not have a config section")
	}

	wrongDesc := pushJSON(t, store, ocispec.MediaTypeImageConfig, kf)
	_, err = GetConfig(ctx, store, wrongDesc)
	require.ErrorContains(t, err, "does not describe a Kitfile")
}

func TestGetModelPackConfig(t *testing.T) {
	ctx := t.Context()
	store := memory.New()
	mpCfg := &modelspecv1.Model{
		Descriptor: modelspecv1.ModelDescriptor{Name: "test-modelpack"},
	}

	mpDesc := pushJSON(t, store, mediatype.ModelPackConfigMediaType.String(), mpCfg)
	gotCfg, err := GetModelPackConfig(ctx, store, mpDesc)
	require.NoError(t, err)
	require.NotNil(t, gotCfg)
	assert.Equal(t, "test-modelpack", gotCfg.Descriptor.Name)

	emptyDesc := pushBlob(t, store, "", []byte("{}"))
	emptyJSONDesc := pushBlob(t, store, ocispec.MediaTypeEmptyJSON, []byte("{}"))
	for _, desc := range []ocispec.Descriptor{emptyDesc, emptyJSONDesc, ocispec.DescriptorEmptyJSON} {
		_, err = GetModelPackConfig(ctx, store, desc)
		require.ErrorContains(t, err, "does not have a config section")
	}

	wrongDesc := pushJSON(t, store, ocispec.MediaTypeImageConfig, mpCfg)
	_, err = GetModelPackConfig(ctx, store, wrongDesc)
	require.ErrorContains(t, err, "does not describe a ModelPack config")
}

func TestGetKitfileForManifest(t *testing.T) {
	ctx := t.Context()
	store := memory.New()
	kfBytes, err := json.Marshal(&artifact.KitFile{
		ManifestVersion: "1.0",
		Package:         artifact.Package{Name: "resolved-model"},
	})
	require.NoError(t, err)

	mpWithKF := &ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: mediatype.ArtifactTypeModelManifest,
		Config:       ocispec.DescriptorEmptyJSON,
		Annotations:  map[string]string{constants.KitfileJsonAnnotation: string(kfBytes)},
	}
	gotKF, err := GetKitfileForManifest(ctx, store, mpWithKF)
	require.NoError(t, err)
	assert.Equal(t, "resolved-model", gotKF.Package.Name)

	mpNoKF := &ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: mediatype.ArtifactTypeModelManifest,
		Config:       ocispec.DescriptorEmptyJSON,
	}
	_, err = GetKitfileForManifest(ctx, store, mpNoKF)
	require.ErrorIs(t, err, ErrNoKitfile)

	mpInvalidKF := &ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: mediatype.ArtifactTypeModelManifest,
		Config:       ocispec.DescriptorEmptyJSON,
		Annotations:  map[string]string{constants.KitfileJsonAnnotation: "{invalid"},
	}
	_, err = GetKitfileForManifest(ctx, store, mpInvalidKF)
	require.ErrorContains(t, err, "failed to parse config")

	plainManifest := &ocispec.Manifest{
		MediaType: ocispec.MediaTypeImageManifest,
		Config:    ocispec.DescriptorEmptyJSON,
	}
	_, err = GetKitfileForManifest(ctx, store, plainManifest)
	require.ErrorIs(t, err, ErrNotAModelKit)
}

func TestGetManifestAndKitfile(t *testing.T) {
	ctx := t.Context()
	store := memory.New()

	mpNoKFDesc := pushJSON(t, store, ocispec.MediaTypeImageManifest, ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: mediatype.ArtifactTypeModelManifest,
		Config:       ocispec.DescriptorEmptyJSON,
	})
	gotManifest, gotKF, err := GetManifestAndKitfile(ctx, store, mpNoKFDesc)
	require.ErrorIs(t, err, ErrNoKitfile)
	require.NotNil(t, gotManifest)
	assert.Equal(t, mediatype.ArtifactTypeModelManifest, gotManifest.ArtifactType)
	assert.Nil(t, gotKF)

	missingDesc := ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageManifest,
		Digest:    digest.FromString("missing-manifest"),
		Size:      int64(len("missing-manifest")),
	}
	gotManifest, gotKF, err = GetManifestAndKitfile(ctx, store, missingDesc)
	require.ErrorContains(t, err, "failed to read manifest")
	assert.Nil(t, gotManifest)
	assert.Nil(t, gotKF)
}

func TestResolveManifest(t *testing.T) {
	ctx := t.Context()
	store := memory.New()

	plainDesc := pushJSON(t, store, ocispec.MediaTypeImageManifest, ocispec.Manifest{
		MediaType: ocispec.MediaTypeImageManifest,
		Config:    ocispec.DescriptorEmptyJSON,
	})
	require.NoError(t, store.Tag(ctx, plainDesc, "plain"))

	gotDesc, gotManifest, err := ResolveManifest(ctx, store, "plain")
	require.ErrorIs(t, err, ErrNotAModelKit)
	assert.Equal(t, ocispec.DescriptorEmptyJSON, gotDesc)
	assert.Nil(t, gotManifest)
}

func TestResolveManifestAndConfig(t *testing.T) {
	ctx := t.Context()
	store := memory.New()

	cfgDesc := pushJSON(t, store, mediatype.KitConfigMediaType.String(), &artifact.KitFile{
		ManifestVersion: "1.0",
		Package:         artifact.Package{Name: "resolved-model"},
	})
	manifestDesc := pushJSON(t, store, ocispec.MediaTypeImageManifest, ocispec.Manifest{
		MediaType: ocispec.MediaTypeImageManifest,
		Config:    cfgDesc,
	})
	require.NoError(t, store.Tag(ctx, manifestDesc, "v1.0.0"))

	gotDesc, gotManifest, gotKF, err := ResolveManifestAndConfig(ctx, store, "v1.0.0")
	require.NoError(t, err)
	require.NotNil(t, gotManifest)
	require.NotNil(t, gotKF)
	assert.Equal(t, manifestDesc.Digest, gotDesc.Digest)
	assert.Equal(t, cfgDesc.Digest, gotManifest.Config.Digest)
	assert.Equal(t, "resolved-model", gotKF.Package.Name)

	mpNoKFDesc := pushJSON(t, store, ocispec.MediaTypeImageManifest, ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: mediatype.ArtifactTypeModelManifest,
		Config:       ocispec.DescriptorEmptyJSON,
	})
	require.NoError(t, store.Tag(ctx, mpNoKFDesc, "mp-no-kf"))

	gotDesc, gotManifest, gotKF, err = ResolveManifestAndConfig(ctx, store, "mp-no-kf")
	require.ErrorIs(t, err, ErrNoKitfile)
	require.NotNil(t, gotManifest)
	assert.Equal(t, mpNoKFDesc.Digest, gotDesc.Digest)
	assert.Equal(t, mediatype.ArtifactTypeModelManifest, gotManifest.ArtifactType)
	assert.Nil(t, gotKF)

	gotDesc, gotManifest, gotKF, err = ResolveManifestAndConfig(ctx, store, "missing-tag")
	require.ErrorContains(t, err, "not found in repository")
	assert.Equal(t, ocispec.DescriptorEmptyJSON, gotDesc)
	assert.Nil(t, gotManifest)
	assert.Nil(t, gotKF)
}

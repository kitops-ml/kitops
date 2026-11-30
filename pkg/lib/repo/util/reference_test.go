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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kitops-ml/kitops/pkg/artifact"
	"github.com/kitops-ml/kitops/pkg/lib/constants"
	"github.com/kitops-ml/kitops/pkg/lib/constants/mediatype"
	modelspecv1 "github.com/modelpack/model-spec/specs-go/v1"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content/memory"
	"oras.land/oras-go/v2/registry"
)

func TestRepoPath(t *testing.T) {
	ref, err := registry.ParseReference("ghcr.io/acme/llama-3:v1")
	if err != nil {
		t.Fatalf("ParseReference failed: %v", err)
	}
	got := RepoPath("/var/lib/kitops", &ref)
	want := filepath.Join("/var/lib/kitops", "ghcr.io", "acme/llama-3")
	if got != want {
		t.Errorf("RepoPath() = %q, want %q", got, want)
	}
}

func TestModelKitSize(t *testing.T) {
	tests := []struct {
		name     string
		manifest *ocispec.Manifest
		want     int64
	}{
		{
			name:     "empty manifest",
			manifest: &ocispec.Manifest{},
			want:     0,
		},
		{
			name: "sums layer sizes",
			manifest: &ocispec.Manifest{
				Layers: []ocispec.Descriptor{
					{Size: 1024},
					{Size: 2048},
					{Size: 512},
				},
			},
			want: 3584,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ModelKitSize(tc.manifest); got != tc.want {
				t.Errorf("ModelKitSize() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestGetConfigAndGetModelPackConfig(t *testing.T) {
	ctx := context.Background()
	store := memory.New()

	kf := &artifact.KitFile{
		ManifestVersion: "1.0",
		Package: artifact.Package{
			Name: "test-model",
		},
	}
	kfBytes, err := json.Marshal(kf)
	if err != nil {
		t.Fatalf("marshal kitfile: %v", err)
	}
	kfDesc, err := pushBytes(ctx, store, mediatype.KitConfigMediaType.String(), kfBytes)
	if err != nil {
		t.Fatalf("push kitfile: %v", err)
	}

	gotKF, err := GetConfig(ctx, store, kfDesc)
	if err != nil {
		t.Fatalf("GetConfig() unexpected error: %v", err)
	}
	if gotKF.Package.Name != "test-model" {
		t.Errorf("got model name %q, want %q", gotKF.Package.Name, "test-model")
	}

	if _, err := GetConfig(ctx, store, ocispec.DescriptorEmptyJSON); err == nil {
		t.Errorf("GetConfig() with empty JSON descriptor expected error, got nil")
	}

	wrongMediaDesc := kfDesc
	wrongMediaDesc.MediaType = ocispec.MediaTypeImageConfig
	if _, err := GetConfig(ctx, store, wrongMediaDesc); err == nil {
		t.Errorf("GetConfig() with non-kitfile media type expected error, got nil")
	}

	mpCfg := &modelspecv1.Model{}
	mpBytes, err := json.Marshal(mpCfg)
	if err != nil {
		t.Fatalf("marshal modelpack config: %v", err)
	}
	mpDesc, err := pushBytes(ctx, store, mediatype.ModelPackConfigMediaType.String(), mpBytes)
	if err != nil {
		t.Fatalf("push modelpack config: %v", err)
	}

	if _, err := GetModelPackConfig(ctx, store, mpDesc); err != nil {
		t.Errorf("GetModelPackConfig() unexpected error: %v", err)
	}
	if _, err := GetModelPackConfig(ctx, store, ocispec.DescriptorEmptyJSON); err == nil {
		t.Errorf("GetModelPackConfig() with empty descriptor expected error, got nil")
	}
	wrongMPDesc := mpDesc
	wrongMPDesc.MediaType = ocispec.MediaTypeImageConfig
	if _, err := GetModelPackConfig(ctx, store, wrongMPDesc); err == nil {
		t.Errorf("GetModelPackConfig() with wrong media type expected error, got nil")
	}
}

func TestGetManifestAndResolveHelpers(t *testing.T) {
	ctx := context.Background()
	store := memory.New()

	kf := &artifact.KitFile{
		ManifestVersion: "1.0",
		Package: artifact.Package{
			Name: "resolved-model",
		},
	}
	kfBytes, err := json.Marshal(kf)
	if err != nil {
		t.Fatalf("marshal kitfile: %v", err)
	}
	cfgDesc, err := pushBytes(ctx, store, mediatype.KitConfigMediaType.String(), kfBytes)
	if err != nil {
		t.Fatalf("push config: %v", err)
	}

	kitManifest := ocispec.Manifest{
		MediaType: ocispec.MediaTypeImageManifest,
		Config:    cfgDesc,
		Layers: []ocispec.Descriptor{
			{Size: 4096},
		},
	}
	manifestBytes, err := json.Marshal(kitManifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	manifestDesc, err := pushBytes(ctx, store, ocispec.MediaTypeImageManifest, manifestBytes)
	if err != nil {
		t.Fatalf("push manifest: %v", err)
	}
	if err := store.Tag(ctx, manifestDesc, "v1.0.0"); err != nil {
		t.Fatalf("tag manifest: %v", err)
	}

	gotManifest, gotKF, err := GetManifestAndKitfile(ctx, store, manifestDesc)
	if err != nil {
		t.Fatalf("GetManifestAndKitfile() error: %v", err)
	}
	if ModelKitSize(gotManifest) != 4096 {
		t.Errorf("ModelKitSize() = %d, want 4096", ModelKitSize(gotManifest))
	}
	if gotKF.Package.Name != "resolved-model" {
		t.Errorf("got kitfile name %q, want %q", gotKF.Package.Name, "resolved-model")
	}

	_, resolvedManifest, resolvedKF, err := ResolveManifestAndConfig(ctx, store, "v1.0.0")
	if err != nil {
		t.Fatalf("ResolveManifestAndConfig() error: %v", err)
	}
	if resolvedManifest.Config.Digest != cfgDesc.Digest || resolvedKF.Package.Name != "resolved-model" {
		t.Errorf("unexpected resolved manifest/kitfile")
	}

	plainManifest := ocispec.Manifest{
		MediaType: ocispec.MediaTypeImageManifest,
		Config:    ocispec.DescriptorEmptyJSON,
	}
	plainBytes, _ := json.Marshal(plainManifest)
	plainDesc, err := pushBytes(ctx, store, ocispec.MediaTypeImageManifest, plainBytes)
	if err != nil {
		t.Fatalf("push plain manifest: %v", err)
	}
	if _, err := GetManifest(ctx, store, plainDesc); !errors.Is(err, ErrNotAModelKit) {
		t.Errorf("GetManifest() error = %v, want %v", err, ErrNotAModelKit)
	}

	mpNoKF := ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: mediatype.ArtifactTypeModelManifest,
		Config:       ocispec.DescriptorEmptyJSON,
	}
	if _, err := GetKitfileForManifest(ctx, store, &mpNoKF); !errors.Is(err, ErrNoKitfile) {
		t.Errorf("GetKitfileForManifest() without annotation error = %v, want %v", err, ErrNoKitfile)
	}

	mpWithKF := ocispec.Manifest{
		MediaType:    ocispec.MediaTypeImageManifest,
		ArtifactType: mediatype.ArtifactTypeModelManifest,
		Config:       ocispec.DescriptorEmptyJSON,
		Annotations: map[string]string{
			constants.KitfileJsonAnnotation: string(kfBytes),
		},
	}
	decodedKF, err := GetKitfileForManifest(ctx, store, &mpWithKF)
	if err != nil {
		t.Fatalf("GetKitfileForManifest() with annotation error: %v", err)
	}
	if decodedKF.Package.Name != "resolved-model" {
		t.Errorf("decoded model name = %q, want %q", decodedKF.Package.Name, "resolved-model")
	}

	if _, _, err := ResolveManifest(ctx, store, "missing-tag"); err == nil {
		t.Errorf("ResolveManifest() for missing tag expected error, got nil")
	}
}

func pushBytes(ctx context.Context, store *memory.Store, mediaType string, data []byte) (ocispec.Descriptor, error) {
	desc, err := generateDescriptor(mediaType, data)
	if err != nil {
		return ocispec.DescriptorEmptyJSON, err
	}
	if err := store.Push(ctx, desc, bytes.NewReader(data)); err != nil {
		return ocispec.DescriptorEmptyJSON, err
	}
	return desc, nil
}

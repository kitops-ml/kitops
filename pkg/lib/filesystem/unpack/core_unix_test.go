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

//go:build unix

package unpack

import (
	"archive/tar"
	"bytes"
	"fmt"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/kitops-ml/kitops/pkg/lib/constants/mediatype"
	modelspecv1 "github.com/modelpack/model-spec/specs-go/v1"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnpackLayer_ClosesEachFile(t *testing.T) {
	const numFiles = 200
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for i := range numFiles {
		data := fmt.Appendf(nil, "%d\n", i)
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: fmt.Sprintf("data/f%d.txt", i), Mode: 0644, Size: int64(len(data)), Typeflag: tar.TypeReg}))
		_, err := tw.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	blob := buf.Bytes()

	mediaType := "application/vnd.kitops.modelkit.dataset.v1.tar"
	mt, err := mediatype.ParseMediaType(mediaType)
	require.NoError(t, err)
	desc := ocispec.Descriptor{
		MediaType:   mediaType,
		Digest:      digest.FromBytes(blob),
		Size:        int64(len(blob)),
		Annotations: map[string]string{modelspecv1.AnnotationFilepath: "data"},
	}

	// Keep the open file limit well below numFiles, so the layer can only be unpacked if each file is closed after
	// it is written.
	var limit syscall.Rlimit
	require.NoError(t, syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit))
	lowered := limit
	lowered.Cur = 64
	require.NoError(t, syscall.Setrlimit(syscall.RLIMIT_NOFILE, &lowered))
	t.Cleanup(func() {
		require.NoError(t, syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit))
	})

	unpackDir := t.TempDir()
	err = unpackLayer(t.Context(), &fixedBlobStore{blob: blob}, desc, unpackDir, "", false, false, mt)
	require.NoError(t, err)
	for i := range numFiles {
		assert.FileExists(t, filepath.Join(unpackDir, "data", fmt.Sprintf("f%d.txt", i)))
	}
}

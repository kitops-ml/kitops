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

package network

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/kitops-ml/kitops/pkg/cmd/options"
	"github.com/kitops-ml/kitops/pkg/lib/constants"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultClient(t *testing.T) {
	client, err := DefaultClient(&options.NetworkOptions{
		TLSVerify: true,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"kitops-cli/" + constants.Version}, client.Header.Values("User-Agent"))
}

func TestDefaultClientTLSVerifyAndTrustCert(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	strictClient, err := DefaultClient(&options.NetworkOptions{
		TLSVerify: true,
	})
	require.NoError(t, err)
	_, err = strictClient.Client.Get(srv.URL)
	require.Error(t, err)

	insecureClient, err := DefaultClient(&options.NetworkOptions{
		TLSVerify: false,
	})
	require.NoError(t, err)
	resp, err := insecureClient.Client.Get(srv.URL)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	certPath := filepath.Join(t.TempDir(), "server.crt")
	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: srv.Certificate().Raw,
	})
	require.NoError(t, os.WriteFile(certPath, certPEM, 0o600))

	trustedClient, err := DefaultClient(&options.NetworkOptions{
		TLSVerify:         true,
		TLSTrustCertPaths: []string{certPath},
	})
	require.NoError(t, err)
	resp, err = trustedClient.Client.Get(srv.URL)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestDefaultClientErrors(t *testing.T) {
	_, err := DefaultClient(&options.NetworkOptions{
		TLSVerify: true,
		Proxy:     "://bad-proxy-url",
	})
	assert.ErrorContains(t, err, "invalid proxy URL")

	_, err = DefaultClient(&options.NetworkOptions{
		TLSVerify:         true,
		TLSTrustCertPaths: []string{filepath.Join(t.TempDir(), "missing.crt")},
	})
	assert.ErrorContains(t, err, "error reading certificate")

	_, err = DefaultClient(&options.NetworkOptions{
		TLSVerify:         true,
		ClientCertPath:    filepath.Join(t.TempDir(), "missing.crt"),
		ClientCertKeyPath: filepath.Join(t.TempDir(), "missing.key"),
	})
	assert.ErrorContains(t, err, "failed to read certificate")
}

func TestClientWithAuth(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "credentials.json")
	store, err := NewCredentialStore(storePath)
	require.NoError(t, err)

	client, err := ClientWithAuth(store, &options.NetworkOptions{
		TLSVerify: true,
	})
	require.NoError(t, err)
	assert.NotNil(t, client.Credential)
}

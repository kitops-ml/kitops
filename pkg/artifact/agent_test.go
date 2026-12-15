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

package artifact

import (
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
)

func loadKitfile(t *testing.T, contents string) (*KitFile, error) {
	t.Helper()
	kf := &KitFile{}
	err := kf.LoadModel(io.NopCloser(strings.NewReader(contents)))
	return kf, err
}

func TestAgentBlockValid(t *testing.T) {
	kf, err := loadKitfile(t, `
manifestVersion: 1.0.0
package:
  name: my-agent
prompts:
  - path: CLAUDE.md
  - name: review
    path: .claude/skills/review/
mcpServers:
  - name: postgres
    path: postgres.mcpb
model:
  name: llama3-8b
  path: models/llama3
agent:
  framework: claude-code
  needs:
    - name: GITHUB_TOKEN
      from:
        envFrom: GITHUB_TOKEN
    - name: LOG_LEVEL
      from:
        text: debug
    - name: AWS_WEB_IDENTITY_TOKEN_FILE
      target: file
      mountPath: /run/creds/token
      from:
        oidc:
          audience: sts.amazonaws.com
    - name: ANTHROPIC_KEY
  includes:
    - name: github
      type: mcp
      source:
        endpoint: https://api.githubcopilot.com/mcp/
      transport: http
      headers:
        Authorization: Bearer ${needs.GITHUB_TOKEN}
      tools: [create_issue, list_issues]
    - name: postgres
      type: mcp
      source:
        modelkit: ./postgres
    - name: primary-llm
      type: llm
      source:
        model: anthropic/claude-opus-4-5
      credential: ANTHROPIC_KEY
      config:
        maxTokens: "8192"
    - name: strict-tools
      type: policy
      source:
        modelkit: jozu.com/policies/strict-tools:v1
    - name: review
      type: skill
      source:
        modelkit: ./review
    - name: local-llm
      type: llm
      source:
        modelkit: ./llama3-8b
`)
	if err != nil {
		t.Fatalf("expected a valid Kitfile, got: %s", err)
	}
	if kf.Agent == nil || kf.Agent.Framework != "claude-code" {
		t.Fatalf("agent block did not parse: %+v", kf.Agent)
	}
	if len(kf.Agent.Includes) != 6 || len(kf.Agent.Needs) != 4 {
		t.Errorf("got %d modules and %d needs", len(kf.Agent.Includes), len(kf.Agent.Needs))
	}
	if tools := kf.Agent.Includes[0].Tools; !reflect.DeepEqual(tools, []string{"create_issue", "list_issues"}) {
		t.Errorf("github tools: %v", tools)
	}
	if credential := kf.Agent.Includes[2].Credential; credential != "ANTHROPIC_KEY" {
		t.Errorf("primary-llm credential: %q", credential)
	}
}

func TestAgentBlockValidationErrors(t *testing.T) {
	tests := []struct {
		name     string
		agent    string
		wantErr  string
		describe string
	}{
		{
			name:     "no framework",
			agent:    "agent:\n  needs: []\n",
			wantErr:  "must specify a framework",
			describe: "a definition has to name a framework",
		},
		{
			name:     "invalid need name",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: not-a-valid-name\n",
			wantErr:  "invalid name",
			describe: "need names are used as environment variable names",
		},
		{
			name:     "duplicate need",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: TOKEN\n    - name: TOKEN\n",
			wantErr:  "duplicate agent need",
			describe: "names must be unique",
		},
		{
			name:     "mountPath on env target",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: TOKEN\n      mountPath: /run/token\n",
			wantErr:  "must not set mountPath",
			describe: "mountPath belongs to file targets",
		},
		{
			name:     "file target without mountPath",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: TOKEN\n      target: file\n",
			wantErr:  "must set mountPath",
			describe: "a file target needs somewhere to land",
		},
		{
			name:     "two resolvers on one need",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: TOKEN\n      from:\n        envFrom: A\n        text: b\n",
			wantErr:  "more than one resolver",
			describe: "exactly one resolver kind per need",
		},
		{
			name:     "oidc without file target",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: TOKEN\n      from:\n        oidc:\n          audience: sts\n",
			wantErr:  "requires target 'file'",
			describe: "oidc writes a JWT to a path",
		},
		{
			name:     "unknown module type",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: widget\n",
			wantErr:  "invalid type",
			describe: "four module types are defined",
		},
		{
			name:     "remote mcp without transport",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        endpoint: https://e.example.com\n",
			wantErr:  "must specify transport",
			describe: "a remote endpoint needs a transport",
		},
		{
			name:     "local mcp with transport",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: jozu.com/mcps/filesystem:v1\n      transport: http\n",
			wantErr:  "must not specify transport",
			describe: "local servers are always stdio",
		},
		{
			name:     "local mcp with headers",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: jozu.com/mcps/filesystem:v1\n      headers:\n        A: b\n",
			wantErr:  "must not specify headers",
			describe: "headers apply to remote servers only",
		},
		{
			name:     "two mcp sources",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: jozu.com/mcps/filesystem:v1\n        endpoint: https://e.example.com\n",
			wantErr:  "exactly one of source.modelkit or source.endpoint",
			describe: "a module refers to one thing",
		},
		{
			name:     "relative mcp reference names no entry",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: ./missing\n",
			wantErr:  "is not an entry of mcpServers",
			describe: "the bundle has to be packed in this ModelKit",
		},
		{
			name:     "empty relative reference",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: ./\n",
			wantErr:  "empty relative source.modelkit",
			describe: "the prefix alone names nothing",
		},
		{
			name:     "relative reference on a policy",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: policy\n      source:\n        modelkit: ./strict\n",
			wantErr:  "has no policy section",
			describe: "a Kitfile packs no policies",
		},
		{
			name:     "relative skill reference names no entry",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: skill\n      source:\n        modelkit: ./missing\n",
			wantErr:  "is not an entry of prompts",
			describe: "the skill has to be packed in this ModelKit",
		},
		{
			name:     "relative skill reference names two entries",
			agent:    "prompts:\n  - name: dup\n    path: a/\n  - name: dup\n    path: b/\nagent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: skill\n      source:\n        modelkit: ./dup\n",
			wantErr:  "names more than one entry of prompts",
			describe: "a module names one entry",
		},
		{
			name:     "skill with an endpoint",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: skill\n      source:\n        modelkit: a/b:v1\n        endpoint: https://e.example.com\n",
			wantErr:  "may only specify source.modelkit",
			describe: "skills come from ModelKits",
		},
		{
			name:     "relative llm reference with no model",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: llm\n      source:\n        modelkit: ./llama\n",
			wantErr:  "is not the name of this Kitfile's model",
			describe: "the model has to be packed in this ModelKit",
		},
		{
			name:     "relative llm reference with another name",
			agent:    "model:\n  name: other\n  path: m/\nagent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: llm\n      source:\n        modelkit: ./llama\n",
			wantErr:  "is not the name of this Kitfile's model",
			describe: "the reference is by the model's name",
		},
		{
			name:     "relative llm reference with an endpoint",
			agent:    "model:\n  name: llama\n  path: m/\nagent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: llm\n      source:\n        modelkit: ./llama\n        endpoint: https://e.example.com\n",
			wantErr:  "must not specify source.endpoint with a local",
			describe: "a served model has no remote endpoint",
		},
		{
			name:     "header references a file-target need",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: CERT\n      target: file\n      mountPath: /run/cert\n  includes:\n    - name: x\n      type: mcp\n      source:\n        endpoint: https://e.example.com\n      transport: http\n      headers:\n        Authorization: Bearer ${needs.CERT}\n",
			wantErr:  "whose target is 'file'",
			describe: "a file-target need delivers bytes to a path, not a string",
		},
		{
			name:     "header references unknown need",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        endpoint: https://e.example.com\n      transport: http\n      headers:\n        Authorization: Bearer ${needs.MISSING}\n",
			wantErr:  "references unknown need",
			describe: "a reference must resolve",
		},
		{
			name:     "header with a non-needs template",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        endpoint: https://e.example.com\n      transport: http\n      headers:\n        Authorization: Bearer ${SOME_VAR}\n",
			wantErr:  "only ${needs.NAME} references are permitted",
			describe: "the only interpolation is needs",
		},
		{
			name:     "policy with an endpoint",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: policy\n      source:\n        endpoint: https://e.example.com\n",
			wantErr:  "must specify source.modelkit",
			describe: "policies come from ModelKits",
		},
		{
			name:     "duplicate module name",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: policy\n      source:\n        modelkit: a/b:v1\n    - name: x\n      type: skill\n      source:\n        modelkit: a/c:v1\n",
			wantErr:  "duplicate agent module",
			describe: "names must be unique",
		},
		{
			name:     "module without a type",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: github\n",
			wantErr:  "must have a type",
			describe: "every module declares what it is",
		},
		{
			name:     "credential naming an unknown need",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: llm\n      source:\n        model: anthropic/claude-opus-4-5\n      credential: MISSING\n",
			wantErr:  "credential references unknown need MISSING",
			describe: "the gateway applies a declared need",
		},
		{
			name:     "credential naming a file need",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: KEY\n      target: file\n      mountPath: /run/key\n  includes:\n    - name: x\n      type: llm\n      source:\n        model: anthropic/claude-opus-4-5\n      credential: KEY\n",
			wantErr:  "whose target is 'file'",
			describe: "a credential is a value, not a file",
		},
		{
			name:     "credential without a provider",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: KEY\n  includes:\n    - name: x\n      type: llm\n      source:\n        model: claude-opus-4-5\n      credential: KEY\n",
			wantErr:  "<provider>/<model>",
			describe: "the provider prefix selects how the gateway applies the credential",
		},
		{
			name:     "credential on a local llm",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: KEY\n  includes:\n    - name: x\n      type: llm\n      source:\n        modelkit: a/b:v1\n      credential: KEY\n",
			wantErr:  "<provider>/<model>",
			describe: "a credential applies to a provider",
		},
		{
			name:     "credential on an mcp module",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: KEY\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: a/b:v1\n      credential: KEY\n",
			wantErr:  "must not specify credential",
			describe: "credential is for llm modules",
		},
		{
			name:     "egress reaching a credentialed llm endpoint",
			agent:    "agent:\n  framework: claude-code\n  needs:\n    - name: KEY\n  includes:\n    - name: corp\n      type: llm\n      source:\n        model: openai/gpt-4o\n        endpoint: https://llm.corp.example\n      credential: KEY\n  egress:\n    - \"*.corp.example\"\n",
			wantErr:  "endpoint of llm module corp",
			describe: "the gateway reaches an llm module with a credential",
		},
		{
			name:     "tools on a policy module",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: policy\n      source:\n        modelkit: a/b:v1\n      tools: [a]\n",
			wantErr:  "must not specify tools",
			describe: "tools is for mcp modules",
		},
		{
			name:     "empty tools",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: a/b:v1\n      tools: []\n",
			wantErr:  "empty tools list",
			describe: "omitting tools allows every tool",
		},
		{
			name:     "empty tool name",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: a/b:v1\n      tools: [\"\"]\n",
			wantErr:  "empty tool name",
			describe: "a tool name is one the server reports",
		},
		{
			name:     "substituted tool name",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: a/b:v1\n      tools: [\"${needs.TOOL}\"]\n",
			wantErr:  "tool names are not substituted",
			describe: "tool names are literal",
		},
		{
			name:     "duplicate tool",
			agent:    "agent:\n  framework: claude-code\n  includes:\n    - name: x\n      type: mcp\n      source:\n        modelkit: a/b:v1\n      tools: [list_issues, List_Issues]\n",
			wantErr:  "more than once",
			describe: "tool names match without regard to case",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadKitfile(t, "manifestVersion: 1.0.0\npackage:\n  name: a\n"+tt.agent)
			if err == nil {
				t.Fatalf("expected an error (%s)", tt.describe)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not mention %q (%s)", err, tt.wantErr, tt.describe)
			}
		})
	}
}

func TestAgentBlockEgress(t *testing.T) {
	kf, err := loadKitfile(t, `
manifestVersion: 1.0.0
package:
  name: a
agent:
  framework: claude-code
  egress:
    - pypi.org
    - "*.pythonhosted.org"
    - "tcp://db.internal:5432"
    - oci://ghcr.io
    - host: api.github.com
      headers:
        Authorization: "Bearer ${needs.GITHUB_TOKEN}"
    - host: artifacts.example.com
      headers:
        Authorization:
          basic: "ci:${needs.ARTIFACTS_TOKEN}"
    - host: "*.example.org"
  needs:
    - name: GITHUB_TOKEN
    - name: ARTIFACTS_TOKEN
`)
	if err != nil {
		t.Fatalf("expected a valid Kitfile, got: %s", err)
	}
	want := []AgentEgress{
		{Host: "pypi.org"},
		{Host: "*.pythonhosted.org"},
		{Host: "tcp://db.internal:5432"},
		{Host: "oci://ghcr.io"},
		{Host: "api.github.com", Headers: map[string]AgentEgressHeader{"Authorization": {Value: "Bearer ${needs.GITHUB_TOKEN}"}}},
		{Host: "artifacts.example.com", Headers: map[string]AgentEgressHeader{"Authorization": {Value: "ci:${needs.ARTIFACTS_TOKEN}", Basic: true}}},
		{Host: "*.example.org"},
	}
	if !reflect.DeepEqual(kf.Agent.Egress, want) {
		t.Errorf("got %v, want %v", kf.Agent.Egress, want)
	}

	// Both encodings write an entry back in the form it was read in.
	yamlData, err := kf.MarshalToYAML()
	if err != nil {
		t.Fatal(err)
	}
	fromYAML, err := loadKitfile(t, string(yamlData))
	if err != nil {
		t.Fatalf("the marshalled Kitfile does not load: %s\n%s", err, yamlData)
	}
	if !reflect.DeepEqual(fromYAML.Agent.Egress, want) {
		t.Errorf("yaml round trip: got %v, want %v", fromYAML.Agent.Egress, want)
	}
	jsonData, err := json.Marshal(kf.Agent)
	if err != nil {
		t.Fatal(err)
	}
	fromJSON := &Agent{}
	if err := json.Unmarshal(jsonData, fromJSON); err != nil {
		t.Fatalf("the marshalled agent block does not load: %s\n%s", err, jsonData)
	}
	if !reflect.DeepEqual(fromJSON.Egress, want) {
		t.Errorf("json round trip: got %v, want %v", fromJSON.Egress, want)
	}
}

func TestAgentEgressValidationErrors(t *testing.T) {
	const kitfile = `manifestVersion: 1.0.0
package:
  name: a
agent:
  framework: claude-code
  needs:
    - name: TOKEN
    - name: CERT
      target: file
      mountPath: /run/cert
  includes:
    - name: github
      type: mcp
      source:
        endpoint: https://api.githubcopilot.com/mcp/
      transport: http
  egress:
`
	tests := []struct {
		name    string
		egress  string
		wantErr string
	}{
		{"empty", "    - \"\"\n", "must name a host"},
		{"https scheme", "    - https://example.com\n", "has scheme https"},
		{"address", "    - 10.0.0.1\n", "names an address"},
		{"numeric last label", "    - host.123\n", "reads as an address"},
		{"hex last label", "    - host.0x1f\n", "reads as an address"},
		{"port on a bare name", "    - example.com:8080\n", "does not name a valid DNS name"},
		{"misplaced wildcard", "    - \"api.*.example.com\"\n", "must name an exact host"},
		{"tcp without a port", "    - tcp://db.internal\n", "must name a port"},
		{"tcp port 443", "    - tcp://db.internal:443\n", "must not name port 443"},
		{"tcp port out of range", "    - tcp://db.internal:70000\n", "ports run from 1 to 65535"},
		{"tcp wildcard", "    - \"tcp://*.internal:5432\"\n", "must name an exact host"},
		{"tcp path", "    - tcp://db.internal:5432/db\n", "tcp://host:port and nothing else"},
		{"oci port", "    - oci://registry.example.com:5000\n", "must not name a port"},
		{"oci repository", "    - oci://ghcr.io/org/repo\n", "oci://registry and nothing else"},
		{"mcp endpoint", "    - api.githubcopilot.com\n", "endpoint of mcp module github"},
		{"wildcard covering an mcp endpoint", "    - \"*.githubcopilot.com\"\n", "endpoint of mcp module github"},
		{"unknown entry field", "    - host: example.com\n      port: 8080\n", "field port not found in an agent egress entry"},
		{"list entry", "    - [example.com]\n", "must be a string or a mapping with host and headers"},
		{"headers on a wildcard", "    - host: \"*.example.com\"\n      headers:\n        A: b\n", "its host must be exact"},
		{"headers on tcp", "    - host: tcp://db.internal:5432\n      headers:\n        A: b\n", "its host must be a bare DNS name"},
		{"headers on an address", "    - host: 10.0.0.1\n      headers:\n        A: b\n", "names an address"},
		{"headers without a host", "    - headers:\n        A: b\n", "entry with headers must name a host"},
		{"headerless wildcard on tcp", "    - host: \"tcp://*.internal:5432\"\n", "must name an exact host"},
		{"invalid header name", "    - host: example.com\n      headers:\n        \"X Y\": b\n", "invalid header name"},
		{"gateway header", "    - host: example.com\n      headers:\n        content-length: \"1\"\n", "the gateway owns it"},
		{"proxy header", "    - host: example.com\n      headers:\n        Proxy-Authorization: b\n", "the gateway owns it"},
		{"empty header", "    - host: example.com\n      headers:\n        A: \"\"\n", "has an empty value"},
		{"null header", "    - host: example.com\n      headers:\n        A:\n", "has an empty value"},
		{"empty basic", "    - host: example.com\n      headers:\n        A:\n          basic: \"\"\n", "has an empty value"},
		{"header mapping with another key", "    - host: example.com\n      headers:\n        A:\n          bearer: x\n", "a mapping with the single key basic"},
		{"header mapping with two keys", "    - host: example.com\n      headers:\n        A:\n          basic: x\n          other: y\n", "a mapping with the single key basic"},
		{"header with an unknown need", "    - host: example.com\n      headers:\n        A: \"${needs.MISSING}\"\n", "references unknown need MISSING"},
		{"basic with an unknown need", "    - host: example.com\n      headers:\n        A:\n          basic: \"u:${needs.MISSING}\"\n", "references unknown need MISSING"},
		{"header with a file-target need", "    - host: example.com\n      headers:\n        A: \"${needs.CERT}\"\n", "whose target is 'file'"},
		{"header with another token", "    - host: example.com\n      headers:\n        A: \"${env.HOME}\"\n", "only ${needs.NAME} references are permitted"},
		{"host in two entries with headers", "    - host: example.com\n      headers:\n        A: b\n    - host: EXAMPLE.com\n      headers:\n        C: d\n", "in more than one entry with headers"},
		{"registry host with headers", "    - oci://ghcr.io\n    - host: ghcr.io\n      headers:\n        Authorization: \"Bearer ${needs.TOKEN}\"\n", "as an oci:// entry and in an entry with headers"},
		{"headers on an mcp endpoint", "    - host: api.githubcopilot.com\n      headers:\n        A: b\n", "endpoint of mcp module github"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadKitfile(t, kitfile+tt.egress)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not mention %q", err, tt.wantErr)
			}
		})
	}
}

func TestAgentBlockRequiresPackageName(t *testing.T) {
	_, err := loadKitfile(t, "manifestVersion: 1.0.0\nagent:\n  framework: claude-code\n")
	if err == nil || !strings.Contains(err.Error(), "agent requires package.name") {
		t.Errorf("error %v does not report the missing package name", err)
	}
}

func TestKitfileWithoutAgentBlockUnchanged(t *testing.T) {
	kf, err := loadKitfile(t, "manifestVersion: 1.0.0\npackage:\n  name: a\ncode:\n  - path: ./src\n")
	if err != nil {
		t.Fatal(err)
	}
	if kf.Agent != nil {
		t.Errorf("agent should be nil when no block is present, got %+v", kf.Agent)
	}
	data, err := kf.MarshalToYAML()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "agent") {
		t.Errorf("an agent key was emitted for a Kitfile that has none:\n%s", data)
	}
}

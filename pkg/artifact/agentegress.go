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
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// AgentEgress is one entry of the agent's egress list: a host the agent
// runtime may reach. In a Kitfile an entry is a string, or, where the gateway
// sets headers on requests to the host, a mapping with host and headers. An
// entry without headers is written as the string.
type AgentEgress struct {
	Host    string
	Headers map[string]AgentEgressHeader
}

// AgentEgressHeader is the value of a header the gateway sets. In a Kitfile it
// is a string, or a mapping with the single key basic, whose value the gateway
// sends as HTTP Basic credentials.
type AgentEgressHeader struct {
	Value string
	Basic bool
}

type agentEgressObject struct {
	Host    string                       `json:"host" yaml:"host"`
	Headers map[string]AgentEgressHeader `json:"headers" yaml:"headers"`
}

func (e *AgentEgress) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		return node.Decode(&e.Host)
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			switch key.Value {
			case "host":
				if err := value.Decode(&e.Host); err != nil {
					return err
				}
			case "headers":
				if err := value.Decode(&e.Headers); err != nil {
					return err
				}
			default:
				return fmt.Errorf("line %d: field %s not found in an agent egress entry", key.Line, key.Value)
			}
		}
		return nil
	default:
		return fmt.Errorf("line %d: an agent egress entry must be a string or a mapping with host and headers", node.Line)
	}
}

func (e AgentEgress) MarshalYAML() (any, error) {
	if len(e.Headers) == 0 {
		return e.Host, nil
	}
	return agentEgressObject(e), nil
}

func (e *AgentEgress) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &e.Host); err == nil {
		return nil
	}
	var object agentEgressObject
	if err := json.Unmarshal(data, &object); err != nil {
		return fmt.Errorf("an agent egress entry must be a string or an object with host and headers: %w", err)
	}
	*e = AgentEgress(object)
	return nil
}

func (e AgentEgress) MarshalJSON() ([]byte, error) {
	if len(e.Headers) == 0 {
		return json.Marshal(e.Host)
	}
	return json.Marshal(agentEgressObject(e))
}

func (h *AgentEgressHeader) UnmarshalYAML(node *yaml.Node) error {
	switch {
	case node.Kind == yaml.ScalarNode:
		return node.Decode(&h.Value)
	case node.Kind == yaml.MappingNode && len(node.Content) == 2 && node.Content[0].Value == "basic":
		h.Basic = true
		return node.Content[1].Decode(&h.Value)
	default:
		return fmt.Errorf("line %d: an agent egress header value must be a string or a mapping with the single key basic", node.Line)
	}
}

func (h AgentEgressHeader) MarshalYAML() (any, error) {
	if h.Basic {
		return map[string]string{"basic": h.Value}, nil
	}
	return h.Value, nil
}

func (h *AgentEgressHeader) UnmarshalJSON(data []byte) error {
	if err := json.Unmarshal(data, &h.Value); err == nil {
		return nil
	}
	var object map[string]string
	err := json.Unmarshal(data, &object)
	value, ok := object["basic"]
	if err != nil || len(object) != 1 || !ok {
		return fmt.Errorf("an agent egress header value must be a string or an object with the single key basic")
	}
	h.Value, h.Basic = value, true
	return nil
}

func (h AgentEgressHeader) MarshalJSON() ([]byte, error) {
	if h.Basic {
		return json.Marshal(map[string]string{"basic": h.Value})
	}
	return json.Marshal(h.Value)
}

// agentHeaderNameRegexp matches an HTTP field name.
var agentHeaderNameRegexp = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

// agentGatewayHeaders are the headers the gateway owns, in lower case.
var agentGatewayHeaders = []string{"host", "content-length", "transfer-encoding", "connection", "keep-alive", "te", "trailer", "upgrade"}

// agentDNSLabelRegexp matches one label of a DNS name.
var agentDNSLabelRegexp = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// agentEgressTarget is what an egress entry's host names.
type agentEgressTarget struct {
	name     string // the DNS name in lower case, without a wildcard's *.
	wildcard bool
	registry bool // an oci:// entry
}

// covers reports whether the target names host, or is a wildcard covering it.
func (t agentEgressTarget) covers(host string) bool {
	if t.wildcard {
		return strings.HasSuffix(host, "."+t.name)
	}
	return host == t.name
}

// validateAgentEgress appends errors for the agent's egress entries. The rules
// that depend on the resolver, such as its provider hosts, are the resolver's.
func validateAgentEgress(agent *Agent, addErr func(format string, a ...any)) {
	// The gateway reaches a remote mcp module's endpoint, and an llm module's
	// when the module declares a credential, on the agent's behalf.
	endpointHosts := map[string]AgentModule{}
	for _, module := range agent.Includes {
		viaGateway := module.Type == AgentModuleMCP || (module.Type == AgentModuleLLM && module.Credential != "")
		if !viaGateway || module.Source == nil || module.Source.Endpoint == "" {
			continue
		}
		if endpoint, err := url.Parse(module.Source.Endpoint); err == nil && endpoint.Hostname() != "" {
			endpointHosts[strings.ToLower(endpoint.Hostname())] = module
		}
	}

	headerHosts := map[string]bool{}
	registryHosts := map[string]bool{}
	for _, entry := range agent.Egress {
		var target agentEgressTarget
		var ok bool
		if len(entry.Headers) > 0 {
			target, ok = agent.parseAgentEgressObject(entry, addErr)
			if ok {
				if headerHosts[target.name] {
					addErr("agent egress lists host %s in more than one entry with headers", target.name)
				}
				headerHosts[target.name] = true
			}
		} else {
			// An entry without headers is the string entry for its host.
			target, ok = parseAgentEgress(entry.Host, addErr)
			if ok && target.registry {
				registryHosts[target.name] = true
			}
		}
		if !ok {
			continue
		}
		for host, module := range endpointHosts {
			if target.covers(host) {
				addErr("agent egress entry %s reaches the endpoint of %s module %s, which only the gateway may reach", entry.Host, module.Type, module.Name)
			}
		}
	}
	for host := range headerHosts {
		if registryHosts[host] {
			addErr("agent egress lists host %s as an oci:// entry and in an entry with headers: both would set the request's Authorization", host)
		}
	}
}

// parseAgentEgressObject returns what an egress entry that carries headers
// names, or reports why its host is invalid, and reports each invalid header.
func (agent *Agent) parseAgentEgressObject(entry AgentEgress, addErr func(format string, a ...any)) (agentEgressTarget, bool) {
	host := entry.Host
	ok := false
	switch {
	case host == "":
		addErr("agent egress entry with headers must name a host")
	case strings.Contains(host, "://"):
		addErr("agent egress entry %s carries headers, so its host must be a bare DNS name: the gateway sets headers on port 443 only", host)
	case strings.HasPrefix(host, "*."):
		addErr("agent egress entry %s carries headers, so its host must be exact: a wildcard would send them to any name under the suffix", host)
	default:
		ok = checkAgentEgressName(host, host, addErr)
	}

	for name, header := range entry.Headers {
		lower := strings.ToLower(name)
		switch {
		case !agentHeaderNameRegexp.MatchString(name):
			addErr("agent egress entry %s has invalid header name %q", host, name)
		case slices.Contains(agentGatewayHeaders, lower) || strings.HasPrefix(lower, "proxy-"):
			addErr("agent egress entry %s must not set header %s: the gateway owns it", host, name)
		}
		if header.Value == "" {
			addErr("agent egress entry %s header %s has an empty value", host, name)
			continue
		}
		for _, match := range agentNeedsRefRegexp.FindAllStringSubmatch(header.Value, -1) {
			need, found := strings.CutPrefix(match[1], "needs.")
			if !found {
				addErr("agent egress entry %s header %s contains %s: only ${needs.NAME} references are permitted", host, name, match[0])
				continue
			}
			switch target, declared := agent.needTarget(need); {
			case !declared:
				addErr("agent egress entry %s header %s references unknown need %s", host, name, need)
			case target == AgentNeedTargetFile:
				addErr("agent egress entry %s header %s references need %s, whose target is 'file': headers take env-target needs only", host, name, need)
			}
		}
	}
	return agentEgressTarget{name: strings.ToLower(host)}, ok
}

// parseAgentEgress returns what an egress entry's host names, or reports why
// the host is invalid.
func parseAgentEgress(host string, addErr func(format string, a ...any)) (agentEgressTarget, bool) {
	if host == "" {
		addErr("agent egress entry must name a host")
		return agentEgressTarget{}, false
	}
	if !strings.Contains(host, "://") {
		name, wildcard := strings.CutPrefix(host, "*.")
		return agentEgressTarget{name: strings.ToLower(name), wildcard: wildcard}, checkAgentEgressName(host, name, addErr)
	}

	u, err := url.Parse(host)
	if err != nil {
		addErr("agent egress entry %s is not a valid URL: %s", host, err)
		return agentEgressTarget{}, false
	}
	target := agentEgressTarget{name: strings.ToLower(u.Hostname())}
	extra := u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != ""
	switch u.Scheme {
	case "tcp":
		port, err := strconv.Atoi(u.Port())
		switch {
		case extra:
			addErr("agent egress entry %s must be tcp://host:port and nothing else", host)
		case u.Port() == "":
			addErr("agent egress entry %s must name a port", host)
		case err != nil || port < 1 || port > 65535:
			addErr("agent egress entry %s has port %s: ports run from 1 to 65535", host, u.Port())
		case port == 443:
			addErr("agent egress entry %s must not name port 443: write the host as a bare name", host)
		default:
			return target, checkAgentEgressName(host, u.Hostname(), addErr)
		}
	case "oci":
		switch {
		case extra:
			addErr("agent egress entry %s must be oci://registry and nothing else", host)
		case u.Port() != "":
			addErr("agent egress entry %s must not name a port: registry logins apply on port 443 only", host)
		default:
			target.registry = true
			return target, checkAgentEgressName(host, u.Hostname(), addErr)
		}
	default:
		addErr("agent egress entry %s has scheme %s: entries take tcp:// or oci://, and an HTTPS host is written as a bare name", host, u.Scheme)
	}
	return agentEgressTarget{}, false
}

// checkAgentEgressName reports whether name, from the egress entry host, is an
// exact DNS name, and reports why when it is not.
func checkAgentEgressName(host, name string, addErr func(format string, a ...any)) bool {
	labels := strings.Split(name, ".")
	last := strings.ToLower(labels[len(labels)-1])
	switch {
	case strings.Contains(name, "*"):
		addErr("agent egress entry %s must name an exact host; only a bare name takes a *. wildcard", host)
	case net.ParseIP(name) != nil:
		addErr("agent egress entry %s names an address: egress takes DNS names", host)
	case len(name) > 253 || slices.ContainsFunc(labels, func(label string) bool { return !agentDNSLabelRegexp.MatchString(label) }):
		addErr("agent egress entry %s does not name a valid DNS name", host)
	case strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x"):
		addErr("agent egress entry %s reads as an address: egress takes DNS names", host)
	default:
		return true
	}
	return false
}

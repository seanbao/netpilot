package clash

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/redaction"
	"gopkg.in/yaml.v3"
)

const (
	maxDocumentBytes   = 4 * 1024 * 1024
	maxDocumentDepth   = 64
	maxDocumentNodes   = 100_000
	maxExpandedNodes   = 200_000
	maxCollectionItems = 4096
	maxScalarBytes     = 64 * 1024
	maxAliasReferences = 1024
)

type Config struct {
	Raw           map[string]any
	Proxies       []map[string]any
	ProxyGroups   []map[string]any
	RuleProviders map[string]map[string]any
	Rules         []any
}

func Parse(content []byte) (*Config, error) {
	if len(content) == 0 {
		return nil, fmt.Errorf("parse clash yaml: empty document")
	}
	if len(content) > maxDocumentBytes {
		return nil, fmt.Errorf("parse clash yaml: document exceeds %d-byte limit", maxDocumentBytes)
	}
	if !utf8.Valid(content) {
		return nil, fmt.Errorf("parse clash yaml: document is not valid UTF-8")
	}

	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("parse clash yaml: %w", err)
	}
	if len(document.Content) == 0 {
		return nil, fmt.Errorf("parse clash yaml: empty document")
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("parse clash yaml: multiple documents are not supported")
		}
		return nil, fmt.Errorf("parse clash yaml: trailing document: %w", err)
	}
	if err := validateDocument(&document); err != nil {
		return nil, fmt.Errorf("parse clash yaml: %w", err)
	}

	var raw map[string]any
	if err := document.Decode(&raw); err != nil {
		return nil, fmt.Errorf("parse clash yaml: %w", err)
	}
	if raw == nil {
		return nil, fmt.Errorf("parse clash yaml: empty document")
	}

	cfg := &Config{Raw: raw}
	cfg.Proxies = mapSlice(raw["proxies"])
	cfg.ProxyGroups = mapSlice(raw["proxy-groups"])
	cfg.RuleProviders = mapMap(raw["rule-providers"])
	cfg.Rules = anySlice(raw["rules"])
	return cfg, nil
}

type documentBudget struct {
	nodes   int
	aliases int
}

func validateDocument(document *yaml.Node) error {
	budget := &documentBudget{}
	if err := validateSyntaxNode(document, 0, budget); err != nil {
		return err
	}
	expanded := 0
	if err := countExpandedNodes(document, 0, make(map[*yaml.Node]bool), &expanded); err != nil {
		return err
	}
	root := document
	if document.Kind == yaml.DocumentNode && len(document.Content) == 1 {
		root = document.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("document root must be a mapping")
	}
	return nil
}

func validateSyntaxNode(node *yaml.Node, depth int, budget *documentBudget) error {
	if node == nil {
		return fmt.Errorf("document contains an unresolved alias")
	}
	if depth > maxDocumentDepth {
		return fmt.Errorf("document nesting exceeds depth %d", maxDocumentDepth)
	}
	budget.nodes++
	if budget.nodes > maxDocumentNodes {
		return fmt.Errorf("document exceeds %d-node limit", maxDocumentNodes)
	}
	if len(node.Value) > maxScalarBytes {
		return fmt.Errorf("scalar exceeds %d-byte limit", maxScalarBytes)
	}
	switch node.Kind {
	case yaml.AliasNode:
		budget.aliases++
		if budget.aliases > maxAliasReferences {
			return fmt.Errorf("document exceeds %d-alias limit", maxAliasReferences)
		}
		if node.Alias == nil {
			return fmt.Errorf("document contains an unresolved alias")
		}
	case yaml.MappingNode:
		if len(node.Content)%2 != 0 {
			return fmt.Errorf("mapping contains an incomplete key/value pair")
		}
		if len(node.Content)/2 > maxCollectionItems {
			return fmt.Errorf("mapping exceeds %d-item limit", maxCollectionItems)
		}
		keys := make(map[string]struct{}, len(node.Content)/2)
		for index := 0; index < len(node.Content); index += 2 {
			key := node.Content[index]
			if key.Kind != yaml.ScalarNode {
				return fmt.Errorf("mapping keys must be scalars")
			}
			identity := key.Tag + "\x00" + key.Value
			if _, duplicate := keys[identity]; duplicate {
				return fmt.Errorf("mapping contains duplicate key %q", key.Value)
			}
			keys[identity] = struct{}{}
		}
	case yaml.SequenceNode:
		if len(node.Content) > maxCollectionItems {
			return fmt.Errorf("sequence exceeds %d-item limit", maxCollectionItems)
		}
	}
	for _, child := range node.Content {
		if err := validateSyntaxNode(child, depth+1, budget); err != nil {
			return err
		}
	}
	return nil
}

func countExpandedNodes(node *yaml.Node, depth int, stack map[*yaml.Node]bool, count *int) error {
	if node == nil {
		return fmt.Errorf("document contains an unresolved alias")
	}
	if depth > maxDocumentDepth {
		return fmt.Errorf("expanded document nesting exceeds depth %d", maxDocumentDepth)
	}
	*count++
	if *count > maxExpandedNodes {
		return fmt.Errorf("alias expansion exceeds %d-node limit", maxExpandedNodes)
	}
	if stack[node] {
		return fmt.Errorf("document contains a recursive alias")
	}
	stack[node] = true
	defer delete(stack, node)
	if node.Kind == yaml.AliasNode {
		return countExpandedNodes(node.Alias, depth+1, stack, count)
	}
	for _, child := range node.Content {
		if err := countExpandedNodes(child, depth+1, stack, count); err != nil {
			return err
		}
	}
	return nil
}

func ImportProfile(sourceName string, content []byte) (*model.Profile, *Config, error) {
	cfg, err := Parse(content)
	if err != nil {
		return nil, nil, err
	}

	configHash := shortHash(content)
	profile := &model.Profile{
		ID:         "profile_" + configHash,
		SourceName: sourceName,
		SourceType: "mihomo_yaml",
		Engine:     "mihomo",
		ImportedAt: time.Now().Unix(),
		ConfigHash: configHash,
		Nodes:      make([]model.Node, 0, len(cfg.Proxies)),
		Warnings:   make([]string, 0),
	}

	if len(cfg.Proxies) == 0 {
		profile.Warnings = append(profile.Warnings, "no proxies found")
	}
	if len(cfg.ProxyGroups) == 0 {
		profile.Warnings = append(profile.Warnings, "no proxy-groups found")
	}
	if len(cfg.Rules) == 0 {
		profile.Warnings = append(profile.Warnings, "no rules found")
	}
	if len(OwnerRuleRequirements(cfg)) > 0 {
		profile.Warnings = append(profile.Warnings, ownerRuleCapabilityWarning)
	}

	for _, proxy := range cfg.Proxies {
		profile.Nodes = append(profile.Nodes, nodeFromProxy(sourceName, proxy))
	}
	for _, group := range cfg.ProxyGroups {
		profile.ProxyGroups = append(profile.ProxyGroups, groupFromMap(group))
	}
	for _, rule := range cfg.Rules {
		profile.Rules = append(profile.Rules, ruleFromAny(rule))
	}

	return profile, cfg, nil
}

func nodeFromProxy(sourceName string, proxy map[string]any) model.Node {
	name := redaction.DisplayValue(proxy["name"])
	nodeType := redaction.DisplayValue(proxy["type"])
	server := fmt.Sprint(proxy["server"])
	port := fmt.Sprint(proxy["port"])
	idInput := strings.Join([]string{nodeType, name, server, port}, "|")
	endpointInput := strings.Join([]string{server, port}, ":")

	return model.Node{
		ID:           "node_" + shortHash([]byte(idInput)),
		Source:       sourceName,
		Engine:       "mihomo",
		Type:         nodeType,
		DisplayName:  name,
		EndpointHash: shortHash([]byte(endpointInput)),
		Attributes: map[string]string{
			"type": nodeType,
		},
	}
}

func groupFromMap(group map[string]any) model.ProxyGroup {
	return model.ProxyGroup{
		Name:    redaction.DisplayValue(group["name"]),
		Type:    redaction.DisplayValue(group["type"]),
		Proxies: stringSlice(group["proxies"]),
	}
}

func ruleFromAny(value any) model.RouteRule {
	raw := redaction.DisplayValue(value)
	parts := strings.Split(raw, ",")
	rule := model.RouteRule{Raw: raw}
	if len(parts) > 0 {
		rule.Kind = strings.TrimSpace(parts[0])
	}
	if len(parts) > 1 {
		rule.Target = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		rule.Policy = strings.TrimSpace(parts[2])
	}
	return rule
}

func mapSlice(value any) []map[string]any {
	items := anySlice(value)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if typed, ok := item.(map[string]any); ok {
			out = append(out, typed)
		}
	}
	return out
}

func mapMap(value any) map[string]map[string]any {
	typed, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]map[string]any, len(typed))
	for key, item := range typed {
		if mapped, ok := item.(map[string]any); ok {
			out[key] = mapped
		}
	}
	return out
}

func anySlice(value any) []any {
	switch typed := value.(type) {
	case []any:
		return typed
	default:
		return nil
	}
}

func stringSlice(value any) []string {
	items := anySlice(value)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, redaction.DisplayValue(item))
	}
	return out
}

func shortHash(input []byte) string {
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])[:16]
}

func DebugRedactedJSON(cfg *Config) string {
	if cfg == nil {
		return "{}"
	}
	encoded, err := json.MarshalIndent(redaction.Map(cfg.Raw), "", "  ")
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

package clash

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/redaction"
	"gopkg.in/yaml.v3"
)

const (
	maxDocumentBytes     = 4 * 1024 * 1024
	maxDocumentDepth     = 64
	maxDocumentNodes     = 100_000
	maxExpandedNodes     = 200_000
	maxCollectionItems   = 4096
	maxRuleSequenceItems = model.MaxProfileRuleItems
	maxScalarBytes       = 64 * 1024
	maxAliasReferences   = 1024
)

type Config struct {
	Raw                map[string]any
	LocalDirectDefault bool
	Proxies            []map[string]any
	ProxyGroups        []map[string]any
	ProxyProviders     map[string]map[string]any
	RuleProviders      map[string]map[string]any
	Rules              []any
	subRules           map[string]yaml.Node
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

	// Parse a view of the bytes. ImportProfile and the content lease hash the original input.
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("parse clash yaml: empty document")
		}
		return nil, fmt.Errorf("parse clash yaml: %w", subscriptionFormatError(content, err))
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
		// A subscription can be one scalar larger than the YAML scalar budget.
		// It still fails admission, with the format diagnosis when recognizable.
		if root := document.Content[0]; root.Kind == yaml.ScalarNode {
			err = subscriptionFormatError(content, err)
			if root.Style != 0 {
				err = subscriptionFormatError([]byte(root.Value), err)
			}
		}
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
	cfg.ProxyProviders = mapMap(raw["proxy-providers"])
	cfg.RuleProviders = mapMap(raw["rule-providers"])
	cfg.Rules = anySlice(raw["rules"])
	// Count the decoded lists so aliases and YAML merges consume the same
	// budget as their expanded entries in the native catalog.
	totalRules := len(cfg.Rules)
	switch tables := raw["sub-rules"].(type) {
	case map[string]any:
		totalRules += subRuleEntryCount(tables)
	case map[any]any:
		totalRules += subRuleEntryCount(tables)
	}
	if totalRules > maxRuleSequenceItems {
		return nil, fmt.Errorf("parse clash yaml: aggregate rules exceed %d-item limit", maxRuleSequenceItems)
	}
	// Keep source positions for sub-rule diagnostics. A malformed table may
	// still be imported for inspection, but cannot replace a usable profile.
	if raw["sub-rules"] != nil {
		var tables struct {
			SubRules map[string]yaml.Node `yaml:"sub-rules"`
		}
		if err := document.Decode(&tables); err == nil {
			cfg.subRules = tables.SubRules
		}
	}
	cfg.prepareLocalDirectDefault()
	return cfg, nil
}

func subscriptionFormatError(content []byte, fallback error) error {
	content = bytes.TrimSpace(content)
	for _, marker := range []string{"<!doctype html", "<html", "<?xml"} {
		if len(content) >= len(marker) && bytes.EqualFold(content[:len(marker)], []byte(marker)) {
			return errors.New("document looks like an HTML page instead of Mihomo YAML")
		}
	}
	encoding := base64.StdEncoding
	if bytes.ContainsAny(content, "-_") {
		encoding = base64.URLEncoding
	}
	if !bytes.HasSuffix(content, []byte("=")) {
		encoding = encoding.WithPadding(base64.NoPadding)
	}
	decoded := make([]byte, encoding.DecodedLen(len(content)))
	n, err := encoding.Strict().Decode(decoded, content)
	if err != nil || !utf8.Valid(decoded[:n]) {
		return fallback
	}
	lines := 0
	proxyScheme := false
	for line := range bytes.SplitSeq(bytes.TrimSpace(decoded[:n]), []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		uri, err := url.Parse(string(line))
		if err != nil || uri.Scheme == "" || uri.Host == "" {
			return fallback
		}
		lines++
		switch uri.Scheme {
		case "ss", "ssr", "vmess", "vless", "trojan", "hysteria", "hysteria2", "hy2",
			"hysteria2+realm", "hy2+realm", "tuic", "socks", "socks4", "socks4a", "socks5",
			"socks5h", "http", "https", "wireguard", "anytls", "mierus":
			proxyScheme = true
		}
	}
	if proxyScheme || lines > 1 {
		return errors.New("document looks like a base64 proxy list instead of Mihomo YAML")
	}
	return fallback
}

func subRuleEntryCount[K comparable](tables map[K]any) int {
	total := 0
	for _, table := range tables {
		total += len(anySlice(table))
	}
	return total
}

type documentBudget struct {
	nodes   int
	aliases int
}

type yamlPosition uint8

const (
	ordinaryValue yamlPosition = iota
	documentRoot
	subRuleTables
	ruleList
)

func (p yamlPosition) child(node *yaml.Node, index int) yamlPosition {
	if node.Kind == yaml.DocumentNode {
		return documentRoot
	}
	if node.Kind == yaml.MappingNode && index%2 == 1 {
		key := node.Content[index-1]
		switch p {
		case documentRoot:
			switch key.Value {
			case "rules":
				return ruleList
			case "sub-rules":
				return subRuleTables
			}
		case subRuleTables:
			if key.ShortTag() != "!!merge" && key.Value != "" {
				return ruleList
			}
		}
	}
	return ordinaryValue
}

func (p yamlPosition) checkSequence(node *yaml.Node) error {
	limit := maxCollectionItems
	if p == ruleList {
		limit = maxRuleSequenceItems
	}
	if node.Kind == yaml.SequenceNode && len(node.Content) > limit {
		return fmt.Errorf("sequence exceeds %d-item limit", limit)
	}
	return nil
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
	return documentRoot.validateSyntaxNode(node, depth, budget)
}

func (p yamlPosition) validateSyntaxNode(node *yaml.Node, depth int, budget *documentBudget) error {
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
		if err := p.checkSequence(node); err != nil {
			return err
		}
	}
	for i, child := range node.Content {
		if err := p.child(node, i).validateSyntaxNode(child, depth+1, budget); err != nil {
			return err
		}
	}
	return nil
}

func countExpandedNodes(node *yaml.Node, depth int, stack map[*yaml.Node]bool, count *int) error {
	return documentRoot.countExpandedNodes(node, depth, stack, count)
}

func (p yamlPosition) countExpandedNodes(node *yaml.Node, depth int, stack map[*yaml.Node]bool, count *int) error {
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
		// An anchor on a large rule list must also fit the budget at each use.
		return p.countExpandedNodes(node.Alias, depth+1, stack, count)
	}
	if err := p.checkSequence(node); err != nil {
		return err
	}
	for i, child := range node.Content {
		if err := p.child(node, i).countExpandedNodes(child, depth+1, stack, count); err != nil {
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
	if err := validateProfileDocument(cfg.Raw); err != nil {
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

	if len(cfg.Proxies) == 0 && len(cfg.ProxyProviders) == 0 {
		profile.Warnings = append(profile.Warnings, "no proxies found")
	}
	if len(cfg.ProxyGroups) == 0 {
		profile.Warnings = append(profile.Warnings, "no proxy-groups found")
	}
	if len(cfg.Rules) == 0 {
		profile.Warnings = append(profile.Warnings, "no rules found")
	}
	if cfg.LocalDirectDefault {
		profile.Warnings = append(profile.Warnings, LocalDirectDefaultNotice)
	}
	if cfg.hasExternalDNSReference() {
		profile.Warnings = append(profile.Warnings, dnsOutboundReference)
	}
	if requirements := OwnerRuleRequirements(cfg); len(requirements) > 0 {
		profile.Warnings = append(profile.Warnings, ownerRuleCapabilityWarning,
			ownerRuleLocationsWarning(requirements))
		if strings.EqualFold(strings.TrimSpace(fmt.Sprint(cfg.Raw["find-process-mode"])), "off") {
			profile.Warnings = append(profile.Warnings, "owner-rule-process-lookup-disabled")
		}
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

// JSON is also valid YAML. Recognize complete response envelopes without
// restricting the engine settings or vendor extensions in an actual profile.
func validateProfileDocument(raw map[string]any) error {
	if raw["format"] == "netpilot-profile-backup" {
		return errors.New("NetPilot profile backup must be imported with Restore backup")
	}
	hasResponseMarker := false
	for key := range raw {
		switch key {
		case "error", "errors", "message", "msg", "detail", "code", "status", "success":
			hasResponseMarker = true
		case "data", "reason", "timestamp", "requestId", "request_id", "path",
			"error_description", "error_uri", "type", "title", "instance":
		default:
			return nil
		}
	}
	if hasResponseMarker {
		return errors.New("source returned an API response instead of a Mihomo profile")
	}
	return nil
}

func nodeFromProxy(sourceName string, proxy map[string]any) model.Node {
	name := redaction.DisplayValue(OutboundName(proxy))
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
	defaultSelected, _ := group["default-selected"].(string)
	return model.ProxyGroup{
		Name:            redaction.DisplayValue(OutboundName(group)),
		Type:            redaction.DisplayValue(group["type"]),
		Proxies:         stringSlice(group["proxies"]),
		DefaultSelected: redaction.String(strings.TrimSpace(defaultSelected)),
	}
}

func ruleFromAny(value any) model.RouteRule {
	rule := parseSourceRule(redaction.DisplayValue(value))
	rule.Kind = strings.TrimSpace(rule.Kind)
	rule.Policy = strings.TrimSpace(rule.Policy)
	return rule
}

func parseSourceRule(raw string) model.RouteRule {
	parts := strings.Split(raw, ",")
	for index := range parts {
		// Mihomo trims ASCII spaces at comma boundaries. Other whitespace
		// inside a regex is part of its payload and must remain literal.
		parts[index] = strings.Trim(parts[index], " ")
	}
	rule := model.RouteRule{Raw: raw}
	if len(parts) > 0 {
		rule.Kind = parts[0]
	}
	switch strings.ToUpper(rule.Kind) {
	case "MATCH":
		// MATCH has an outbound target but no predicate payload. Treating it
		// as a three-part rule leaves Policy empty and loses the original path.
		if len(parts) > 1 {
			rule.Policy = parts[1]
		}
		return rule
	case "AND", "OR", "NOT", "SUB-RULE", "DOMAIN-REGEX", "PROCESS-NAME-REGEX", "PROCESS-PATH-REGEX":
		// These Mihomo rules allow commas in the payload and have no trailing
		// params. The final field is the outbound (or SUB-RULE reference),
		// matching rules/common.ParseRulePayload without importing the engine.
		if len(parts) > 1 {
			rule.Target = strings.Join(parts[1:len(parts)-1], ",")
			rule.Policy = parts[len(parts)-1]
		}
		return rule
	}
	if len(parts) > 1 {
		rule.Target = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		rule.Policy = parts[2]
	}
	return rule
}

// ReprojectLegacyRule repairs only the exact old comma-split projection of an
// unchanged raw rule. It does not overwrite unknown/conflicting metadata or
// invent raw source for records that do not retain it. The boolean means only
// that the fields match a recognized raw projection, never execution authority.
// Callers use the result in detached read models; this is not a migration.
func ReprojectLegacyRule(rule model.RouteRule) (model.RouteRule, bool) {
	if rule.Raw == "" || len(rule.Raw) > maxScalarBytes || !utf8.ValidString(rule.Raw) {
		return rule, false
	}
	current := ruleFromAny(rule.Raw)
	if rule == current {
		return rule, true
	}
	parts := strings.Split(rule.Raw, ",")
	legacy := model.RouteRule{Raw: rule.Raw, Kind: strings.TrimSpace(parts[0])}
	if len(parts) > 1 {
		legacy.Target = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		legacy.Policy = strings.TrimSpace(parts[2])
	}
	if rule != legacy {
		return rule, false
	}
	return current, true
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

package clash

import (
	"fmt"
	"sort"
	"strings"
)

const ownerRuleCapabilityWarning = "profile contains PROCESS/UID routing rules or referenced classical rules that Core cannot audit; tunnel startup requires Host connection-owner resolution"

var ownerDependentRuleKinds = map[string]struct{}{
	"PROCESS-NAME":          {},
	"PROCESS-PATH":          {},
	"PROCESS-NAME-REGEX":    {},
	"PROCESS-PATH-REGEX":    {},
	"PROCESS-NAME-WILDCARD": {},
	"PROCESS-PATH-WILDCARD": {},
	"UID":                   {},
}

// OwnerRuleRequirement is a non-sensitive description of one rule whose
// runtime semantics require a trustworthy connection owner. Kind and Location
// intentionally omit the rule payload, provider name, URL, and filesystem
// path so validation errors are safe to surface in diagnostics.
type OwnerRuleRequirement struct {
	Kind       string
	Location   string
	Unverified bool
}

// OwnerRuleRequirements returns only requirements reachable from the active
// top-level rules. Unreferenced sub-rules and providers do not block an
// otherwise executable profile.
func OwnerRuleRequirements(cfg *Config) []OwnerRuleRequirement {
	if cfg == nil {
		return nil
	}
	scanner := ownerRuleScanner{
		cfg:              cfg,
		referencedRules:  make(map[string]struct{}),
		scannedSubRules:  make(map[string]struct{}),
		scannedProviders: make(map[string]struct{}),
		deduplicated:     make(map[string]struct{}),
	}
	for index, value := range cfg.Rules {
		scanner.scanRule(
			fmt.Sprint(value),
			true,
			fmt.Sprintf("rules[%d]", index),
		)
	}
	scanner.scanReferencedSubRules()
	scanner.scanReferencedProviders()
	sort.Slice(scanner.requirements, func(i, j int) bool {
		left, right := scanner.requirements[i], scanner.requirements[j]
		if left.Location != right.Location {
			return left.Location < right.Location
		}
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		return !left.Unverified && right.Unverified
	})
	return scanner.requirements
}

type ownerRuleScanner struct {
	cfg              *Config
	requirements     []OwnerRuleRequirement
	referencedRules  map[string]struct{}
	scannedSubRules  map[string]struct{}
	referencedSets   []string
	scannedProviders map[string]struct{}
	deduplicated     map[string]struct{}
}

func (s *ownerRuleScanner) scanRule(raw string, hasTarget bool, location string) {
	fields := splitRuleFields(raw)
	if len(fields) == 0 {
		return
	}
	kind := strings.ToUpper(strings.TrimSpace(fields[0]))
	if _, ownerDependent := ownerDependentRuleKinds[kind]; ownerDependent {
		s.add(OwnerRuleRequirement{Kind: kind, Location: location})
		return
	}
	switch kind {
	case "AND", "OR", "NOT":
		end := len(fields)
		if hasTarget && end > 1 {
			end--
		}
		if end <= 1 {
			return
		}
		for index, child := range directLogicChildren(strings.Join(fields[1:end], ",")) {
			s.scanRule(
				child,
				false,
				fmt.Sprintf("%s.%s[%d]", location, strings.ToLower(kind), index),
			)
		}
	case "SUB-RULE":
		if len(fields) < 3 {
			return
		}
		condition := strings.TrimSpace(fields[1])
		if len(condition) >= 2 &&
			matchingClose(condition, 0) == len(condition)-1 {
			condition = strings.TrimSpace(condition[1 : len(condition)-1])
		}
		s.scanRule(condition, false, location+".condition")
		name := strings.TrimSpace(fields[2])
		if name != "" {
			s.referencedRules[name] = struct{}{}
		}
	case "RULE-SET":
		if len(fields) > 1 {
			name := strings.TrimSpace(fields[1])
			if name != "" {
				s.referencedSets = append(s.referencedSets, name)
			}
		}
	}
}

func (s *ownerRuleScanner) scanReferencedSubRules() {
	subRules, _ := s.cfg.Raw["sub-rules"].(map[string]any)
	for {
		progress := false
		for name := range s.referencedRules {
			if _, scanned := s.scannedSubRules[name]; scanned {
				continue
			}
			s.scannedSubRules[name] = struct{}{}
			progress = true
			for index, value := range anySlice(subRules[name]) {
				s.scanRule(
					fmt.Sprint(value),
					true,
					fmt.Sprintf("sub-rules[referenced].rules[%d]", index),
				)
			}
		}
		if !progress {
			return
		}
	}
}

func (s *ownerRuleScanner) scanReferencedProviders() {
	for {
		progress := false
		for _, name := range s.referencedSets {
			if _, scanned := s.scannedProviders[name]; scanned {
				continue
			}
			s.scannedProviders[name] = struct{}{}
			progress = true
			provider, exists := s.cfg.RuleProviders[name]
			if !exists {
				continue
			}
			behavior := strings.ToLower(strings.TrimSpace(fmt.Sprint(provider["behavior"])))
			if behavior != "classical" {
				continue
			}
			providerType := strings.ToLower(strings.TrimSpace(fmt.Sprint(provider["type"])))
			if providerType == "inline" {
				for index, value := range anySlice(provider["payload"]) {
					s.scanRule(
						fmt.Sprint(value),
						false,
						fmt.Sprintf("rule-providers[referenced].payload[%d]", index),
					)
				}
				continue
			}
			// HTTP/file classical content is not available to Core at artifact
			// compilation time. Without Host owner resolution, accepting it would
			// make owner-rule support unknowable and therefore non-fail-closed.
			s.add(OwnerRuleRequirement{
				Kind:       "CLASSICAL-RULE-SET",
				Location:   "rule-providers[referenced]",
				Unverified: true,
			})
		}
		if !progress {
			return
		}
	}
}

func (s *ownerRuleScanner) add(requirement OwnerRuleRequirement) {
	key := fmt.Sprintf("%s\x00%s\x00%t", requirement.Kind, requirement.Location, requirement.Unverified)
	if _, duplicate := s.deduplicated[key]; duplicate {
		return
	}
	s.deduplicated[key] = struct{}{}
	s.requirements = append(s.requirements, requirement)
}

func splitRuleFields(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	fields := make([]string, 0, 4)
	start := 0
	depth := 0
	for index, character := range raw {
		switch character {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				fields = append(fields, strings.TrimSpace(raw[start:index]))
				start = index + 1
			}
		}
	}
	fields = append(fields, strings.TrimSpace(raw[start:]))
	return fields
}

func directLogicChildren(payload string) []string {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return nil
	}
	if matchingClose(payload, 0) == len(payload)-1 {
		payload = strings.TrimSpace(payload[1 : len(payload)-1])
	}
	children := make([]string, 0, 2)
	depth := 0
	start := -1
	for index, character := range payload {
		switch character {
		case '(':
			if depth == 0 {
				start = index + 1
			}
			depth++
		case ')':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 && start >= 0 {
				children = append(children, strings.TrimSpace(payload[start:index]))
				start = -1
			}
		}
	}
	return children
}

func matchingClose(value string, open int) int {
	if open < 0 || open >= len(value) || value[open] != '(' {
		return -1
	}
	depth := 0
	for index := open; index < len(value); index++ {
		switch value[index] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

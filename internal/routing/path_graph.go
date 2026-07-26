package routing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
)

const maxProfileIdentityBytes = 256

func BuildPathGraph(profile *model.Profile, generation uint64) (PathGraph, error) {
	if profile == nil || generation == 0 || !validProfileIdentity(profile.ID, profile.ContentSHA256) {
		return PathGraph{}, fmt.Errorf("%w: Profile identity or generation is invalid", ErrInvalidPathGraph)
	}
	if len(profile.Nodes)+len(profile.ProxyGroups)+1 > MaxPathGraphRoots {
		return PathGraph{}, fmt.Errorf("%w: roots exceed %d", ErrGraphCapacity, MaxPathGraphRoots)
	}

	nodes := make(map[string]struct{}, len(profile.Nodes))
	for _, node := range profile.Nodes {
		name := node.DisplayName
		if !validPathName(name) {
			return PathGraph{}, fmt.Errorf("%w: node name is invalid", ErrInvalidPathGraph)
		}
		if _, duplicate := nodes[name]; duplicate {
			return PathGraph{}, fmt.Errorf("%w: duplicate node %q", ErrInvalidPathGraph, name)
		}
		nodes[name] = struct{}{}
	}

	groups := make(map[string]model.ProxyGroup, len(profile.ProxyGroups))
	for _, group := range profile.ProxyGroups {
		if !validPathName(group.Name) {
			return PathGraph{}, fmt.Errorf("%w: proxy group name is invalid", ErrInvalidPathGraph)
		}
		if _, duplicate := groups[group.Name]; duplicate {
			return PathGraph{}, fmt.Errorf("%w: duplicate proxy group %q", ErrInvalidPathGraph, group.Name)
		}
		if _, collision := nodes[group.Name]; collision {
			return PathGraph{}, fmt.Errorf("%w: node and proxy group share %q", ErrInvalidPathGraph, group.Name)
		}
		groups[group.Name] = group
	}

	identity := ProfileIdentity{ContentSHA256: profile.ContentSHA256, ID: profile.ID}
	bind := func(pathType PathType, name string) BoundPathRef {
		return BoundPathRef{
			GraphGeneration:      generation,
			Name:                 name,
			ProfileContentSHA256: profile.ContentSHA256,
			ProfileID:            profile.ID,
			Type:                 pathType,
		}
	}
	direct := bind(PathTypeDirect, "")
	roots := []PathGraphRoot{{Members: []BoundPathRef{}, Path: direct}}
	groupNames := sortedKeys(groups)
	ownedNodes := make(map[string]struct{})
	groupEdges := make(map[string][]string, len(groups))
	totalMembers := 0
	for _, name := range groupNames {
		group := groups[name]
		members := make([]BoundPathRef, 0, len(group.Proxies))
		seen := make(map[string]struct{}, len(group.Proxies))
		for _, memberName := range group.Proxies {
			if !validPathName(memberName) {
				return PathGraph{}, fmt.Errorf("%w: group %q has an invalid member", ErrInvalidPathGraph, name)
			}
			var member BoundPathRef
			switch {
			case hasKey(groups, memberName):
				member = bind(PathTypeProxyGroup, memberName)
				groupEdges[name] = append(groupEdges[name], memberName)
			case hasKey(nodes, memberName):
				member = bind(PathTypeNode, memberName)
				ownedNodes[memberName] = struct{}{}
			case memberName == "DIRECT":
				member = direct
			case nonRoutableGroupMember(memberName):
				continue
			default:
				return PathGraph{}, fmt.Errorf(
					"%w: group %q references unknown member %q",
					ErrInvalidPathGraph,
					name,
					memberName,
				)
			}
			key := boundPathKey(member)
			if _, duplicate := seen[key]; duplicate {
				continue
			}
			seen[key] = struct{}{}
			members = append(members, member)
		}
		sort.Slice(members, func(i, j int) bool { return boundPathKey(members[i]) < boundPathKey(members[j]) })
		totalMembers += len(members)
		if totalMembers > MaxPathGraphMembers {
			return PathGraph{}, fmt.Errorf("%w: members exceed %d", ErrGraphCapacity, MaxPathGraphMembers)
		}
		roots = append(roots, PathGraphRoot{Members: members, Path: bind(PathTypeProxyGroup, name)})
	}
	if err := validateGroupDAG(groupEdges); err != nil {
		return PathGraph{}, err
	}

	nodeNames := sortedKeys(nodes)
	for _, name := range nodeNames {
		if _, owned := ownedNodes[name]; owned {
			continue
		}
		roots = append(roots, PathGraphRoot{Members: []BoundPathRef{}, Path: bind(PathTypeNode, name)})
	}
	if len(roots) > MaxPathGraphRoots {
		return PathGraph{}, fmt.Errorf("%w: roots exceed %d", ErrGraphCapacity, MaxPathGraphRoots)
	}

	graph := PathGraph{
		Generation:      generation,
		ProfileIdentity: identity,
		Roots:           roots,
		SchemaVersion:   PathGraphSchemaVersion,
	}
	if _, err := CanonicalPathGraphBytes(graph); err != nil {
		return PathGraph{}, err
	}
	return graph, nil
}

func CanonicalPathGraphBytes(graph PathGraph) ([]byte, error) {
	if err := validatePathGraph(graph); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(graph)
	if err != nil {
		return nil, fmt.Errorf("%w: canonical encode: %v", ErrInvalidPathGraph, err)
	}
	if len(encoded) == 0 || len(encoded) > MaxCanonicalPathGraphBytes {
		return nil, fmt.Errorf("%w: canonical payload exceeds %d bytes", ErrGraphCapacity, MaxCanonicalPathGraphBytes)
	}
	return encoded, nil
}

func PathGraphSHA256(graph PathGraph) (string, error) {
	encoded, err := CanonicalPathGraphBytes(graph)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}

func validatePathGraph(graph PathGraph) error {
	if graph.SchemaVersion != PathGraphSchemaVersion || graph.Generation == 0 ||
		!validProfileIdentity(graph.ProfileIdentity.ID, graph.ProfileIdentity.ContentSHA256) {
		return fmt.Errorf("%w: schema, identity, or generation is invalid", ErrInvalidPathGraph)
	}
	if len(graph.Roots) == 0 || len(graph.Roots) > MaxPathGraphRoots {
		return fmt.Errorf("%w: root count is outside bounds", ErrGraphCapacity)
	}
	totalMembers := 0
	previousRoot := ""
	seenRoots := make(map[string]struct{}, len(graph.Roots))
	for index, root := range graph.Roots {
		if err := validateBoundPath(graph, root.Path); err != nil {
			return err
		}
		key := graphRootOrderKey(root.Path)
		if index == 0 {
			if root.Path.Type != PathTypeDirect || root.Path.Name != "" {
				return fmt.Errorf("%w: DIRECT must be the first root", ErrInvalidPathGraph)
			}
		} else if key <= previousRoot {
			return fmt.Errorf("%w: roots are not uniquely canonical", ErrInvalidPathGraph)
		}
		previousRoot = key
		if _, duplicate := seenRoots[boundPathKey(root.Path)]; duplicate {
			return fmt.Errorf("%w: duplicate root", ErrInvalidPathGraph)
		}
		seenRoots[boundPathKey(root.Path)] = struct{}{}
		if root.Members == nil {
			return fmt.Errorf("%w: members must be an explicit bounded list", ErrInvalidPathGraph)
		}
		if root.Path.Type != PathTypeProxyGroup && len(root.Members) != 0 {
			return fmt.Errorf("%w: only a proxy group may own members", ErrInvalidPathGraph)
		}
		previousMember := ""
		for memberIndex, member := range root.Members {
			if err := validateBoundPath(graph, member); err != nil {
				return err
			}
			memberKey := boundPathKey(member)
			if memberIndex > 0 && memberKey <= previousMember {
				return fmt.Errorf("%w: group members are not uniquely canonical", ErrInvalidPathGraph)
			}
			previousMember = memberKey
		}
		totalMembers += len(root.Members)
		if totalMembers > MaxPathGraphMembers {
			return fmt.Errorf("%w: member count is outside bounds", ErrGraphCapacity)
		}
	}
	groupRoots := make(map[string]struct{})
	groupEdges := make(map[string][]string)
	for _, root := range graph.Roots {
		if root.Path.Type == PathTypeProxyGroup {
			groupRoots[root.Path.Name] = struct{}{}
		}
	}
	for _, root := range graph.Roots {
		if root.Path.Type != PathTypeProxyGroup {
			continue
		}
		for _, member := range root.Members {
			if member.Type != PathTypeProxyGroup {
				continue
			}
			if _, exists := groupRoots[member.Name]; !exists {
				return fmt.Errorf("%w: member proxy group is not a root", ErrInvalidPathGraph)
			}
			groupEdges[root.Path.Name] = append(groupEdges[root.Path.Name], member.Name)
		}
	}
	if err := validateGroupDAG(groupEdges); err != nil {
		return err
	}
	return nil
}

func validateBoundPath(graph PathGraph, path BoundPathRef) error {
	if path.ProfileID != graph.ProfileIdentity.ID ||
		path.ProfileContentSHA256 != graph.ProfileIdentity.ContentSHA256 ||
		path.GraphGeneration != graph.Generation {
		return fmt.Errorf("%w: path does not match graph identity", ErrGraphFence)
	}
	if !validPathTypeAndName(path.Type, path.Name) {
		return fmt.Errorf("%w: path type or name is invalid", ErrInvalidPathGraph)
	}
	return nil
}

func graphContainsPath(graph PathGraph, target BoundPathRef) bool {
	key := boundPathKey(target)
	for _, root := range graph.Roots {
		if boundPathKey(root.Path) == key {
			return true
		}
		for _, member := range root.Members {
			if boundPathKey(member) == key {
				return true
			}
		}
	}
	return false
}

func rankableGraphPaths(graph PathGraph) []BoundPathRef {
	result := make([]BoundPathRef, len(graph.Roots))
	for index, root := range graph.Roots {
		result[index] = root.Path
	}
	return result
}

func resolveLegacyPath(graph PathGraph, path model.PathRef) (BoundPathRef, error) {
	var pathType PathType
	switch path.Type {
	case "direct":
		pathType = PathTypeDirect
	case "proxy_group":
		pathType = PathTypeProxyGroup
	case "node":
		pathType = PathTypeNode
	default:
		return BoundPathRef{}, fmt.Errorf("%w: unsupported legacy path type %q", ErrInvalidPolicy, path.Type)
	}
	if !validPathTypeAndName(pathType, path.Name) {
		return BoundPathRef{}, fmt.Errorf("%w: legacy path is invalid", ErrInvalidPolicy)
	}
	target := BoundPathRef{
		GraphGeneration:      graph.Generation,
		Name:                 path.Name,
		ProfileContentSHA256: graph.ProfileIdentity.ContentSHA256,
		ProfileID:            graph.ProfileIdentity.ID,
		Type:                 pathType,
	}
	if !graphContainsPath(graph, target) {
		return BoundPathRef{}, fmt.Errorf("%w: path %s is outside the graph", ErrGraphFence, boundPathKey(target))
	}
	return target, nil
}

func memberOwnerGroups(graph PathGraph) map[string]map[string]struct{} {
	owners := make(map[string]map[string]struct{})
	for _, root := range graph.Roots {
		if root.Path.Type != PathTypeProxyGroup {
			continue
		}
		ownerKey := boundPathKey(root.Path)
		for _, member := range root.Members {
			if member.Type != PathTypeNode {
				continue
			}
			key := boundPathKey(member)
			if owners[key] == nil {
				owners[key] = make(map[string]struct{})
			}
			owners[key][ownerKey] = struct{}{}
		}
	}
	return owners
}

func validateGroupDAG(edges map[string][]string) error {
	const (
		unvisited uint8 = iota
		visiting
		visited
	)
	states := make(map[string]uint8, len(edges))
	var visit func(string) error
	visit = func(group string) error {
		switch states[group] {
		case visiting:
			return fmt.Errorf("%w: proxy group membership contains a cycle at %q", ErrInvalidPathGraph, group)
		case visited:
			return nil
		}
		states[group] = visiting
		for _, member := range edges[group] {
			if err := visit(member); err != nil {
				return err
			}
		}
		states[group] = visited
		return nil
	}
	for group := range edges {
		if states[group] == unvisited {
			if err := visit(group); err != nil {
				return err
			}
		}
	}
	return nil
}

func validProfileIdentity(id string, contentSHA256 string) bool {
	return id != "" && id == strings.TrimSpace(id) && len(id) <= maxProfileIdentityBytes &&
		utf8.ValidString(id) && validSHA256(contentSHA256)
}

func validSHA256(value string) bool {
	if len(value) != len("sha256:")+sha256.Size*2 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	hexValue := strings.TrimPrefix(value, "sha256:")
	if strings.ToLower(hexValue) != hexValue {
		return false
	}
	_, err := hex.DecodeString(hexValue)
	return err == nil
}

func validPathName(name string) bool {
	return name != "" && name == strings.TrimSpace(name) && len(name) <= MaxPathNameBytes && utf8.ValidString(name)
}

func validPathTypeAndName(pathType PathType, name string) bool {
	switch pathType {
	case PathTypeDirect:
		return name == ""
	case PathTypeProxyGroup, PathTypeNode:
		return validPathName(name)
	default:
		return false
	}
}

func nonRoutableGroupMember(name string) bool {
	switch name {
	case "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE":
		return true
	default:
		return false
	}
}

func graphRootOrderKey(path BoundPathRef) string {
	switch path.Type {
	case PathTypeDirect:
		return "0:"
	case PathTypeProxyGroup:
		return "1:" + path.Name
	case PathTypeNode:
		return "2:" + path.Name
	default:
		return "9:" + string(path.Type) + ":" + path.Name
	}
}

func boundPathKey(path BoundPathRef) string {
	return string(path.Type) + ":" + path.Name
}

func sortedKeys[T any](values map[string]T) []string {
	result := make([]string, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

func hasKey[T any](values map[string]T, key string) bool {
	_, ok := values[key]
	return ok
}

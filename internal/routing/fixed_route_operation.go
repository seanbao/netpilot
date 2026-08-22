package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"unicode/utf8"
)

const (
	FixedRouteOperationSchemaVersion uint32 = 1
	MaxFixedRouteOperations                 = 1024
	MaxFixedRouteRecordIDBytes              = 256
)

var ErrFixedRouteOperation = errors.New("routing: invalid fixed route operation")

// FixedRouteOperation is an independent, explicit user instruction, not an
// automatic enhancement grant or a fabricated original-native rule. Entries
// retain the user's first-match order. Mihomo alone evaluates the predicate,
// after resolving the original rule and checking its actual hard boundaries.
type FixedRouteOperation struct {
	RecordID       string        `json:"record_id"`
	MatchKey       RouteMatchKey `json:"match_key"`
	Path           BoundPathRef  `json:"path"`
	IdentitySHA256 string        `json:"identity_sha256"`
}

// FixedRouteOperationCollection travels in the same atomic publication as the
// native catalog. It carries no candidate list, learned scores, or permission
// to override REJECT, control outlets, or local-network safety boundaries.
type FixedRouteOperationCollection struct {
	SchemaVersion         uint32                `json:"schema_version"`
	Source                RouteCatalogSource    `json:"source"`
	CatalogIdentitySHA256 string                `json:"catalog_identity_sha256"`
	Network               NetworkContext        `json:"network"`
	ValidUntilUnixMS      int64                 `json:"valid_until_unix_ms"`
	Entries               []FixedRouteOperation `json:"entries"`
	IdentitySHA256        string                `json:"identity_sha256"`
}

func FixedRouteOperationIdentitySHA256(operation FixedRouteOperation) (string, error) {
	operation.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/fixed-route-operation/v1", operation)
}

func FixedRouteOperationCollectionIdentitySHA256(collection FixedRouteOperationCollection) (string, error) {
	collection.IdentitySHA256 = ""
	return routeCatalogDigest("netpilot/fixed-route-operations/v1", collection)
}

func BuildFixedRouteOperationCollection(source RouteCatalogSource, catalogID string, network NetworkContext, deadline int64, entries []FixedRouteOperation) (FixedRouteOperationCollection, error) {
	collection := FixedRouteOperationCollection{SchemaVersion: FixedRouteOperationSchemaVersion,
		Source: source, CatalogIdentitySHA256: catalogID, Network: network, ValidUntilUnixMS: deadline,
		Entries: append([]FixedRouteOperation{}, entries...)}
	var err error
	for i := range collection.Entries {
		collection.Entries[i].IdentitySHA256, err = FixedRouteOperationIdentitySHA256(collection.Entries[i])
		if err != nil {
			return FixedRouteOperationCollection{}, err
		}
	}
	collection.IdentitySHA256, err = FixedRouteOperationCollectionIdentitySHA256(collection)
	if err != nil {
		return FixedRouteOperationCollection{}, err
	}
	if _, err := CanonicalFixedRouteOperationCollectionBytes(collection); err != nil {
		return FixedRouteOperationCollection{}, err
	}
	return collection, nil
}

func CanonicalFixedRouteOperationCollectionBytes(collection FixedRouteOperationCollection) ([]byte, error) {
	if err := ValidateRouteCatalogSource(collection.Source); err != nil {
		return nil, err
	}
	if collection.SchemaVersion != FixedRouteOperationSchemaVersion || !validSHA256(collection.CatalogIdentitySHA256) ||
		!validNetworkContext(collection.Network) || collection.Network.ProfileContentSHA256 != collection.Source.Profile.ContentSHA256 ||
		collection.ValidUntilUnixMS <= 0 || collection.Entries == nil || len(collection.Entries) > MaxFixedRouteOperations {
		return nil, ErrFixedRouteOperation
	}
	seen := make(map[string]bool, len(collection.Entries))
	for _, operation := range collection.Entries {
		if operation.RecordID == "" || operation.RecordID != strings.TrimSpace(operation.RecordID) ||
			len(operation.RecordID) > MaxFixedRouteRecordIDBytes || !utf8.ValidString(operation.RecordID) || strings.ContainsAny(operation.RecordID, "\x00\r\n") ||
			seen[operation.RecordID] || !validFixedRouteMatchKey(operation.MatchKey) ||
			!validPathTypeAndName(operation.Path.Type, operation.Path.Name) || operation.Path.GraphGeneration == 0 ||
			operation.Path.ProfileID != collection.Source.Profile.ID || operation.Path.ProfileContentSHA256 != collection.Source.Profile.ContentSHA256 {
			return nil, ErrFixedRouteOperation
		}
		identity, err := FixedRouteOperationIdentitySHA256(operation)
		if err != nil || identity != operation.IdentitySHA256 {
			return nil, ErrFixedRouteOperation
		}
		seen[operation.RecordID] = true
	}
	identity, err := FixedRouteOperationCollectionIdentitySHA256(collection)
	if err != nil || identity != collection.IdentitySHA256 {
		return nil, ErrFixedRouteOperation
	}
	return json.Marshal(collection)
}

func validFixedRouteMatchKey(key RouteMatchKey) bool {
	if !validRouteMatchKey(key) || key.Kind == RouteMatchKindColdOriginal || strings.ContainsAny(key.Value, "\x00\r\n,") {
		return false
	}
	if key.Kind == "IP-CIDR" || key.Kind == "IP-CIDR6" {
		prefix, err := netip.ParsePrefix(key.Value)
		return err == nil && !prefix.Addr().Is4In6() && (key.Kind == "IP-CIDR") == prefix.Addr().Is4()
	}
	return true
}

func validateFixedRouteSnapshotPolicy(graph PathGraph, network NetworkContext, collection *FixedRouteOperationCollection) error {
	if collection == nil {
		return nil
	}
	if _, err := CanonicalFixedRouteOperationCollectionBytes(*collection); err != nil {
		return err
	}
	if collection.Network != network || collection.Source.Profile != graph.ProfileIdentity {
		return ErrFixedRouteOperation
	}
	for _, operation := range collection.Entries {
		if err := validateBoundPath(graph, operation.Path); err != nil || !graphContainsPath(graph, operation.Path) {
			return fmt.Errorf("%w: fixed operation path differs from graph", ErrFixedRouteOperation)
		}
	}
	return nil
}

func validateCatalogFixedRouteOperations(snapshot RoutePlanSnapshot) error {
	execution := snapshot.CatalogExecution
	collection := execution.FixedRouteOperations
	if collection == nil {
		return nil
	}
	if _, err := CanonicalFixedRouteOperationCollectionBytes(*collection); err != nil {
		return err
	}
	network := collection.Network
	if collection.Source != execution.Source || collection.CatalogIdentitySHA256 != execution.CatalogIdentitySHA256 ||
		collection.ValidUntilUnixMS > execution.ValidUntilUnixMS || network.OpaqueID != snapshot.NetworkContextID ||
		network.Generation != snapshot.NetworkGeneration || network.AndroidNetworkGeneration != snapshot.AndroidNetworkGeneration ||
		network.DNSEpoch != snapshot.DNSEpoch || network.PolicySHA256 != snapshot.PolicySHA256 {
		return ErrFixedRouteOperation
	}
	for _, operation := range collection.Entries {
		if operation.Path.GraphGeneration != snapshot.GraphGeneration {
			return ErrFixedRouteOperation
		}
	}
	return nil
}

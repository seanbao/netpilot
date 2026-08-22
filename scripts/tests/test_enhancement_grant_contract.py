import copy
import json
from pathlib import Path
import unittest

from scripts.check_bridge_contract import (
    BridgeContractVerificationError,
    _validate_enhancement_grant_pair,
    _validate_enhancement_grant_request,
)


class CurrentEnhancementGrantContractTest(unittest.TestCase):
    folder = Path(__file__).resolve().parents[2] / "contracts/netpilot/v1/testdata/current-enhancement"

    def pair(self, stem):
        return tuple(json.loads((self.folder / (stem + suffix)).read_text()) for suffix in (".request.json", ".response.json"))

    def test_reference_only_confirm_and_exact_revoke(self):
        for stem, operation in (("159-confirm-enhancement-grant", "confirmEnhancementGrant"), ("160-revoke-enhancement-grant", "revokeEnhancementGrant")):
            request, response = self.pair(stem)
            _validate_enhancement_grant_pair(operation, request, response, self.folder, self.folder)
            for extra in ("permissions", "nativeGraph", "capture", "verifier", "lease", "desiredRecord"):
                altered = copy.deepcopy(request)
                altered["execute"][operation][extra] = {}
                with self.subTest(operation=operation, extra=extra), self.assertRaises(BridgeContractVerificationError):
                    _validate_enhancement_grant_pair(operation, altered, response, self.folder, self.folder)
            bad = copy.deepcopy(request)
            bad["mutationRef"]["payloadFingerprint"] = "sha256:" + "0" * 64
            with self.assertRaises(BridgeContractVerificationError):
                _validate_enhancement_grant_pair(operation, bad, response, self.folder, self.folder)

    def test_every_permission_presence_and_exact_occurrence(self):
        request, response = self.pair("158-preview-enhancement-grant")
        operation = "previewEnhancementGrant"
        _validate_enhancement_grant_pair(operation, request, response, self.folder, self.folder)
        for permission in ("withinOriginalGroup", "directToProxy", "proxyToDirect", "activeProbe", "hedge"):
            bad = copy.deepcopy(request)
            del bad["execute"][operation]["permissions"][permission]
            with self.subTest(permission=permission), self.assertRaises(BridgeContractVerificationError):
                _validate_enhancement_grant_request(operation, bad["execute"][operation], self.folder)
        for change in ({"target": {}}, {"allRules": True}, {"nativeGraph": {}}):
            bad = copy.deepcopy(request["execute"][operation])
            bad.update(change)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_enhancement_grant_request(operation, bad, self.folder)
        bad = copy.deepcopy(response)
        bad["execute"][operation]["review"]["scope"]["rule"]["bindingOrdinal"] += 1
        with self.assertRaises(BridgeContractVerificationError):
            _validate_enhancement_grant_pair(operation, request, bad, self.folder, self.folder)

    def test_display_choice_bounds_and_desired_not_execution(self):
        request, response = self.pair("157-read-enhancement-grant-choices")
        operation = "readEnhancementGrantChoices"
        _validate_enhancement_grant_pair(operation, request, response, self.folder, self.folder)
        for limit in (0, 129):
            bad = copy.deepcopy(request["execute"][operation])
            bad["limit"] = limit
            with self.assertRaises(BridgeContractVerificationError):
                _validate_enhancement_grant_request(operation, bad, self.folder)
        # Availability can now honestly be true on an actual native TARGET
        # reader. It is not execution permission; wrong kinds remain rejected.
        supported = copy.deepcopy(response)
        supported["execute"][operation]["targetReviewSupported"] = True
        _validate_enhancement_grant_pair(operation, request, supported, self.folder, self.folder)
        for change in ({"targetReviewSupported": "true"}, {"nextOffset": 1}, {"executionCurrent": True}, {"targets": [{}]}):
            bad = copy.deepcopy(response)
            bad["execute"][operation].update(change)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_enhancement_grant_pair(operation, request, bad, self.folder, self.folder)

    def test_target_preview_requires_observed_ref_and_exact_target_not_caller_rule_or_dns(self):
        request, response = self.pair("158-preview-enhancement-grant")
        q = request["execute"]["previewEnhancementGrant"]
        q.pop("rule")
        identity = {"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"}
        q["target"] = {"observationRef": "otm1:" + "a" * 32, "target": identity}
        review = response["execute"]["previewEnhancementGrant"]["review"]
        matched_rule = review["scope"].pop("rule")
        review["scope"]["target"] = dict(identity, rule=matched_rule)
        _validate_enhancement_grant_pair("previewEnhancementGrant", request, response, self.folder, self.folder)
        for mutation in ({"bindingOrdinal": 0}, {"dnsContextId": "asserted"}, {"nativeHandle": {}}, {"observationRef": ""}):
            changed = copy.deepcopy(q)
            changed["target"].update(mutation)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_enhancement_grant_request("previewEnhancementGrant", changed, self.folder)
        changed = copy.deepcopy(response)
        changed["execute"]["previewEnhancementGrant"]["review"]["scope"]["target"]["port"] = 8443
        with self.assertRaises(BridgeContractVerificationError):
            _validate_enhancement_grant_pair("previewEnhancementGrant", request, changed, self.folder, self.folder)

    def test_target_choices_expiry_and_arrival_are_fenced_not_repaired_by_latest_ref(self):
        request, response = self.pair("157-read-enhancement-grant-choices")
        operation = "readEnhancementGrantChoices"
        q = request["execute"][operation]
        q["kind"] = "ENHANCEMENT_GRANT_CHOICE_KIND_TARGET"
        q["offset"] = 1
        q["expectedChoicesRevision"] = "sha256:" + "a" * 64
        page = response["execute"][operation]
        page.pop("rules", None); page.pop("groups", None)
        completed = int(response["completedUnixMs"])
        row = {"observationRef": "otm1:" + "a" * 32,
               "target": {"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"},
               "rule": {"ruleSpace": "main", "ruleFingerprint": "sha256:" + "b" * 64},
               "issuedAtUnixMs": str(completed - 1), "validUntilUnixMs": str(completed + 10000)}
        page.update(kind=q["kind"], targetReviewSupported=True, choicesRevision=q["expectedChoicesRevision"], totalChoices=2, nextOffset=2, targets=[row])
        _validate_enhancement_grant_pair(operation, request, response, self.folder, self.folder)
        for mutate in (lambda x: x["execute"][operation].update(choicesRevision="sha256:" + "b" * 64),
                       lambda x: x["execute"][operation].update(targetReviewSupported=False)):
            changed = copy.deepcopy(response); mutate(changed)
            with self.assertRaises(BridgeContractVerificationError):
                _validate_enhancement_grant_pair(operation, request, changed, self.folder, self.folder)
        q.pop("expectedChoicesRevision")
        with self.assertRaises(BridgeContractVerificationError):
            _validate_enhancement_grant_request(operation, q, self.folder)


if __name__ == "__main__":
    unittest.main()

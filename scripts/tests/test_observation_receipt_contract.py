import copy
import json
from pathlib import Path
import unittest

from scripts.check_bridge_contract import (
    BridgeContractVerificationError,
    _validate_runtime_evidence_pair,
    _validate_runtime_evidence_request,
)


class ObservationReceiptContractTest(unittest.TestCase):
    def setUp(self):
        root = Path(__file__).resolve().parents[2] / "contracts/netpilot/v1/testdata/report_runtime_observations"
        self.request = json.loads((root / "minimal.request.json").read_text())["execute"]["reportRuntimeObservations"]
        self.legacy = json.loads((root / "minimal.response.json").read_text())["execute"]["reportRuntimeObservations"]
        self.receipt = json.loads((root / "receipt-only.response.json").read_text())["execute"]["reportRuntimeObservations"]

    def validate(self, request, response):
        _validate_runtime_evidence_pair("reportRuntimeObservations", request, response, Path("request.json"), Path("response.json"))

    def test_opt_in_is_boolean_and_keeps_omitted_false_legacy_shape(self):
        self.validate(self.request, self.legacy)
        explicit_false = {**self.request, "receiptOnly": False}
        self.validate(explicit_false, self.legacy)
        self.validate({**self.request, "receiptOnly": True}, self.receipt)
        for value in ("true", 1, None, {}, []):
            with self.subTest(value=value), self.assertRaises(BridgeContractVerificationError):
                _validate_runtime_evidence_request("reportRuntimeObservations", {**self.request, "receiptOnly": value}, Path("request.json"))
        for request, response in ((self.request, self.receipt), (explicit_false, self.receipt), ({**self.request, "receiptOnly": True}, self.legacy), ({**self.request, "receiptOnly": True}, {**self.receipt, "runtimeConfig": self.legacy["runtimeConfig"]})):
            with self.subTest(request=request.get("receiptOnly")), self.assertRaises(BridgeContractVerificationError):
                self.validate(request, response)

    def test_receipt_binds_exact_batch_provenance_counts_profile_and_committed_version(self):
        request = {**self.request, "receiptOnly": True}
        mutations = {
            "batch": lambda r: r.update(evidenceBatchId="other-batch"),
            "provenance": lambda r: r["provenance"].update(profileId="other-profile"),
            "count": lambda r: r.update(acceptedCount=0),
            "negative count": lambda r: r.update(acceptedCount=-1),
            "profile": lambda r: r["receipt"].update(profileId="other-profile"),
            "missing version": lambda r: r["receipt"].pop("committedStateVersion"),
            "zero generation": lambda r: r["receipt"]["committedStateVersion"].update(generation="0"),
            "old generation": lambda r: r["receipt"]["committedStateVersion"].update(generation="1"),
            "wrong lineage": lambda r: r["receipt"]["committedStateVersion"].update(lineage="s1:" + "2" * 32),
            "extra receipt field": lambda r: r["receipt"].update(runtimeConfig={}),
            "missing receipt": lambda r: r.pop("receipt"),
        }
        for label, mutate in mutations.items():
            response = copy.deepcopy(self.receipt)
            mutate(response)
            with self.subTest(label=label), self.assertRaises(BridgeContractVerificationError):
                self.validate(request, response)


if __name__ == "__main__":
    unittest.main()

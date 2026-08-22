#!/usr/bin/env bash
set -euo pipefail
umask 077
# Dedicated no-clear slice. This wrapper never installs/clears/uninstalls APKs,
# revokes another VPN's permission, changes font/network settings or emits probes.
# Caller deploys a newly built exact main/helper pair with retained-upgrade evidence first.
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "$repo/scripts/env.sh"
serial=""; app=""; helper=""; aar=""; build_evidence=""; before=""; upgraded=""; out=""
host_gate_evidence=""
while (($#)); do
    case "$1" in
        --serial) serial="$2";; --app-apk) app="$2";; --test-apk) helper="$2";;
        --aar) aar="$2";; --build-evidence) build_evidence="$2";;
        --before-upgrade) before="$2";; --after-upgrade) upgraded="$2";; --out) out="$2";;
        --host-gate-evidence) host_gate_evidence="$2";;
        *) echo 'Unknown or missing explicit preservation gate argument' >&2; exit 2;;
    esac
    shift 2
done
[[ "$serial" =~ ^[A-Za-z0-9._:-]{1,128}$ && -n "$out" ]]
for path in "$app" "$helper" "$aar" "$build_evidence" "$before" "$upgraded"; do [[ "$path" == /* && -f "$path" && ! -L "$path" ]]; done
[[ "$out" == /* && ! -e "$out" ]]; mkdir -m 700 "$out"
mkdir -m 700 "$out/.private"
cd "$repo"
# Require one complete, source-stable public gate. A reusable receipt must bind
# its original full log, completion nonce and every current validation input.
# This is not a supplied boolean or an older APK's acceptance result.
if [[ -n "$host_gate_evidence" ]]; then
    python3 scripts/android_host_gate_evidence.py verify --repo-root "$repo" \
        --evidence "$host_gate_evidence" >"$out/host-gate-verification.txt" 2>&1
else
    python3 scripts/android_host_gate_evidence.py run --repo-root "$repo" \
        --out "$out/host-gate" >"$out/host-gate-command.txt" 2>&1
    host_gate_evidence="$out/host-gate/receipt.json"
fi
python3 scripts/android_debug_build_evidence.py verify --repo-root "$repo" --evidence "$build_evidence" \
    --aar-abi arm64-v8a --target-platform android-arm64 --split-per-abi \
    --aar "$aar" --app-apk "$app" --test-apk "$helper"
python3 scripts/assert_android_device_ui_ready.py --serial "$serial" --adb "$(command -v adb)" --out "$out/ui-ready.txt"
[[ "$(adb -s "$serial" shell settings get system font_scale | tr -d '\r')" == '1.0' ]] || {
    echo 'Operator must select default font 1.0; gate does not change settings' >&2; exit 1;
}
scripts/assert_android_installed_apk_contract.sh --serial "$serial" --apk "$app" --out "$out/main-installed.txt"
scripts/assert_android_installed_apk_contract.sh --serial "$serial" --apk "$helper" \
    --package app.netpilot.android.test --out "$out/helper-installed.txt"
# Validate completed v2 retained-upgrade evidence before the UI slice, without
# force-stopping/re-exporting user configuration. Exact installed bytes were checked above.
python3 - "$before" "$upgraded" "$app" <<'PY'
import hashlib, json, sys
from pathlib import Path
from scripts.android_upgrade_retention import verify_retention
before, after, apk = map(Path, sys.argv[1:])
verify_retention(json.loads(before.read_text()), json.loads(after.read_text()), hashlib.sha256(apk.read_bytes()).hexdigest())
print('pre_ui_retained_upgrade=passed')
PY
run="$(python3 -c 'import uuid; print(uuid.uuid4().hex)')"
printf 'preserved_ui_run=%s\n' "$run" >"$out/run-id.txt"
target=app.netpilot.android.PreservedPhysicalUiAuthorizationInstrumentedTest
runner=app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner
cleanup_attempted=0
cleanup_status=1
quiet_sequence=0
failure_stage=before_preflight
quiet_assert() {
    local phase="$1"
    quiet_sequence=$((quiet_sequence + 1))
    # Android's instrumentation framework restarts its target before the test
    # body runs. A typed test cannot establish that this restart was safe.
    python3 scripts/android_instrumentation_quiet.py assert --adb "$(command -v adb)" \
        --serial "$serial" --out "$out/.private/quiet-$quiet_sequence-$phase" \
        >"$out/quiet-$quiet_sequence-$phase.txt" 2>&1
}
cleanup() {
    # Called only after the journey and all its original assertions passed.
    # The journey itself owns cleanup. An incomplete manifest never authorizes
    # another mutation or instrumentation, even if its fixture looks familiar.
    if ((cleanup_attempted)); then return "$cleanup_status"; fi
    cleanup_attempted=1
    cleanup_status=1
    local transcript instrument_status=0 post_status=0
    # collect() exclusively creates private0600 original bytes even when its
    # cleanup validation fails. A missing/invalid manifest never authorizes work.
    python3 scripts/android_preserved_ui_evidence.py --serial "$serial" --run "$run" \
        --out "$out/.private/pre-cleanup-owned-manifest.json" \
        >"$out/pre-cleanup-manifest-result.txt" 2>&1 || return $?
    printf '%s\n' read_only_verification >"$out/cleanup-action.txt" || return $?
    quiet_assert before-cleanup-verification || return $?
    transcript="$out/cleanup-readonly-verification.txt"
    adb -s "$serial" shell am instrument -w -r -e netpilotPreservedUiVerifyCleaned true \
        -e netpilotPreservedUiRun "$run" -e class "$target#verifyAlreadyCleanedManifestReadOnly" "$runner" \
        >"$transcript" 2>&1 || instrument_status=$?
    # Retain each raw outcome separately, including failing instrumentation.
    python3 scripts/android_preserved_ui_evidence.py --serial "$serial" --run "$run" \
        --out "$out/.private/post-cleanup-owned-manifest.json" \
        >"$out/post-cleanup-manifest-result.txt" 2>&1 || post_status=$?
    ((instrument_status == 0 && post_status == 0)) || return 1
    grep -Eq '^OK \(1 test\)' "$transcript" || return 1
    grep -qx 'INSTRUMENTATION_CODE: -1' "$transcript" || return 1
    if grep -Eq 'FAILURES!!!|INSTRUMENTATION_FAILED|INSTRUMENTATION_ABORTED' "$transcript"; then return 1; fi
    grep -qx 'INSTRUMENTATION_STATUS: netpilot_preserved_ui_cleaned_read_only=passed' "$transcript" || return 1
    cmp -s "$out/.private/pre-cleanup-owned-manifest.json" "$out/.private/post-cleanup-owned-manifest.json" || return 1
    cleanup_status=0
}
cleanup_on_exit() {
    local original_status=$?
    local primary_record_status=0 manifest_status=0 diagnostic_status=0
    trap - EXIT
    set +e
    # Keep the original failing exit and stage. Failure handling is exclusively
    # read-only: no cleanup(), second instrumentation, Stop or coherent capture.
    python3 - "$out/.private/failure-primary.json" "$original_status" "$failure_stage" <<'PY' \
        >"$out/failure-primary-record.txt" 2>&1
import json, os, sys
path, code, stage = sys.argv[1:]
fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
with os.fdopen(fd, 'w') as stream:
    json.dump({'original_exit_code': int(code), 'stage': stage,
               'cleanup_or_instrumentation_replayed': False}, stream, sort_keys=True)
    stream.write('\n'); stream.flush(); os.fsync(stream.fileno())
PY
    primary_record_status=$?
    python3 scripts/android_preserved_ui_evidence.py --serial "$serial" --run "$run" \
        --out "$out/.private/failure-owned-manifest.json" \
        >"$out/failure-manifest-result.txt" 2>&1
    manifest_status=$?
    python3 scripts/android_instrumentation_quiet.py diagnostic --adb "$(command -v adb)" \
        --serial "$serial" --out "$out/.private/failure-diagnostic" \
        >"$out/failure-diagnostic-result.txt" 2>&1
    diagnostic_status=$?
    python3 - "$out/.private/failure-secondary.json" "$primary_record_status" "$manifest_status" "$diagnostic_status" <<'PY' \
        >"$out/failure-secondary-record.txt" 2>&1
import json, os, sys
path, primary, manifest, diagnostic = sys.argv[1:]
fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
with os.fdopen(fd, 'w') as stream:
    json.dump({'primary_record_exit_code': int(primary), 'readonly_manifest_exit_code': int(manifest),
               'readonly_unstable_TAR_exit_code': int(diagnostic),
               'none_of_these_replace_the_original_failure': True}, stream, sort_keys=True)
    stream.write('\n'); stream.flush(); os.fsync(stream.fileno())
PY
    exit "$original_status"
}
trap cleanup_on_exit EXIT
quiet_assert before-preflight
adb -s "$serial" shell am instrument -w -r -e netpilotPreservedUiPreflight true \
    -e class "$target#proveStoppedOwnerAndEmptyPendingSlotBeforePrivateCapture" "$runner" \
    >"$out/preflight.txt" 2>&1
grep -qx 'INSTRUMENTATION_STATUS: netpilot_preserved_ui_preflight=passed' "$out/preflight.txt"
grep -qx 'INSTRUMENTATION_STATUS: netpilot_preserved_vpn_permission=granted' "$out/preflight.txt"
grep -Eq '^OK \(1 test\)' "$out/preflight.txt"
grep -qx 'INSTRUMENTATION_CODE: -1' "$out/preflight.txt"
if grep -Eq 'FAILURES!!!|INSTRUMENTATION_FAILED|INSTRUMENTATION_ABORTED' "$out/preflight.txt"; then exit 1; fi
# The prior pure system guard and typed preflight apply only to this controlled
# quiet period. Instrumentation itself can restart the target package.
failure_stage=before_ui_capture
python3 scripts/android_upgrade_retention.py capture --serial "$serial" \
    --out "$out/before-ui-retention.json" --private-archive-out "$out/.private/before-ui-data.tar"
failure_stage=before_ui_journey
quiet_assert before-journey
failure_stage=ui_journey
adb -s "$serial" shell am instrument -w -r -e netpilotPreservedUiScenario true \
    -e netpilotPreservedUiRun "$run" -e class "$target#preservedImportPreviewBackConfirmAndStop" "$runner" \
    >"$out/journey.txt" 2>&1
# adb exit 0 alone does not mean an instrumentation test passed.
grep -qx 'INSTRUMENTATION_STATUS: netpilot_preserved_ui_safe_slice=passed' "$out/journey.txt"
grep -qx 'INSTRUMENTATION_STATUS: netpilot_j3_cold_hot=open' "$out/journey.txt"
grep -Eq '^OK \(1 test\)' "$out/journey.txt"
grep -qx 'INSTRUMENTATION_CODE: -1' "$out/journey.txt"
if grep -Eq 'FAILURES!!!|INSTRUMENTATION_FAILED|INSTRUMENTATION_ABORTED' "$out/journey.txt"; then exit 1; fi
failure_stage=completed_journey_readonly_verification
cleanup
failure_stage=completed_owned_manifest_read
python3 scripts/android_preserved_ui_evidence.py --serial "$serial" --run "$run" \
    --out "$out/.private/owned-manifest.json"
# The typed cleanup proves actual STOPPED before this second coherent capture.
# Keep the original strict result separate from the new, evidence-bound empty
# intent CAS criterion. The completed earlier upgrade evidence is unchanged.
failure_stage=after_ui_capture
python3 scripts/android_upgrade_retention.py capture --serial "$serial" \
    --out "$out/after-ui-retention.json" --private-archive-out "$out/.private/after-ui-data.tar"
failure_stage=original_and_owned_ui_retention
python3 scripts/android_preserved_ui_retention.py \
    --before "$out/before-ui-retention.json" --after "$out/after-ui-retention.json" \
    --manifest "$out/.private/owned-manifest.json" --run "$run" --app-apk "$app" \
    --before-archive "$out/.private/before-ui-data.tar" --after-archive "$out/.private/after-ui-data.tar" \
    --strict-out "$out/strict-ui-runtime-retention.json" --out "$out/owned-ui-retention.json"
failure_stage=final_same_source_host_receipt
python3 scripts/android_host_gate_evidence.py verify --repo-root "$repo" \
    --evidence "$host_gate_evidence" >"$out/host-gate-final-verification.txt" 2>&1
trap - EXIT
printf '%s\n' 'preserved_ui_safe_slice=passed' 'owned_ui_retention_criterion=passed' \
    'original_strict_retention_result=see_strict-ui-runtime-retention.json' \
    'j3_target_detail_cold_hot=open' 'full_goal_accepted=false'

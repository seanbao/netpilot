#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FUZZ_TIME="${FUZZ_TIME:-60s}"
FUZZ_SUMMARY="${FUZZ_SUMMARY:-}"

targets=(
    "./internal/appservice|FuzzDecodeStateSnapshot"
    "./internal/appservice|FuzzParseMutationLogicalID"
    "./internal/appservice|FuzzCanonicalCoreMutationPayload"
    "./internal/appservice|FuzzRuntimePathPlan"
    "./internal/compiler/mihomo|FuzzCompile"
    "./internal/contractschema|FuzzDescriptorSetDecodeNeverPanics"
    "./internal/controlv1|FuzzExecutorNeverPanics"
    "./internal/importer/clash|FuzzImportProfile"
    "./internal/policycatalog|FuzzResolveBuiltInPolicy"
    "./internal/routing|FuzzCompileCanonicalPolicyIsDeterministic"
    "./internal/routing|FuzzRankIsDeterministicAndBounded"
    "./internal/routing|FuzzParseCanonicalRoutePlanSnapshot"
    "./internal/routing|FuzzParseCanonicalRouteCatalog"
    "./internal/redaction|FuzzString"
    "./mobile/mihomo|FuzzParseConnectProbeRequest"
)

cd "$REPO_ROOT"
completed=0
for entry in "${targets[@]}"; do
    package="${entry%%|*}"
    target="${entry#*|}"
    printf 'go_fuzz package=%s target=%s duration=%s\n' "$package" "$target" "$FUZZ_TIME"
    go test "$package" -run='^$' -fuzz="^${target}$" -fuzztime="$FUZZ_TIME"
    completed=$((completed + 1))
done

if [[ -n "$FUZZ_SUMMARY" ]]; then
    summary_dir="$(dirname "$FUZZ_SUMMARY")"
    mkdir -p "$summary_dir"
    summary_tmp="$(mktemp "$summary_dir/.go-fuzz-summary.XXXXXX")"
    cleanup_summary() {
        rm -f "$summary_tmp"
    }
    trap cleanup_summary EXIT
    {
        echo "go_fuzz_contract=passed"
        echo "go_fuzz_duration_per_target=$FUZZ_TIME"
        echo "go_fuzz_target_count=${#targets[@]}"
        echo "go_fuzz_completed_count=$completed"
        index=0
        for entry in "${targets[@]}"; do
            index=$((index + 1))
            echo "go_fuzz_target_$index=$entry"
        done
    } >"$summary_tmp"
    mv -f "$summary_tmp" "$FUZZ_SUMMARY"
    trap - EXIT
    cat "$FUZZ_SUMMARY"
fi

.PHONY: test test-mihomo-patch test-mihomo-patch-race test-go-portability test-race test-coverage benchmark-routing fuzz-smoke test-scripts test-contract bridge-bindings bridge-bindings-check verify-local verify-local-inner build import-fixture compile-fixture flutter-check apk apk-x64 verify-debug-apk-x64 verify-debug-gradle-apk-x64 debug-apk-arm64 verify-debug-apk-arm64 release-signing-env verify-release-apk release-apk release-apk-arm64 release-apk-full release-apk-x64 release-contract-test-x64 release-contract-test-arm64 android-aar android-aar-arm64 android-aar-x64 android-aar-full-arm64 android-aar-full-x64 verify-android-aar android-lint install-apk install-release-apk android-preflight android-startup-diagnostics android-app-diagnostics android-connected-reset android-connected-test android-connected-test-x64 android-connected-test-api24-arm64 android-connected-contract android-connected-contract-api24 android-notification-stop-process-death-gate android-vpn-permission-e2e-x64 android-vpn-permission-e2e-arm64 android-vpn-takeover-e2e-arm64 android-live-yaml-smoke-x64 android-live-yaml-smoke-arm64 android-physical-arm64-runtime-suite android-physical-arm64-full-ui-journey android-live-yaml-smoke-arm64-status android-verify-x64 clean-android-artifacts

# A dry-run, touch, question, or ignore-errors Make mode can turn a verification
# target into a successful no-op. Reject those modes at parse time for the
# public gate and its internal target; the isolation wrapper also starts the
# inner Make with a clean flag environment.
_netpilot_verify_goals := $(filter test verify-local verify-local-inner,$(MAKECMDGOALS))
ifeq ($(strip $(MAKECMDGOALS)),)
_netpilot_verify_goals := test
endif
ifneq ($(strip $(_netpilot_verify_goals)),)
_netpilot_make_short_flags := $(firstword $(MAKEFLAGS))
ifneq ($(filter -%,$(_netpilot_make_short_flags)),)
_netpilot_make_short_flags :=
endif
_netpilot_make_unsafe_long_flags := $(filter --dry-run --just-print --recon --touch --question --ignore-errors,$(MAKEFLAGS))
ifneq ($(strip $(or \
	$(findstring n,$(_netpilot_make_short_flags)), \
	$(findstring t,$(_netpilot_make_short_flags)), \
	$(findstring q,$(_netpilot_make_short_flags)), \
	$(findstring i,$(_netpilot_make_short_flags)), \
	$(_netpilot_make_unsafe_long_flags))),)
$(error verify-local forbids dry-run, touch, question, and ignore-errors Make modes)
endif
endif
.PHONY: test-go
.PHONY: android-inspect-apk

override SHELL := /usr/bin/bash
override .SHELLFLAGS := -p -c
override MAKE := /usr/bin/make
unexport BASH_ENV
unexport ENV
ENV := source scripts/env.sh
VERIFY_LOCAL_OFFLINE := $(if $(filter 1,$(NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE)),1,)
FLUTTER_PUB_OFFLINE_ARG := $(if $(VERIFY_LOCAL_OFFLINE),--offline,)
FLUTTER_NO_PUB_ARG := $(if $(VERIFY_LOCAL_OFFLINE),--no-pub,)
GRADLE_OFFLINE_ARG := $(if $(VERIFY_LOCAL_OFFLINE),--offline,)
ANDROID_AAR_ABI ?=
ANDROID_AAR_VARIANT ?=
ANDROID_AAR_DIR := ui/flutter/android/app/libs
ANDROID_AAR_PATH = $(ANDROID_AAR_DIR)/netpilot-$(ANDROID_AAR_VARIANT)-$(ANDROID_AAR_ABI).aar
override ANDROID_BIND_STANDARD_TAGS := foss,with_gvisor,cmfa
override ANDROID_BIND_FULL_TAGS := foss,with_gvisor,cmfa
override ANDROID_BIND_LDFLAGS := -s -w
ANDROID_RELEASE_APK ?= ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk
ANDROID_RELEASE_X64_APK ?= ui/flutter/build/app/outputs/flutter-apk/app-release.apk
ANDROID_DEBUG_X64_APK ?= ui/flutter/build/app/outputs/flutter-apk/app-debug.apk
ANDROID_DEBUG_X64_GRADLE_APK ?= ui/flutter/build/app/outputs/apk/debug/app-debug.apk
ANDROID_DEBUG_ARM64_APK ?= ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
ANDROID_DEBUG_ARM64_GRADLE_APK ?= ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk
# Zipflinger updates existing APKs in place and can retain large holes when the
# nondeterministic gomobile library changes. Keep cleanup fixed to known build
# outputs instead of the overridable verification paths above.
override ANDROID_DEBUG_X64_BUILD_OUTPUTS := \
	ui/flutter/build/app/outputs/flutter-apk/app-debug.apk \
	ui/flutter/build/app/outputs/flutter-apk/app-debug.apk.sha1 \
	ui/flutter/build/app/outputs/apk/debug/app-debug.apk
override ANDROID_DEBUG_ARM64_BUILD_OUTPUTS := \
	ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk \
	ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk.sha1 \
	ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk
ANDROID_CONNECTED_RESULTS ?= ui/flutter/build/app/outputs/androidTest-results/connected/debug
ANDROID_CONNECTED_RUN_MARKER ?= tmp/android-connected/run-start.marker
ANDROID_NOTIFICATION_STOP_PROCESS_DEATH_EVIDENCE ?= $(ANDROID_CONNECTED_RESULTS)/notification-stop-process-death
ANDROID_VPN_PERMISSION_E2E_EVIDENCE ?= $(ANDROID_CONNECTED_RESULTS)/vpn-permission-e2e
ANDROID_VPN_PERMISSION_E2E_ARM64_EVIDENCE ?= tmp/android-vpn-permission-e2e-arm64/$(shell date +%Y%m%d-%H%M%S)
ANDROID_VPN_TAKEOVER_E2E_ARM64_EVIDENCE ?= tmp/android-vpn-takeover-e2e-arm64/$(shell date +%Y%m%d-%H%M%S)
ANDROID_LIVE_YAML_X64_EVIDENCE ?= tmp/android-live-yaml-x64/$(shell date +%Y%m%d-%H%M%S)
ANDROID_LIVE_YAML_ARM64_EVIDENCE ?= tmp/android-live-yaml-arm64/$(shell date +%Y%m%d-%H%M%S)
ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_EVIDENCE ?= tmp/android-physical-arm64-runtime-suite/$(shell date +%Y%m%d-%H%M%S)
ANDROID_PHYSICAL_ARM64_FULL_UI_JOURNEY_EVIDENCE ?= tmp/android-physical-arm64-full-ui-journey/$(shell date +%Y%m%d-%H%M%S)
ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH ?=
override ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH := $(value ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH)
export ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH
ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR ?= 0
ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD ?=
NETPILOT_PRIVATE_YAML ?= $(CURDIR)/.private/clash-meta-android.yaml
override ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD_ENABLED = $(if $(filter 1,$(words $(strip $(ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD)))),$(if $(filter-out 1,$(strip $(ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD))),,1),)
override ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD_VALID = $(if $(strip $(ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD)),$(ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD_ENABLED),1)
ifndef ANDROID_API24_ARM64_EVIDENCE
ANDROID_API24_ARM64_EVIDENCE ?= tmp/android-api24-arm64/$(shell date +%Y%m%d-%H%M%S)
endif
ANDROID_API24_ARM64_DEVICE_EVIDENCE ?= $(ANDROID_API24_ARM64_EVIDENCE)/device-before.txt

test: verify-local

test-go:
	go test ./...
	$(MAKE) test-mihomo-patch

test-mihomo-patch:
	@test "$$(go list -m -f '{{with .Replace}}{{.Dir}}{{end}}' github.com/metacubex/mihomo)" = "$$(pwd)/third_party/mihomo" || { echo "Mihomo local patch replacement is not active" >&2; exit 1; }
	cd third_party/mihomo && go test -count=1 ./adapter/provider -run '^TestHealthCheckClose'
	cd third_party/mihomo && go test -count=1 ./component/resource -run '^TestFetcherClose'
	cd third_party/mihomo && go test -count=1 ./dns -run '^TestSystemResolverStore'
	cd third_party/mihomo && go test -count=1 ./hub
	cd third_party/mihomo && go test -count=1 ./hub/executor
	cd third_party/mihomo && go test -count=1 ./tunnel/statistic
	cd third_party/mihomo && go test -count=1 ./tunnel

test-mihomo-patch-race:
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./adapter/provider -run '^TestHealthCheckClose'
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./component/resource -run '^TestFetcherClose'
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./dns -run '^TestSystemResolverStore'
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./hub
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./hub/executor
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./tunnel/statistic
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./tunnel

test-go-portability:
	scripts/check-go-portability.sh

test-race:
	CGO_ENABLED=1 go test -race -count=1 ./...
	$(MAKE) test-mihomo-patch-race

test-coverage:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_go_coverage.py

benchmark-routing:
	$(ENV) && NETPILOT_ROUTING_PERFORMANCE_GATE=1 go test ./internal/routing \
		-run '^TestRankMaxCandidatesP99Budget$$' \
		-bench '^BenchmarkRankMaxPolicyCandidates$$' \
		-benchmem -benchtime=1s -count=1

fuzz-smoke:
	FUZZ_TIME=1x scripts/run-go-fuzz.sh

test-scripts:
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s scripts/tests -p 'test_*.py'
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/check_repository_hygiene.py
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_architecture_boundaries.py
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_adaptive_routing_architecture.py
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_gradle_wrapper.py

test-contract:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/check_bridge_contract.py

bridge-bindings:
	$(ENV) && cd ui/flutter && dart pub get --enforce-lockfile $(FLUTTER_PUB_OFFLINE_ARG)
	$(ENV) && PYTHONDONTWRITEBYTECODE=1 python3 scripts/generate_bridge_bindings.py --write

bridge-bindings-check:
	$(ENV) && cd ui/flutter && dart pub get --enforce-lockfile $(FLUTTER_PUB_OFFLINE_ARG)
	$(ENV) && PYTHONDONTWRITEBYTECODE=1 python3 scripts/generate_bridge_bindings.py

verify-local:
	+/usr/bin/bash -p scripts/verify-local-no-device.sh

verify-local-inner:
	@scripts/assert-verify-local-no-device-isolation.sh
	$(ENV) && go test ./...
	$(MAKE) test-mihomo-patch
	$(MAKE) test-go-portability
	$(ENV) && go vet ./...
	$(ENV) && CGO_ENABLED=1 go test -race -count=1 ./...
	$(MAKE) test-mihomo-patch-race
	$(MAKE) test-coverage
	$(MAKE) benchmark-routing
	$(MAKE) fuzz-smoke
	$(MAKE) test-scripts
	$(MAKE) test-contract
	$(MAKE) bridge-bindings-check
	$(ENV) && dart format --output=none --set-exit-if-changed ui/flutter/lib ui/flutter/test ui/flutter/tool
	$(ENV) && cd ui/flutter && flutter analyze $(FLUTTER_NO_PUB_ARG) lib test tool
	$(ENV) && cd ui/flutter && flutter test $(FLUTTER_NO_PUB_ARG)
	$(MAKE) android-aar-x64
	$(ENV) && cd ui/flutter/android && ./gradlew --no-daemon $(GRADLE_OFFLINE_ARG) \
		-PnetpilotAarAbi=x86_64 \
		-PnetpilotAarVariant=standard \
		:app:testDebugUnitTest :app:compileDebugAndroidTestKotlin
	$(MAKE) android-lint
	find scripts -maxdepth 1 -type f -name '*.sh' -print0 | xargs -0 -r bash -n
	@scripts/assert-verify-local-no-device-isolation.sh --complete gate

build:
	mkdir -p bin
	go build -buildvcs=false -o bin/netpilot ./cmd/netpilot

import-fixture:
	go run ./cmd/netpilot import fixtures/mihomo/basic.yaml --pretty

compile-fixture:
	go run ./cmd/netpilot compile fixtures/mihomo/basic.yaml --out /tmp/netpilot-basic.mihomo.yaml

flutter-check:
	$(ENV) && command -v flutter
	$(ENV) && cd ui/flutter && flutter doctor

apk: debug-apk-arm64

apk-x64:
	$(MAKE) android-aar-x64
	rm -f -- $(ANDROID_DEBUG_X64_BUILD_OUTPUTS)
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=x86_64 \
		NETPILOT_ANDROID_AAR_VARIANT=standard \
		flutter build apk --debug --target-platform android-x64
	$(MAKE) verify-debug-apk-x64

verify-debug-apk-x64:
	$(ENV) && python3 scripts/assert_android_debug_apk.py \
		--apk "$(ANDROID_DEBUG_X64_APK)" \
		--expected-abi x86_64 \
		--matching-apk "$(ANDROID_DEBUG_X64_GRADLE_APK)"

verify-debug-gradle-apk-x64:
	$(ENV) && python3 scripts/assert_android_debug_apk.py \
		--apk "$(ANDROID_DEBUG_X64_GRADLE_APK)" \
		--expected-abi x86_64

debug-apk-arm64:
	$(MAKE) android-aar-arm64
	rm -f -- $(ANDROID_DEBUG_ARM64_BUILD_OUTPUTS)
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=arm64-v8a \
		NETPILOT_ANDROID_AAR_VARIANT=standard \
		flutter build apk --debug --split-per-abi --target-platform android-arm64
	$(MAKE) verify-debug-apk-arm64

verify-debug-apk-arm64:
	$(ENV) && python3 scripts/assert_android_debug_apk.py \
		--apk "$(ANDROID_DEBUG_ARM64_APK)" \
		--expected-abi arm64-v8a \
		--matching-apk "$(ANDROID_DEBUG_ARM64_GRADLE_APK)"

release-apk: release-apk-arm64

release-signing-env:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_release_signing_environment.py

verify-release-apk:
	$(ENV) && python3 scripts/assert_android_release.py \
		--apk "$(ANDROID_RELEASE_APK)" \
		--expected-abi arm64-v8a \
		--flutter-split-per-abi

release-apk-arm64: release-signing-env
	$(MAKE) android-aar-arm64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=arm64-v8a \
		NETPILOT_ANDROID_AAR_VARIANT=standard \
		flutter build apk --release --split-per-abi --target-platform android-arm64
	$(MAKE) verify-release-apk

release-apk-full: release-signing-env
	$(MAKE) android-aar-full-arm64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=arm64-v8a \
		NETPILOT_ANDROID_AAR_VARIANT=full \
		flutter build apk --release --split-per-abi --target-platform android-arm64
	$(ENV) && python3 scripts/assert_android_release.py \
		--apk "$(ANDROID_RELEASE_APK)" \
		--expected-abi arm64-v8a \
		--flutter-split-per-abi
	$(MAKE) android-aar-full-x64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=x86_64 \
		NETPILOT_ANDROID_AAR_VARIANT=full \
		flutter build apk --release --target-platform android-x64
	$(ENV) && python3 scripts/assert_android_release.py \
		--apk "$(ANDROID_RELEASE_X64_APK)" --expected-abi x86_64

release-apk-x64: release-signing-env
	$(MAKE) android-aar-x64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=x86_64 \
		NETPILOT_ANDROID_AAR_VARIANT=standard \
		flutter build apk --release --target-platform android-x64
	$(ENV) && python3 scripts/assert_android_release.py --apk "$(ANDROID_RELEASE_X64_APK)" --expected-abi x86_64

release-contract-test-x64:
	$(MAKE) android-aar-x64
	$(ENV) && cd ui/flutter && flutter pub get --enforce-lockfile $(FLUTTER_PUB_OFFLINE_ARG)
	$(ENV) && scripts/android-release-contract-test.sh

release-contract-test-arm64:
	$(MAKE) android-aar-arm64
	$(ENV) && cd ui/flutter && flutter pub get --enforce-lockfile $(FLUTTER_PUB_OFFLINE_ARG)
	$(ENV) && ANDROID_RELEASE_CONTRACT_ABI=arm64-v8a scripts/android-release-contract-test.sh

install-apk: debug-apk-arm64
	$(ENV) && adb install -r "$(ANDROID_DEBUG_ARM64_APK)"

install-release-apk: release-apk
	$(ENV) && adb install -r $(ANDROID_RELEASE_APK)

android-preflight:
	$(ENV) && scripts/android-preflight.sh --require-release-signature --require-device

android-inspect-apk:
	$(ENV) && scripts/android-preflight.sh --require-release-signature

android-startup-diagnostics:
	$(ENV) && scripts/android-startup-diagnostics.sh

android-app-diagnostics:
	$(ENV) && test -n "$$APP_DIAGNOSTICS" && scripts/android-startup-diagnostics.sh --app-diagnostics-only "$$APP_DIAGNOSTICS"

android-connected-reset:
	$(ENV) && adb shell pm clear app.netpilot.android
	$(ENV) && adb shell pm clear app.netpilot.android.test

android-connected-test: android-connected-test-x64

android-connected-test-x64:
	$(MAKE) android-aar-x64
	rm -rf "$(ANDROID_CONNECTED_RESULTS)"
	$(ENV) && scripts/android-install-debug-test.sh \
		--aar-abi x86_64 \
		--target-platform android-x64
	$(MAKE) verify-debug-gradle-apk-x64
	$(MAKE) android-connected-reset
	-$(ENV) && adb shell appops set app.netpilot.android ACTIVATE_VPN allow
	mkdir -p "$(dir $(ANDROID_CONNECTED_RUN_MARKER))"
	touch "$(ANDROID_CONNECTED_RUN_MARKER)"
	$(ENV) && cd ui/flutter/android && ./gradlew \
		-PnetpilotAarAbi=x86_64 \
		-PnetpilotAarVariant=standard \
		-Ptarget-platform=android-x64 \
		connectedDebugAndroidTest
	$(MAKE) android-connected-contract
	$(ENV) && scripts/android-install-debug-test.sh \
		--aar-abi x86_64 \
		--target-platform android-x64 \
		--reuse-built-apks
	$(ENV) && scripts/android-notification-stop-process-death-gate.sh \
		--skip-build \
		--already-reinstalled \
		--out "$(ANDROID_NOTIFICATION_STOP_PROCESS_DEATH_EVIDENCE)"
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--skip-build \
		--out "$(ANDROID_VPN_PERMISSION_E2E_EVIDENCE)"

android-connected-test-api24-arm64:
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must select one API 24 arm64 device" >&2; exit 2; }
	mkdir -p "$(ANDROID_API24_ARM64_EVIDENCE)"
	$(ENV) && scripts/assert_android_device_contract.sh \
		--serial "$$ANDROID_SERIAL" \
		--expected-api 24 \
		--expected-abi arm64-v8a \
		--out "$(ANDROID_API24_ARM64_DEVICE_EVIDENCE)"
	$(MAKE) debug-apk-arm64
	$(ENV) && python3 scripts/assert_android_debug_apk.py \
		--apk "$(ANDROID_DEBUG_ARM64_APK)" \
		--expected-abi arm64-v8a \
		--matching-apk "$(ANDROID_DEBUG_ARM64_GRADLE_APK)" \
		| tee "$(ANDROID_API24_ARM64_EVIDENCE)/apk-contract.txt"
	rm -rf "$(ANDROID_CONNECTED_RESULTS)"
	$(ENV) && scripts/android-install-debug-test.sh \
		--serial "$$ANDROID_SERIAL" \
		--aar-abi arm64-v8a \
		--target-platform android-arm64 \
		--split-per-abi
	$(MAKE) android-connected-reset
	$(ENV) && scripts/assert_android_installed_apk_contract.sh \
		--serial "$$ANDROID_SERIAL" \
		--apk "$(ANDROID_DEBUG_ARM64_APK)" \
		--out "$(ANDROID_API24_ARM64_EVIDENCE)/installed-before.txt"
	-$(ENV) && adb -s "$$ANDROID_SERIAL" shell appops set app.netpilot.android ACTIVATE_VPN allow
	mkdir -p "$(dir $(ANDROID_CONNECTED_RUN_MARKER))"
	touch "$(ANDROID_CONNECTED_RUN_MARKER)"
	$(ENV) && cd ui/flutter/android && ./gradlew \
		-PnetpilotAarAbi=arm64-v8a \
		-PnetpilotAarVariant=standard \
		-Ptarget-platform=android-arm64 \
		-Psplit-per-abi=true \
		connectedDebugAndroidTest
	$(MAKE) android-connected-contract-api24 \
		ANDROID_CONNECTED_RESULTS="$(ANDROID_CONNECTED_RESULTS)" \
		ANDROID_API24_ARM64_EVIDENCE="$(ANDROID_API24_ARM64_EVIDENCE)"
	$(ENV) && scripts/android-install-debug-test.sh \
		--serial "$$ANDROID_SERIAL" \
		--aar-abi arm64-v8a \
		--target-platform android-arm64 \
		--split-per-abi \
		--reuse-built-apks
	$(ENV) && scripts/android-notification-stop-process-death-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--skip-build \
		--already-reinstalled \
		--out "$(ANDROID_NOTIFICATION_STOP_PROCESS_DEATH_EVIDENCE)"
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--expected-abi arm64-v8a \
		--require-physical \
		--skip-build \
		--out "$(ANDROID_API24_ARM64_EVIDENCE)/vpn-permission-e2e"
	$(ENV) && scripts/assert_android_device_contract.sh \
		--serial "$$ANDROID_SERIAL" \
		--expected-api 24 \
		--expected-abi arm64-v8a \
		--same-as "$(ANDROID_API24_ARM64_DEVICE_EVIDENCE)" \
		--out "$(ANDROID_API24_ARM64_EVIDENCE)/device-after.txt"
	$(ENV) && scripts/assert_android_installed_apk_contract.sh \
		--serial "$$ANDROID_SERIAL" \
		--apk "$(ANDROID_DEBUG_ARM64_APK)" \
		--out "$(ANDROID_API24_ARM64_EVIDENCE)/installed-after.txt"
	rm -rf "$(ANDROID_API24_ARM64_EVIDENCE)/connected-results"
	cp -a "$(ANDROID_CONNECTED_RESULTS)" "$(ANDROID_API24_ARM64_EVIDENCE)/connected-results"

android-connected-contract:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_connected_contract.py \
		--results-dir "$(ANDROID_CONNECTED_RESULTS)" \
		--run-marker "$(ANDROID_CONNECTED_RUN_MARKER)"

android-connected-contract-api24:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_connected_contract.py \
		--results-dir "$(ANDROID_CONNECTED_RESULTS)" \
		--profile api24 \
		--device-evidence "$(ANDROID_API24_ARM64_DEVICE_EVIDENCE)" \
		--run-marker "$(ANDROID_CONNECTED_RUN_MARKER)"

android-notification-stop-process-death-gate:
	$(ENV) && scripts/android-notification-stop-process-death-gate.sh

android-vpn-permission-e2e-x64:
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--expected-abi x86_64 \
		--out "$(ANDROID_VPN_PERMISSION_E2E_EVIDENCE)"

android-vpn-permission-e2e-arm64:
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must explicitly select one physical arm64 Android device" >&2; exit 2; }
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--expected-abi arm64-v8a \
		--require-physical \
		--out "$(ANDROID_VPN_PERMISSION_E2E_ARM64_EVIDENCE)"

android-vpn-takeover-e2e-arm64:
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must explicitly select one physical arm64 Android device" >&2; exit 2; }
	$(ENV) && scripts/android-vpn-takeover-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--expected-abi arm64-v8a \
		--require-physical \
		--out "$(ANDROID_VPN_TAKEOVER_E2E_ARM64_EVIDENCE)"

android-live-yaml-smoke-x64:
	@echo "android_live_yaml_smoke_x64=developer_only_not_physical_acceptance"
	$(ENV) && test -f "$(NETPILOT_PRIVATE_YAML)"
	$(MAKE) android-aar-x64
	$(ENV) && NETPILOT_PRIVATE_YAML="$(NETPILOT_PRIVATE_YAML)" scripts/android-install-debug-test.sh \
		--aar-abi x86_64 \
		--target-platform android-x64
	$(MAKE) verify-debug-gradle-apk-x64
	$(ENV) && adb shell pm clear app.netpilot.android
	$(ENV) && adb shell pm clear app.netpilot.android.test
	$(ENV) && if adb get-serialno | grep -q '^emulator-'; then \
		adb shell svc wifi enable; \
		adb shell cmd wifi connect-network AndroidWifi open || true; \
		sleep 5; \
	fi
	$(ENV) && adb shell appops set app.netpilot.android ACTIVATE_VPN allow
	mkdir -p "$(ANDROID_LIVE_YAML_X64_EVIDENCE)"
	rm -f "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/run-marker.txt" "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/instrumentation.txt"
	@printf 'android_live_yaml_smoke_x64_started_at=%s\n' "$$(date -Is)" >"$(ANDROID_LIVE_YAML_X64_EVIDENCE)/run-marker.txt"
	$(ENV) && set -euo pipefail; \
		private_yaml_sha256="$$(sha256sum "$(NETPILOT_PRIVATE_YAML)" | awk '{print $$1}')"; \
		private_yaml_bytes="$$(wc -c <"$(NETPILOT_PRIVATE_YAML)" | tr -d '[:space:]')"; \
		adb shell am instrument -w -r \
			-e netpilotLiveYamlSmoke true \
			-e netpilotLiveYamlSha256 "$$private_yaml_sha256" \
			-e netpilotLiveYamlBytes "$$private_yaml_bytes" \
			-e class "app.netpilot.android.LiveClashMetaAndroidInstrumentedTest#importedPrivateYamlCompletesTwoDataPlaneCyclesAcrossStopAndRestart" \
			app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner \
			2>&1 | tee "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/instrumentation.txt"
	$(ENV) && set -euo pipefail; \
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_instrumentation_one_test.py \
		--output "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/instrumentation.txt" \
		--run-marker "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/run-marker.txt" \
		--class app.netpilot.android.LiveClashMetaAndroidInstrumentedTest \
		--test importedPrivateYamlCompletesTwoDataPlaneCyclesAcrossStopAndRestart \
		--ordered-status "netpilot_live_data_plane_stage=cycle_1_resources_ready" \
		--ordered-status "netpilot_live_data_plane_stage=cycle_1_protect_exercised" \
		--ordered-status "netpilot_live_data_plane_stage=smart_routing_soak_started" \
		--ordered-status "netpilot_live_data_plane_stage=smart_routing_soak_crossed_35s" \
		--ordered-status "netpilot_live_data_plane_stage=smart_routing_soak_crossed_70s" \
		--ordered-status "netpilot_live_data_plane_stage=smart_routing_soak_completed_90s" \
		--ordered-status "netpilot_live_data_plane_stage=cycle_2_resources_ready" \
		--ordered-status "netpilot_live_data_plane_stage=cycle_2_protect_exercised" \
		| tee "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/instrumentation-contract.txt"

android-live-yaml-smoke-arm64:
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must explicitly select one physical arm64 Android device" >&2; exit 2; }
	$(ENV) && NETPILOT_PRIVATE_YAML="$(NETPILOT_PRIVATE_YAML)" scripts/android-live-yaml-smoke-arm64.sh \
		--serial "$$ANDROID_SERIAL" \
		--out "$(ANDROID_LIVE_YAML_ARM64_EVIDENCE)"

android-physical-arm64-runtime-suite:
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must explicitly select one physical arm64 Android device" >&2; exit 2; }
	@python3 -c 'import os,re,sys; value=os.environ.get("ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH", ""); sys.exit(0 if re.fullmatch(r"/sdcard/Documents/clash/[A-Za-z0-9][A-Za-z0-9._-]{0,199}[.](?:yaml|yml)", value) else 2)' || { echo "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH must select one safe .yaml/.yml file under /sdcard/Documents/clash" >&2; exit 2; }
	$(ENV) && NETPILOT_PRIVATE_YAML="$(NETPILOT_PRIVATE_YAML)" scripts/android-physical-arm64-runtime-suite.sh \
		--serial "$$ANDROID_SERIAL" \
		--private-yaml-device-path "$(ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH)" \
		--out "$(ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_EVIDENCE)"

android-physical-arm64-full-ui-journey:
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must explicitly select one physical arm64 Android device" >&2; exit 2; }
	@test "$(ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR)" = "1" || { \
		echo "Set ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR=1 to acknowledge that the one initial pm clear destroys all saved NetPilot app data." >&2; \
		exit 2; \
	}
	@python3 -c 'import os,re,sys; value=os.environ.get("ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH", ""); sys.exit(0 if re.fullmatch(r"/sdcard/Documents/clash/[A-Za-z0-9][A-Za-z0-9._-]{0,199}[.](?:yaml|yml)", value) else 2)' || { echo "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH must select one safe .yaml/.yml file under /sdcard/Documents/clash" >&2; exit 2; }
	@test "$(ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD_VALID)" = "1" || { \
		echo "ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD must be empty or 1." >&2; \
		exit 2; \
	}
	$(ENV) && NETPILOT_PRIVATE_YAML="$(NETPILOT_PRIVATE_YAML)" scripts/android-physical-arm64-full-ui-journey.sh \
		--serial "$$ANDROID_SERIAL" \
		--private-yaml-device-path "$(ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH)" \
		--out "$(ANDROID_PHYSICAL_ARM64_FULL_UI_JOURNEY_EVIDENCE)" \
		--acknowledge-app-data-clear$(if $(ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD_ENABLED), --skip-build)

android-live-yaml-smoke-arm64-status:
	@echo "android_live_yaml_smoke_arm64=not_run_by_host_gate"
	@echo "android_live_yaml_smoke_arm64_reason=requires_explicit_physical_arm64_device_and_private_yaml"
	@echo "android_live_yaml_smoke_arm64_command=ANDROID_SERIAL=<physical-serial> make android-live-yaml-smoke-arm64"
	@echo "android_live_yaml_browser_interactive_acceptance=not_run_required_separately"

android-verify-x64:
	$(ENV) && scripts/android-verify.sh $(ANDROID_VERIFY_ARGS)

android-aar-arm64:
	$(MAKE) android-aar ANDROID_AAR_ABI=arm64-v8a ANDROID_AAR_VARIANT=standard

android-aar-x64:
	$(MAKE) android-aar ANDROID_AAR_ABI=x86_64 ANDROID_AAR_VARIANT=standard

android-aar-full-arm64:
	$(MAKE) android-aar ANDROID_AAR_ABI=arm64-v8a ANDROID_AAR_VARIANT=full

android-aar-full-x64:
	$(MAKE) android-aar ANDROID_AAR_ABI=x86_64 ANDROID_AAR_VARIANT=full

android-aar:
	$(ENV) && set -euo pipefail; \
		case "$(ANDROID_AAR_ABI)" in \
			arm64-v8a) bind_target=android/arm64 ;; \
			x86_64) bind_target=android/amd64 ;; \
			*) echo "ANDROID_AAR_ABI must be exactly arm64-v8a or x86_64" >&2; exit 2 ;; \
		esac; \
		case "$(ANDROID_AAR_VARIANT)" in \
			standard) bind_tags='$(ANDROID_BIND_STANDARD_TAGS)' ;; \
			full) bind_tags='$(ANDROID_BIND_FULL_TAGS)' ;; \
			*) echo "ANDROID_AAR_VARIANT must be exactly standard or full" >&2; exit 2 ;; \
		esac; \
		mkdir -p "$(ANDROID_AAR_DIR)"; \
		tmp_dir="$$(mktemp -d "$(ANDROID_AAR_DIR)/.netpilot-aar.XXXXXX")"; \
		trap 'rm -rf "$$tmp_dir"' EXIT; \
		tmp_aar="$$tmp_dir/$$(basename "$(ANDROID_AAR_PATH)")"; \
		GOFLAGS=-buildvcs=false gomobile bind \
			-target="$$bind_target" \
			-androidapi=23 \
			-javapkg=io.nekohasekai \
			-tags "$$bind_tags" \
			-ldflags '$(ANDROID_BIND_LDFLAGS)' \
			-o "$$tmp_aar" \
			./mobile/netpilot ./mobile/mihomo; \
		PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_aar_contract.py \
			--aar "$$tmp_aar" --expected-abi "$(ANDROID_AAR_ABI)"; \
		mv -f "$$tmp_aar" "$(ANDROID_AAR_PATH)"; \
		tmp_sources="$${tmp_aar%.aar}-sources.jar"; \
		if [[ -f "$$tmp_sources" ]]; then \
			mv -f "$$tmp_sources" "$(ANDROID_AAR_PATH:.aar=-sources.jar)"; \
		fi; \
		trap - EXIT; \
		rm -rf "$$tmp_dir"
	$(MAKE) verify-android-aar \
		ANDROID_AAR_ABI="$(ANDROID_AAR_ABI)" \
		ANDROID_AAR_VARIANT="$(ANDROID_AAR_VARIANT)"

verify-android-aar:
	@test -n "$(ANDROID_AAR_ABI)" || { echo "ANDROID_AAR_ABI is required" >&2; exit 2; }
	@test -n "$(ANDROID_AAR_VARIANT)" || { echo "ANDROID_AAR_VARIANT is required" >&2; exit 2; }
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_aar_contract.py \
		--aar "$(ANDROID_AAR_PATH)" --expected-abi "$(ANDROID_AAR_ABI)"

android-lint:
	$(MAKE) verify-android-aar ANDROID_AAR_ABI=x86_64 ANDROID_AAR_VARIANT=standard
	$(ENV) && cd ui/flutter/android && ./gradlew --no-daemon $(GRADLE_OFFLINE_ARG) \
		-PnetpilotAarAbi=x86_64 \
		-PnetpilotAarVariant=standard \
		:app:lintDebug

clean-android-artifacts:
	rm -rf ui/flutter/build ui/flutter/.dart_tool ui/flutter/android/.gradle ui/flutter/android/*.hprof
	rm -f $(ANDROID_AAR_DIR)/netpilot-*.aar $(ANDROID_AAR_DIR)/netpilot-*-sources.jar

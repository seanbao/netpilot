.PHONY: test test-mihomo-patch test-mihomo-patch-race test-go-portability test-race test-coverage benchmark-routing fuzz-smoke test-scripts test-contract bridge-bindings bridge-bindings-check verify-local verify-local-inner build import-fixture compile-fixture flutter-check apk apk-x64 verify-debug-apk-x64 verify-debug-gradle-apk-x64 debug-apk-arm64 verify-debug-apk-arm64 release-signing-env verify-release-apk release-apk release-apk-arm64 release-apk-full release-apk-x64 release-contract-test-x64 release-contract-test-arm64 android-aar android-aar-arm64 android-aar-x64 android-aar-full-arm64 android-aar-full-x64 verify-android-aar android-lint install-apk install-release-apk android-preflight android-startup-diagnostics android-app-diagnostics android-connected-reset android-connected-test android-connected-test-x64 android-connected-test-api24-arm64 android-connected-contract android-connected-contract-api24 android-notification-stop-process-death-gate android-vpn-permission-e2e-x64 android-vpn-permission-e2e-arm64 android-vpn-takeover-e2e-arm64 android-live-yaml-smoke-x64 android-live-yaml-smoke-arm64 android-physical-arm64-runtime-suite android-physical-arm64-full-ui-journey android-live-yaml-smoke-arm64-status android-verify-x64 clean-android-artifacts

# A dry-run, touch, question, or ignore-errors Make mode can turn a verification
# target into a successful no-op. Reject those modes at parse time for the
# public gate and its internal target; the isolation wrapper also starts the
# inner Make with a clean flag environment.
_netpilot_verify_goals := $(filter test verify-local verify-local-inner verify-local-android-inner,$(MAKECMDGOALS))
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

# Ignoring a failed reset-scope check must not continue to a later device recipe.
_netpilot_reset_goals := $(filter \
	android-connected-reset android-connected-test android-connected-test-x64 \
	android-connected-test-api24-arm64 android-notification-stop-process-death-gate \
	android-vpn-permission-e2e-x64 android-vpn-permission-e2e-arm64 \
	android-vpn-takeover-e2e-arm64 android-live-yaml-smoke-x64,$(MAKECMDGOALS))
ifneq ($(strip $(_netpilot_reset_goals)),)
ifneq ($(strip $(or $(findstring i,$(filter-out -%,$(firstword $(MAKEFLAGS)))),$(filter --ignore-errors,$(MAKEFLAGS)))),)
$(error Android reset targets forbid Make ignore-errors mode)
endif
endif

.PHONY: test-go test-native-composition test-native-composition-race
.PHONY: android-inspect-apk
.PHONY: build-preview-bundle-arm64 preview-bundle-arm64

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
# The build itself always uses pubspec.yaml. Advance this floor after distribution,
# including signed trials that must upgrade in place.
ANDROID_PREVIOUS_ARM64_VERSION_CODE ?= 8367
ANDROID_RELEASE_X64_APK ?= ui/flutter/build/app/outputs/flutter-apk/app-release.apk
ANDROID_DEBUG_X64_APK ?= ui/flutter/build/app/outputs/flutter-apk/app-debug.apk
ANDROID_DEBUG_X64_GRADLE_APK ?= ui/flutter/build/app/outputs/apk/debug/app-debug.apk
ANDROID_DEBUG_ARM64_APK ?= ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-debug.apk
ANDROID_DEBUG_ARM64_GRADLE_APK ?= ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk
# Distribution is explicit and additive: never reuse an existing output directory.
ANDROID_PREVIEW_BUILD_EVIDENCE ?=
ANDROID_PREVIEW_OUT ?=
override ANDROID_PREVIEW_OUT := $(value ANDROID_PREVIEW_OUT)
export ANDROID_PREVIEW_OUT
# Zipflinger updates existing APKs in place and can retain large holes when the
# rebuilt gomobile library changes. Keep cleanup fixed to known build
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
# Destructive gates require an explicit command-line acknowledgement on each invocation.
ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET ?= 0
ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET ?= 0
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
	go test -timeout=30m ./...
	$(MAKE) test-native-composition
	$(MAKE) test-mihomo-patch

# This host-only fixture tag must never be added to Android/AAR bind tags.
# Run the complete package, including its ordinary tests, without selection.
test-native-composition:
	$(ENV) && GOFLAGS= GOENV=off go test -tags=netpilot_native_composition -count=1 -timeout=30m ./mobile/netpilot

test-native-composition-race:
	$(ENV) && GOFLAGS= GOENV=off CGO_ENABLED=1 go test -race -tags=netpilot_native_composition -count=1 -timeout=30m ./mobile/netpilot

test-mihomo-patch:
	@test "$$(go list -m -f '{{with .Replace}}{{.Dir}}{{end}}' github.com/metacubex/mihomo)" = "$$(pwd)/third_party/mihomo" || { echo "Mihomo local patch replacement is not active" >&2; exit 1; }
	cd third_party/mihomo && go test -count=1 ./constant ./adapter/outbound ./adapter/outboundgroup
	cd third_party/mihomo && go test -count=1 ./adapter/provider
	cd third_party/mihomo && go test -count=1 ./common/queue ./common/singledo ./component/fakeip ./component/profile/cachefile
	cd third_party/mihomo && go test -count=1 ./common/transportstats ./transport/tuic/v4 ./transport/tuic/v5
	cd third_party/mihomo && go test -count=1 ./component/resource -run '^TestFetcherClose'
	cd third_party/mihomo && go test -count=1 ./rules/provider ./component/trie ./component/cidr
	cd third_party/mihomo && go test -count=1 ./component/mmdb
	cd third_party/mihomo && go test -count=1 ./dns ./component/resolver
	cd third_party/mihomo && go test -count=1 ./component/http ./component/proxydialer
	cd third_party/mihomo && go test -count=1 ./listener/sing_tun
	cd third_party/mihomo && go test -count=1 ./hub ./hub/route
	cd third_party/mihomo && go test -count=1 ./hub/executor
	cd third_party/mihomo && go test -count=1 ./tunnel/statistic
	cd third_party/mihomo && go test -count=1 ./tunnel
	go test -count=1 github.com/metacubex/sing-tun -run '^TestNetpilot(SystemAccept|TCPNat)'
	go test -count=1 github.com/metacubex/sing-tun/ping -run '^TestNetpilotEcho'
	go test -count=1 github.com/metacubex/sing-tun/internal/gtcpip/...
	cd third_party/mihomo && go test -count=1 ./component/dialer ./component/sniffer ./transport/anytls/session ./transport/trusttunnel ./transport/sudoku/obfs/httpmask
	go test -count=1 github.com/metacubex/sing-tun -run '^Test(ResolvedLinkRequests|TunDeviceDescriptorIsCloseOnExec|DaemonDNSPermit)$$'

.PHONY: test-transfer-native
test-transfer-native:
	bash scripts/verify_default_transfer_native.sh

.PHONY: test-datagram-native
test-datagram-native:
	bash scripts/verify_datagram_native.sh

test-mihomo-patch-race:
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./constant ./adapter/outbound ./adapter/outboundgroup
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./adapter/provider
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./common/queue ./common/singledo ./component/fakeip ./component/profile/cachefile
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./common/transportstats ./transport/tuic/v4 ./transport/tuic/v5
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./component/resource -run '^TestFetcherClose'
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./rules/provider ./component/trie ./component/cidr
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./component/mmdb
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./dns ./component/resolver
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./component/http ./component/proxydialer
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./listener/sing_tun
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./hub ./hub/route
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./hub/executor
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./tunnel/statistic
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./tunnel
	CGO_ENABLED=1 go test -race -count=1 github.com/metacubex/sing-tun -run '^TestNetpilot(SystemAccept|TCPNat)'
	CGO_ENABLED=1 go test -race -count=1 github.com/metacubex/sing-tun/ping -run '^TestNetpilotEcho'
	CGO_ENABLED=1 go test -race -count=1 github.com/metacubex/sing-tun/internal/gtcpip/...
	cd third_party/mihomo && CGO_ENABLED=1 go test -race -count=1 ./component/dialer ./component/sniffer ./transport/anytls/session ./transport/trusttunnel ./transport/sudoku/obfs/httpmask
	CGO_ENABLED=1 go test -race -count=1 github.com/metacubex/sing-tun -run '^Test(ResolvedLinkRequests|TunDeviceDescriptorIsCloseOnExec|DaemonDNSPermit)$$'

test-go-portability:
	scripts/check-go-portability.sh

test-race:
	CGO_ENABLED=1 go test -race -count=1 -timeout=30m ./...
	$(MAKE) test-native-composition-race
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
	$(ENV) && go test -count=1 ./internal/contractschema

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
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_architecture_boundaries.py
# The real-socket Native package includes multiple natural expiry windows.
# This is a package watchdog, not a product dial/planning
# budget: keep every case and its original business deadlines unchanged.
	$(ENV) && go test -timeout=30m ./...
	$(MAKE) test-native-composition
	$(MAKE) test-mihomo-patch
	$(MAKE) test-go-portability
	$(ENV) && go vet ./...
	$(ENV) && CGO_ENABLED=1 go test -race -count=1 -timeout=30m ./...
	$(MAKE) test-native-composition-race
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
	$(ENV) && scripts/with-android-sdk-resource-lock.sh $(MAKE) verify-local-android-inner
	find scripts -maxdepth 1 -type f -name '*.sh' -print0 | xargs -0 -r -n 1 bash -n
	@scripts/assert-verify-local-no-device-isolation.sh --complete gate

# The public gate remains one run. Wait only at its SDK boundary, holding the
# same resource lock through AAR, JVM/Kotlin and lint without releasing it.
.PHONY: verify-local-android-inner
verify-local-android-inner:
	@scripts/assert-verify-local-no-device-isolation.sh
	@echo verify_local_android_sdk_resource=acquired
	$(MAKE) android-aar-x64
	$(ENV) && cd ui/flutter/android && ./gradlew --no-daemon $(GRADLE_OFFLINE_ARG) \
		-PnetpilotAarAbi=x86_64 \
		-PnetpilotAarVariant=standard \
		:app:testDebugUnitTest :app:compileDebugAndroidTestKotlin
	$(MAKE) android-lint

build:
	mkdir -p bin
	go build -buildvcs=false -o bin/netpilot ./cmd/netpilot

# Build and package an exact App/AAR/Test candidate without an Android device.
build-preview-bundle-arm64:
	@test -n "$$ANDROID_PREVIEW_OUT" || { echo "Set ANDROID_PREVIEW_OUT to a fresh absolute directory outside the repository" >&2; exit 1; }
	$(ENV) && PYTHONDONTWRITEBYTECODE=1 scripts/with-android-sdk-resource-lock.sh \
		python3 scripts/build_preview_bundle_arm64.py --out "$$ANDROID_PREVIEW_OUT"

# Run after building and recording one exact App/AAR/Test candidate. The packager
# verifies the existing evidence; it cannot mint a new identity for stale inputs.
preview-bundle-arm64:
	@test -n "$(strip $(ANDROID_PREVIEW_BUILD_EVIDENCE))" || { echo "Set ANDROID_PREVIEW_BUILD_EVIDENCE to the candidate's existing v2 evidence" >&2; exit 1; }
	@test -n "$$ANDROID_PREVIEW_OUT" || { echo "Set ANDROID_PREVIEW_OUT to a fresh absolute directory outside the repository" >&2; exit 1; }
	$(ENV) && scripts/with-android-sdk-resource-lock.sh bash -c 'cd ui/flutter/android && ./gradlew --offline --no-daemon -PnetpilotAarAbi=arm64-v8a -PnetpilotAarVariant=standard -Ptarget-platform=android-arm64 -PnetpilotInventoryApk="$(abspath $(ANDROID_DEBUG_ARM64_APK))" :app:exportDebugRuntimeInventory'
	$(ENV) && PYTHONDONTWRITEBYTECODE=1 python3 scripts/package_preview_candidate.py \
		--repo-root "$(CURDIR)" --evidence "$(ANDROID_PREVIEW_BUILD_EVIDENCE)" \
		--gradle-inventory ui/flutter/build/app/outputs/netpilot/debug-runtime-inventory.json \
		--out "$$ANDROID_PREVIEW_OUT"

import-fixture:
	go run ./cmd/netpilot import fixtures/mihomo/basic.yaml --pretty

compile-fixture:
	go run ./cmd/netpilot compile fixtures/mihomo/basic.yaml --out /tmp/netpilot-basic.mihomo.yaml

flutter-check:
	$(ENV) && command -v flutter
	$(ENV) && cd ui/flutter && flutter doctor

desktop_version = $(shell sed -n 's/^version: //p' ui/flutter/pubspec.yaml)
desktop_ldflags = -X github.com/seanbao/netpilot/internal/desktophost.releaseVersion=$(desktop_version)

.PHONY: desktop-daemon-linux desktop-daemon-windows desktop-linux desktop-deb-linux desktop-check-windows
desktop-daemon-linux:
	GOOS=linux go build -ldflags '$(desktop_ldflags)' -o bin/desktop/linux/netpilot-desktopd ./cmd/netpilot-desktopd

desktop-daemon-windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags '-H=windowsgui $(desktop_ldflags)' -o bin/desktop/windows/netpilot-desktopd.exe ./cmd/netpilot-desktopd

desktop-check-windows: desktop-daemon-windows
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o bin/desktop/windows/desktophost.test.exe ./internal/desktophost

desktop-deb-linux:
	python3 scripts/package_desktop_linux_deb.py

desktop-linux: desktop-daemon-linux
	$(ENV) && cd ui/flutter && PATH="$$FLUTTER_HOME/bin:/usr/bin:$$PATH" flutter build linux --release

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

.PHONY: check-release-version
check-release-version:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_release.py \
		--check-arm64-after "$(ANDROID_PREVIOUS_ARM64_VERSION_CODE)"

release-signing-env:
	PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_release_signing_environment.py --verify-key

verify-release-apk:
	$(ENV) && python3 scripts/assert_android_release.py \
		--apk "$(ANDROID_RELEASE_APK)" \
		--expected-abi arm64-v8a \
		--require-compressed-native \
		--flutter-split-per-abi
	python3 scripts/verify_apk_elf_alignment.py "$(ANDROID_RELEASE_APK)"

release-apk-arm64: check-release-version release-signing-env
	$(MAKE) android-aar-arm64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=arm64-v8a \
		NETPILOT_ANDROID_AAR_VARIANT=standard \
		ORG_GRADLE_PROJECT_netpilotCompactApk=true \
		flutter build apk --release --split-per-abi --target-platform android-arm64
	$(MAKE) verify-release-apk

release-apk-full: check-release-version release-signing-env
	$(MAKE) android-aar-full-arm64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=arm64-v8a \
		NETPILOT_ANDROID_AAR_VARIANT=full \
		flutter build apk --release --split-per-abi --target-platform android-arm64
	$(ENV) && python3 scripts/assert_android_release.py \
		--apk "$(ANDROID_RELEASE_APK)" \
		--expected-abi arm64-v8a \
		--flutter-split-per-abi
	python3 scripts/verify_apk_elf_alignment.py "$(ANDROID_RELEASE_APK)"
	$(MAKE) android-aar-full-x64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=x86_64 \
		NETPILOT_ANDROID_AAR_VARIANT=full \
		flutter build apk --release --target-platform android-x64
	$(ENV) && python3 scripts/assert_android_release.py \
		--apk "$(ANDROID_RELEASE_X64_APK)" --expected-abi x86_64
	python3 scripts/verify_apk_elf_alignment.py "$(ANDROID_RELEASE_X64_APK)"

release-apk-x64: release-signing-env
	$(MAKE) android-aar-x64
	$(ENV) && cd ui/flutter && \
		NETPILOT_ANDROID_AAR_ABI=x86_64 \
		NETPILOT_ANDROID_AAR_VARIANT=standard \
		flutter build apk --release --target-platform android-x64
	$(ENV) && python3 scripts/assert_android_release.py --apk "$(ANDROID_RELEASE_X64_APK)" --expected-abi x86_64
	python3 scripts/verify_apk_elf_alignment.py "$(ANDROID_RELEASE_X64_APK)"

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

define require-android-reset-scope
	@[[ "$(origin ANDROID_SERIAL)" == "command line" && \
		"$(origin ANDROID_DESTRUCTIVE_TEST_DEVICE)" == "command line" && \
		"$$ANDROID_SERIAL" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$$ && \
		"$$ANDROID_SERIAL" == "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" ]] || { \
		echo "Pass matching ANDROID_SERIAL and ANDROID_DESTRUCTIVE_TEST_DEVICE on the Make command line for one dedicated disposable test device." >&2; \
		exit 2; \
	}
endef

android-connected-reset:
	$(require-android-reset-scope)
	$(ENV) && adb -s "$$ANDROID_SERIAL" shell pm clear app.netpilot.android
	$(ENV) && adb -s "$$ANDROID_SERIAL" shell pm clear app.netpilot.android.test

android-connected-test: android-connected-test-x64

android-connected-test-x64:
	$(require-android-reset-scope)
	$(MAKE) android-aar-x64
	rm -rf "$(ANDROID_CONNECTED_RESULTS)"
	$(ENV) && scripts/android-install-debug-test.sh \
		--serial "$$ANDROID_SERIAL" \
		--aar-abi x86_64 \
		--target-platform android-x64
	$(MAKE) verify-debug-gradle-apk-x64
	$(MAKE) android-connected-reset
	-$(ENV) && adb -s "$$ANDROID_SERIAL" shell appops set app.netpilot.android ACTIVATE_VPN allow
	mkdir -p "$(dir $(ANDROID_CONNECTED_RUN_MARKER))"
	touch "$(ANDROID_CONNECTED_RUN_MARKER)"
	$(ENV) && cd ui/flutter/android && ./gradlew \
		-PnetpilotAarAbi=x86_64 \
		-PnetpilotAarVariant=standard \
		-Ptarget-platform=android-x64 \
		connectedDebugAndroidTest
	$(MAKE) android-connected-contract
	$(ENV) && scripts/android-install-debug-test.sh \
		--serial "$$ANDROID_SERIAL" \
		--aar-abi x86_64 \
		--target-platform android-x64 \
		--reuse-built-apks
	$(ENV) && scripts/android-notification-stop-process-death-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" \
		--skip-build \
		--already-reinstalled \
		--out "$(ANDROID_NOTIFICATION_STOP_PROCESS_DEATH_EVIDENCE)"
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" \
		--skip-build \
		--out "$(ANDROID_VPN_PERMISSION_E2E_EVIDENCE)"

android-connected-test-api24-arm64:
	$(require-android-reset-scope)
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
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" \
		--skip-build \
		--already-reinstalled \
		--out "$(ANDROID_NOTIFICATION_STOP_PROCESS_DEATH_EVIDENCE)"
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" \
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
	$(require-android-reset-scope)
	$(ENV) && scripts/android-notification-stop-process-death-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE"

android-vpn-permission-e2e-x64:
	$(require-android-reset-scope)
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" \
		--expected-abi x86_64 \
		--out "$(ANDROID_VPN_PERMISSION_E2E_EVIDENCE)"

android-vpn-permission-e2e-arm64:
	$(require-android-reset-scope)
	$(ENV) && scripts/android-vpn-permission-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" \
		--expected-abi arm64-v8a \
		--require-physical \
		--out "$(ANDROID_VPN_PERMISSION_E2E_ARM64_EVIDENCE)"

android-vpn-takeover-e2e-arm64:
	$(require-android-reset-scope)
	$(ENV) && scripts/android-vpn-takeover-e2e-gate.sh \
		--serial "$$ANDROID_SERIAL" \
		--destructive-test-device "$$ANDROID_DESTRUCTIVE_TEST_DEVICE" \
		--expected-abi arm64-v8a \
		--require-physical \
		--out "$(ANDROID_VPN_TAKEOVER_E2E_ARM64_EVIDENCE)"

android-live-yaml-smoke-x64:
	$(require-android-reset-scope)
	@echo "android_live_yaml_smoke_x64=developer_only_not_physical_acceptance"
	$(ENV) && test -f "$(NETPILOT_PRIVATE_YAML)"
	$(MAKE) android-aar-x64
	$(ENV) && NETPILOT_PRIVATE_YAML="$(NETPILOT_PRIVATE_YAML)" scripts/android-install-debug-test.sh \
		--serial "$$ANDROID_SERIAL" \
		--aar-abi x86_64 \
		--target-platform android-x64
	$(MAKE) verify-debug-gradle-apk-x64
	$(ENV) && adb -s "$$ANDROID_SERIAL" shell pm clear app.netpilot.android
	$(ENV) && adb -s "$$ANDROID_SERIAL" shell pm clear app.netpilot.android.test
	$(ENV) && if [[ "$$ANDROID_SERIAL" == emulator-* ]]; then \
		adb -s "$$ANDROID_SERIAL" shell svc wifi enable; \
		adb -s "$$ANDROID_SERIAL" shell cmd wifi connect-network AndroidWifi open || true; \
		sleep 5; \
	fi
	$(ENV) && adb -s "$$ANDROID_SERIAL" shell appops set app.netpilot.android ACTIVATE_VPN allow
	mkdir -p "$(ANDROID_LIVE_YAML_X64_EVIDENCE)"
	rm -f "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/run-marker.txt" "$(ANDROID_LIVE_YAML_X64_EVIDENCE)/instrumentation.txt"
	@printf 'android_live_yaml_smoke_x64_started_at=%s\n' "$$(date -Is)" >"$(ANDROID_LIVE_YAML_X64_EVIDENCE)/run-marker.txt"
	$(ENV) && set -euo pipefail; \
		private_yaml_sha256="$$(sha256sum "$(NETPILOT_PRIVATE_YAML)" | awk '{print $$1}')"; \
		private_yaml_bytes="$$(wc -c <"$(NETPILOT_PRIVATE_YAML)" | tr -d '[:space:]')"; \
		adb -s "$$ANDROID_SERIAL" shell am instrument -w -r \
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
	@test "$(ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET)" = "1" && python3 scripts/assert_make_app_data_reset_ack.py ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET || { \
		echo "Disposable test devices only: deletes ALL NetPilot app/test data, including profiles, settings, and history. Pass ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1 explicitly to this make invocation to allow --allow-app-data-reset." >&2; \
		exit 2; \
	}
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must explicitly select one physical arm64 Android device" >&2; exit 2; }
	@test "$(ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET)" = "1" && \
		python3 scripts/assert_make_app_data_reset_ack.py ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET && \
		$(ENV) && NETPILOT_PRIVATE_YAML="$(NETPILOT_PRIVATE_YAML)" scripts/android-live-yaml-smoke-arm64.sh \
		--allow-app-data-reset \
		--serial "$$ANDROID_SERIAL" \
		--out "$(ANDROID_LIVE_YAML_ARM64_EVIDENCE)"

android-physical-arm64-runtime-suite:
	@test "$(ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET)" = "1" && python3 scripts/assert_make_app_data_reset_ack.py ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET || { \
		echo "Disposable test devices only: deletes ALL NetPilot app/test data, including profiles, settings, and history. Pass ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET=1 explicitly to this make invocation to allow --allow-app-data-reset." >&2; \
		exit 2; \
	}
	@test -n "$$ANDROID_SERIAL" || { echo "ANDROID_SERIAL must explicitly select one physical arm64 Android device" >&2; exit 2; }
	@python3 -c 'import os,re,sys; value=os.environ.get("ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH", ""); sys.exit(0 if re.fullmatch(r"/sdcard/Documents/clash/[A-Za-z0-9][A-Za-z0-9._-]{0,199}[.](?:yaml|yml)", value) else 2)' || { echo "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH must select one safe .yaml/.yml file under /sdcard/Documents/clash" >&2; exit 2; }
	@test "$(ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET)" = "1" && \
		python3 scripts/assert_make_app_data_reset_ack.py ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_ALLOW_APP_DATA_RESET && \
		$(ENV) && NETPILOT_PRIVATE_YAML="$(NETPILOT_PRIVATE_YAML)" scripts/android-physical-arm64-runtime-suite.sh \
		--allow-app-data-reset \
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
	@echo "android_live_yaml_smoke_arm64_command=ANDROID_SERIAL=<physical-serial> make android-live-yaml-smoke-arm64 ANDROID_LIVE_YAML_ARM64_ALLOW_APP_DATA_RESET=1"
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

.PHONY: android-go-toolchain
android-go-toolchain:
	$(ENV) && python3 scripts/android_go_toolchain.py --install

android-aar:
	$(ENV) && set -euo pipefail; \
		android_go_root="$$(python3 scripts/android_go_toolchain.py)"; \
		export GOROOT="$$android_go_root" GOTOOLCHAIN=local; \
		export PATH="$$GOROOT/bin:$$PATH"; \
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
			-trimpath \
			-target="$$bind_target" \
			-androidapi=23 \
			-javapkg=io.nekohasekai \
			-tags "$$bind_tags" \
			-ldflags '$(ANDROID_BIND_LDFLAGS)' \
			-o "$$tmp_aar" \
			./mobile/netpilot ./mobile/mihomo; \
		PYTHONDONTWRITEBYTECODE=1 python3 scripts/assert_android_aar_contract.py \
			--aar "$$tmp_aar" --expected-abi "$(ANDROID_AAR_ABI)"; \
		PYTHONDONTWRITEBYTECODE=1 python3 scripts/android_go_toolchain.py \
			--verify-aar "$$tmp_aar"; \
		PYTHONDONTWRITEBYTECODE=1 python3 scripts/android_native_notices.py "$$tmp_aar" --abi "$(ANDROID_AAR_ABI)"; \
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
	$(ENV) && PYTHONDONTWRITEBYTECODE=1 python3 scripts/android_go_toolchain.py \
		--verify-aar "$(ANDROID_AAR_PATH)"
	$(ENV) && PYTHONDONTWRITEBYTECODE=1 python3 scripts/android_native_notices.py \
		"$(ANDROID_AAR_PATH)" --abi "$(ANDROID_AAR_ABI)"

android-lint:
	$(MAKE) verify-android-aar ANDROID_AAR_ABI=x86_64 ANDROID_AAR_VARIANT=standard
	$(ENV) && cd ui/flutter/android && ./gradlew --no-daemon $(GRADLE_OFFLINE_ARG) \
		-PnetpilotAarAbi=x86_64 \
		-PnetpilotAarVariant=standard \
		:app:lintDebug

clean-android-artifacts:
	rm -rf ui/flutter/build ui/flutter/.dart_tool ui/flutter/android/.gradle ui/flutter/android/*.hprof
	rm -f $(ANDROID_AAR_DIR)/netpilot-*.aar $(ANDROID_AAR_DIR)/netpilot-*-sources.jar

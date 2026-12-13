package app.netpilot.android

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FullPhysicalUiJourneyKotlinSourceContractTest {
    @Test
    fun `reference API 29 is explicit and keeps the default API 35 floor`() {
        val source = journeySource()
        listOf(
            "ARG_REFERENCE_API29",
            "Build.VERSION_CODES.Q",
            "reference-device full UI journey requires exact API 29",
            "default full UI journey requires API 35 or newer",
            "Build.VERSION.SDK_INT >= 35",
            "uiAutomation.executeShellCommand(command)",
            "am start -f 0x10008000 -n",
            "The API 35+ launch path remains unchanged",
            "\"com.android.browser\"",
            "ARG_REFERENCE_API29_FILE_NAME",
            "requireReferenceApi29FileName",
            "REFERENCE_API29_FILE_NAME",
            "request nonce",
            "error-page rejection",
            "Core observation proof",
            "enterExactDocumentsUiPickerSearch",
            "openExactDocumentsUiDownloadsRoot",
            "DOCUMENTS_UI_ROOTS_LIST_RESOURCE_NAME",
            "DOCUMENTS_UI_DIRECTORY_LIST_RESOURCE_NAME",
            "DOCUMENTS_UI_ITEM_ROOT_RESOURCE_NAME",
            "DOCUMENTS_UI_ROOTS_BUTTON_LABELS",
            "DOCUMENTS_UI_DOWNLOADS_LABELS",
            "DocumentsUI exact Downloads root rejected ACTION_CLICK",
            "node.viewIdResourceName.isNullOrBlank()",
            "DOCUMENTS_UI_SEARCH_BUTTON_RESOURCE_NAME",
            "DOCUMENTS_UI_SEARCH_FIELD_RESOURCE_NAME",
            "DocumentsUI search field rejected exact filename ACTION_SET_TEXT",
            "hasAncestorResourceID(",
            "node.viewIdResourceName == \"android:id/title\"",
            "val exactSelectableRows = exact",
            ".distinct()",
            "tapExactAccessibilityNode(",
            "command = \"input tap \$x \$y\"",
            "DOCUMENTS_UI_SAFE_SEARCH_TEXT",
            "command = \"input text \$displayName\"",
            "executeUiAutomationShellCommand",
        ).forEach { token ->
            assertTrue("missing reference-device acceptance token: $token", source.contains(token))
        }
    }

    @Test
    fun `OP126 preview fails fast and scrolls the exact Config owner`() {
        val source = journeySource()
        listOf(
            "terminalErrorSemanticsID = OPERATION_ERROR_ID",
            "scrollSemanticsID = CONFIG_SCROLL_ID",
            "text.contains(\"allow-lan:\", ignoreCase = true)",
            "text.contains(\"dns:\", ignoreCase = true)",
            "findNodesByViewID(root, terminalErrorSemanticsID)",
            "findNodesByViewID(root, scrollSemanticsID)",
        ).forEach { token ->
            assertTrue("missing fail-closed OP126 preview token: $token", source.contains(token))
        }
        assertFalse(
            "OP126 acceptance requires keys outside the rendered 1200-byte preview",
            source.contains("text.contains(\"rules:\", ignoreCase = true)"),
        )
    }

    @Test
    fun `browser proof is request-bound web-content-bound and HTTPS-only`() {
        val source = journeySource()
        listOf(
            "buildBrowserSearchRequest",
            "appendQueryParameter(BAIDU_SEARCH_QUERY_PARAMETER, requestMarker)",
            "appendQueryParameter(GOOGLE_SEARCH_QUERY_PARAMETER, requestMarker)",
            "awaitBrowserWebContentRenderSuccess",
            "WEB_CONTENT_CLASS_NAME",
            "requestMarkerVisible = true",
            "requestFingerprint",
            "statusEvidence(running)",
            "\"browser_web_content_only\"",
            "AndroidRuntimeDestinationEndpointParser.parse",
            "endpoint.port == HTTPS_PORT",
            "\"observation_destination_port\"",
            "\"browser_domain\"",
        ).forEach { token ->
            assertTrue("missing browser proof token: $token", source.contains(token))
        }
        assertTrue(
            source.contains("observation.createdUnixSeconds !in") &&
                source.contains("observation.observedUnixSeconds !in") &&
                source.contains("requestStartedUnixSeconds..readAtUnixSeconds"),
        )
        assertFalse(source.contains("https://\$domain/?netpilot_ui_cycle="))
    }

    @Test
    fun `browser error pages remain recoverable but are never accepted`() {
        val source = journeySource()
        val wait = source
            .substringAfter(
                "private fun awaitBrowserWebContentRenderSuccess(",
                missingDelimiterValue = "",
            )
            .substringBefore("private fun auditedBrowserErrorMarker(")
        assertTrue("could not isolate browser render wait", wait.isNotEmpty())
        val candidate = wait
            .substringAfter(
                "val matchingWebContent = webContentTexts.mapNotNull { webContentText ->",
                missingDelimiterValue = "",
            )
            .substringBefore("if (matchingWebContent.size")
        assertTrue("could not isolate browser render candidate", candidate.isNotEmpty())
        listOf(
            "val errorMarker = auditedBrowserErrorMarker(webContentText)",
            "if (errorMarker != null)",
            "lastAuditedError = BrowserPageErrorEvidence(",
            "accessibilitySha256 = sha256Hex(webContentText)",
            "if (webContentText.contains(requestMarker))",
            "requestBoundAuditedErrorObserved = true",
            "return@mapNotNull null",
            "if (!webContentText.contains(requestMarker)) return@mapNotNull null",
            "successMarkers.firstOrNull",
            "successMarker to webContentText",
        ).forEach { token ->
            assertTrue("browser render candidate is missing: $token", candidate.contains(token))
        }
        assertFalse(
            "an audited error candidate became a terminal polling outcome",
            candidate.contains("throw AssertionError"),
        )
        val candidatePositions = listOf(
            candidate.indexOf("val errorMarker = auditedBrowserErrorMarker(webContentText)"),
            candidate.indexOf("if (errorMarker != null)"),
            candidate.indexOf("lastAuditedError = BrowserPageErrorEvidence("),
            candidate.indexOf("if (webContentText.contains(requestMarker))"),
            candidate.indexOf("requestBoundAuditedErrorObserved = true"),
            candidate.indexOf("return@mapNotNull null"),
            candidate.indexOf(
                "if (!webContentText.contains(requestMarker)) return@mapNotNull null",
            ),
            candidate.indexOf("successMarkers.firstOrNull"),
            candidate.indexOf("successMarker to webContentText"),
        )
        assertEquals(
            "browser candidates do not reject same-WebView errors before requiring the " +
                "current nonce and an allowlisted success marker",
            candidatePositions.sorted(),
            candidatePositions,
        )
        listOf(
            "var lastAuditedError: BrowserPageErrorEvidence? = null",
            "var requestBoundAuditedErrorObserved = false",
            "SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)",
            "val lastAuditedErrorSummary = lastAuditedError?.let { evidence ->",
            "lastAuditedErrorMarker=\${evidence.marker}",
            "lastAuditedErrorAccessibilitySha256=\${evidence.accessibilitySha256}",
            "default browser WebView exposed no clean request-bound audited site marker",
            "if (matchingWebContent.size > 1)",
            "default browser exposed ambiguous request-bound WebView content",
            "if (!requestBoundAuditedErrorObserved)",
            "matchingWebContent.singleOrNull()",
        ).forEach { token ->
            assertTrue("browser recovery wait is missing: $token", wait.contains(token))
        }
        assertFalse(
            "browser timeout leaks accessibility body text",
            wait.contains("lastText.take("),
        )
        assertEquals(
            "request-bound audited errors must have one current-marker assignment fence",
            1,
            Regex("requestBoundAuditedErrorObserved = true").findAll(wait).count(),
        )
        val recoveryLoopAt = wait.indexOf("while (SystemClock.elapsedRealtime() < deadline)")
        val roundErrorFenceAt = wait.indexOf("var requestBoundAuditedErrorObserved = false")
        val candidateCollectionAt = wait.indexOf(
            "val matchingWebContent = webContentTexts.mapNotNull { webContentText ->",
        )
        val ambiguityAt = wait.indexOf("if (matchingWebContent.size > 1)")
        val requestErrorFenceAt = wait.indexOf("if (!requestBoundAuditedErrorObserved)")
        val cleanSingleAt = wait.indexOf("matchingWebContent.singleOrNull()")
        val cleanReturnAt = wait.indexOf("return BrowserPageRenderEvidence(")
        assertTrue(
            "cross-WebView request-bound error and clean success conflict is not fenced",
            recoveryLoopAt >= 0 &&
                recoveryLoopAt < roundErrorFenceAt &&
                roundErrorFenceAt < candidateCollectionAt &&
                candidateCollectionAt < ambiguityAt &&
                ambiguityAt < requestErrorFenceAt &&
                requestErrorFenceAt < cleanSingleAt &&
                cleanSingleAt < cleanReturnAt,
        )
        assertEquals(
            "browser wait may fail only for unsupported domains, ambiguous clean matches, or " +
                "the final deadline",
            3,
            Regex("throw AssertionError\\(").findAll(wait).count(),
        )
        val pollAt = wait.indexOf("SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)")
        val errorSummaryAt = wait.indexOf("val lastAuditedErrorSummary")
        val deadlineFailureAt = wait.indexOf(
            "default browser WebView exposed no clean request-bound audited site marker",
        )
        assertTrue(
            "audited error evidence is not deferred until the browser recovery deadline",
            pollAt >= 0 && pollAt < errorSummaryAt && errorSummaryAt < deadlineFailureAt,
        )

        val errorMarker = source
            .substringAfter(
                "private fun auditedBrowserErrorMarker(",
                missingDelimiterValue = "",
            )
            .substringBefore("private fun normalizeBrowserAccessibilityText(")
        listOf(
            "BROWSER_ERROR_CODE_PATTERN.find(webContentText)",
            "uppercase(Locale.ROOT)",
            "if (exactErrorCode != null) return exactErrorCode",
            "BROWSER_ERROR_PAGE_MARKERS.firstOrNull",
            "normalized.contains(\"err_\")",
        ).forEach { token ->
            assertTrue("browser error classifier is missing: $token", errorMarker.contains(token))
        }
        assertTrue(source.contains("\"\"\"\\bERR_[A-Z0-9_]+\\b\"\"\""))
    }

    @Test
    fun `stale VPN denial preserves the complete stopped durable lifecycle`() {
        val source = journeySource()
        val staleCallback = source
            .substringAfter(
                "val flutterCancelledStatus = waitForStopped(host)",
                missingDelimiterValue = "",
            )
            .substringBefore("val beforeAcceptedStart = readFlutterHeartbeat(context)")
        assertTrue("could not isolate stale VPN callback acceptance", staleCallback.isNotEmpty())
        listOf(
            "flutterCancelledStatus.lifecycle.hasHostStateVersion()",
            "val flutterCancelledLifecycle = flutterCancelledStatus.lifecycle",
            "sha256Hex(flutterCancelledLifecycle.toByteArray())",
            "previous = flutterCancelledHeartbeatBeforeStale",
            "val stoppedAfterStaleFrameworkCallback = waitForStopped(host)",
            "flutterCancelledLifecycle,\n                afterLifecycle",
            "sha256Hex(afterLifecycle.toByteArray())",
            "flutterCancelledLifecycleSHA256,\n                " +
                "stoppedAfterStaleLifecycleSHA256",
            "\"stale_callback_durable_lifecycle_unchanged\" to \"true\"",
            "\"stale_callback_lifecycle_before_sha256\" to",
            "\"stale_callback_lifecycle_after_sha256\" to",
        ).forEach { token ->
            assertTrue(
                "stale VPN callback proof is missing complete lifecycle token: $token",
                staleCallback.contains(token),
            )
        }
        val stoppedBeforeCallback =
            staleCallback.indexOf("val flutterCancelledHeartbeatBeforeStale")
        val staleCallbackAwait =
            staleCallback.indexOf("awaitFrameworkVpnDialogButton(")
        val staleCallbackClick =
            staleCallback.indexOf(
                "clickFrameworkVpnDialogButton(",
                startIndex = staleCallbackAwait + 1,
            )
        val stoppedAfterCallback =
            staleCallback.indexOf("val stoppedAfterStaleFrameworkCallback")
        val completeLifecycleEquality =
            staleCallback.indexOf("flutterCancelledLifecycle,\n                afterLifecycle")
        assertTrue(
            "stale VPN callback proof is not ordered around the framework denial",
            stoppedBeforeCallback >= 0 &&
                staleCallbackAwait > stoppedBeforeCallback &&
                staleCallbackClick > staleCallbackAwait &&
                stoppedAfterCallback > staleCallbackClick &&
                completeLifecycleEquality > stoppedAfterCallback,
        )
    }

    @Test
    fun `browser resolver package visibility stays in the debug target`() {
        val debugManifest = requireNotNull(androidManifest("debug")) {
            "debug manifest is required for target-UID browser visibility"
        }
        val nonDebugManifests = listOf("main", "profile", "release", "androidTest")
            .mapNotNull { sourceSet ->
                androidManifest(sourceSet)?.let { manifest -> sourceSet to manifest }
            }
        val browserVisibilityIntent = """
            <intent>
                <action android:name="android.intent.action.VIEW" />
                <category android:name="android.intent.category.BROWSABLE" />
                <data android:scheme="https" />
            </intent>
        """.trimIndent().lineSequence().joinToString("") { line -> line.trim() }
        val debugQueries = debugManifest
            .substringAfter("<queries>", missingDelimiterValue = "")
            .substringBefore("</queries>")
            .lineSequence()
            .joinToString("") { line -> line.trim() }
        assertTrue(
            "debug target-UID browser visibility query is missing or split across intents",
            debugQueries.contains(browserVisibilityIntent),
        )
        nonDebugManifests.forEach { (sourceSet, manifest) ->
            val compactManifest =
                manifest.lineSequence().joinToString("") { line -> line.trim() }
            assertFalse(
                "$sourceSet manifest leaks the debug-only browser visibility intent",
                compactManifest.contains(browserVisibilityIntent),
            )
        }
    }

    @Test
    fun `fixture cleanup spans publication failures and failure-only cleanup`() {
        val journey = journeySource()
        val fixtureStore = androidTestSource("FullPhysicalUiFixtureDocuments.kt")
        val cleanup = androidTestSource("FullPhysicalUiJourneyCleanupInstrumentedTest.kt")
        listOf(
            "FullPhysicalUiFixtureDocuments.publish",
            "publishedDocumentForCleanup",
            "FullPhysicalUiFixtureDocuments.deleteExactAndConfirm",
            "FullPhysicalUiFixtureDocuments.registerExportCleanupObligation",
            "FullPhysicalUiFixtureDocuments.recordExportCallbackCleanupObligation",
            "FullPhysicalUiFixtureDocuments.resolveVerifiedCreatedExport",
            "FullPhysicalUiFixtureDocuments.bindExportCleanupObligation",
            "registerExportUri",
            "verifiedExport.cleanupUri",
            "FullPhysicalUiFixtureDocuments.deleteVerifiedExportAndConfirm",
            "FullPhysicalUiFixtureDocuments.completeExportCleanupObligation",
            "FullPhysicalUiFixtureDocuments.cleanupExportObligation(context)",
            "\"export_document_deleted\" to \"true\"",
            "\"callback_to_media_uri_match\" to \"true\"",
            "\"callback_uri_unavailable_after_delete\" to \"true\"",
            "\"callback_cleanup_checkpoint\" to",
            "\"callback_uri_exact_media_uri_persisted_before_name\"",
            "\"exact_callback_row_query_count\" to",
            "\"exact_callback_row_identity\" to",
            "\"exact_callback_row_generation_added\" to",
            "\"exact_callback_row_publish_state\" to",
            "\"published_non_pending\"",
            "\"exact_callback_row_verification\" to",
        ).forEach { token ->
            assertTrue("journey cleanup is missing: $token", journey.contains(token))
        }
        val obligationRegistered =
            journey.indexOf("FullPhysicalUiFixtureDocuments.registerExportCleanupObligation")
        val pickerSaved = journey.indexOf("saveSystemPickerExport(")
        val exportResolved =
            journey.indexOf("FullPhysicalUiFixtureDocuments.resolveVerifiedCreatedExport")
        val callbackCheckpointed =
            journey.indexOf(
                "FullPhysicalUiFixtureDocuments.recordExportCallbackCleanupObligation",
            )
        val actualNameRead =
            journey.indexOf("FullPhysicalUiFixtureDocuments.documentDisplayName")
        val obligationBound =
            journey.indexOf("FullPhysicalUiFixtureDocuments.bindExportCleanupObligation")
        assertTrue(
            "the export cleanup obligation is not persisted before the picker Save action",
            obligationRegistered >= 0 && pickerSaved > obligationRegistered,
        )
        assertTrue(
            "the exact callback cleanup checkpoint is not persisted before actual-name read and " +
                "final row verification",
            callbackCheckpointed >= 0 &&
                actualNameRead > callbackCheckpointed &&
                exportResolved > actualNameRead,
        )
        assertTrue(
            "the export cleanup obligation is not bound after the exact MediaStore row is verified",
            exportResolved >= 0 && obligationBound > exportResolved,
        )
        listOf(
            "deleted == 1",
            "remainingGateDocumentCount(context) == 0",
            "cleanupGateDocuments",
            "cleanupTrackedExportDocuments",
            "remainingTrackedExportDocumentCount",
            "registerExportCleanupObligation",
            "recordExportCallbackCleanupObligation",
            "bindExportCleanupObligation",
            "cleanupExportObligation",
            "remainingExportCleanupObligationCount",
            "MediaStore.getVersion(",
            "MediaStore.getGeneration(",
            "MediaStore.getMediaUri(context, callbackUri)",
            "MediaStore.MediaColumns.GENERATION_ADDED",
            "MediaStore.MediaColumns.IS_PENDING",
            "MediaStore.MediaColumns.VOLUME_NAME",
            "rawCandidates.size == 1",
            "verifiedCandidates.size == rawCandidates.size",
            "awaitExactCallbackMediaStoreRow",
            "queryExactCallbackMediaStoreRow",
            "snapshot.identity == first.identity",
            "EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS",
            "EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS",
            "EXPORT_CLEANUP_BINDING_BOUND_ALREADY_ABSENT",
            "EXPORT_ATTEMPT_STATE_ACTIVE",
            "EXPORT_ATTEMPT_STATE_COMPLETED",
            "exportAttemptState(context) == EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED",
            "permits exactly one diagnostics export attempt",
            "exactMediaStoreRowUnavailable",
            "awaitCallbackUriInaccessibleAfterDelete",
            "refusing name-based discovery or deletion",
            "EXPORT_OBLIGATION_MEDIASTORE_VOLUME",
            "EXPORT_OBLIGATION_MEDIASTORE_ROW_ID",
            "EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED",
            "callbackUri.scheme == \"content\"",
            "mediaStoreUri.scheme == \"content\"",
        ).forEach { token ->
            assertTrue("fixture store is missing: $token", fixtureStore.contains(token))
        }
        listOf(
            "FullPhysicalUiFixtureDocuments.cleanupGateDocuments",
            "FullPhysicalUiFixtureDocuments.cleanupExportObligation",
            "FullPhysicalUiFixtureDocuments.cleanupTrackedExportDocuments",
            "FullPhysicalUiFixtureDocuments.remainingExportCleanupObligationCount",
            "runtimeRequiresStop",
            "NETPILOT_FULL_UI_CLEANUP_VERIFICATION=passed",
            "instrumentation.sendStatus(",
            "const val CLEANUP_STATUS_CODE = 2",
            "putString(CLEANUP_RESULT_KEY, \"passed\")",
            "putString(CLEANUP_LIFECYCLE_KEY, \"STOPPED\")",
            "CLEANUP_FIXTURE_COUNT_KEY",
            "CLEANUP_EXPORT_COUNT_KEY",
            "\"netpilot_full_ui_cleanup_verification\"",
            "\"netpilot_full_ui_cleanup_lifecycle\"",
            "\"netpilot_full_ui_cleanup_fixture_count\"",
            "\"netpilot_full_ui_cleanup_export_count\"",
            "\"netpilot_full_ui_cleanup_export_obligation_count\"",
            "\"netpilot_full_ui_cleanup_export_attempt_state_before\"",
            "\"netpilot_full_ui_cleanup_export_attempt_state_after\"",
            "\"netpilot_full_ui_cleanup_export_binding_state\"",
            "\"netpilot_full_ui_cleanup_export_media_delta_count\"",
            "\"netpilot_full_ui_cleanup_export_media_verified_count\"",
            "\"netpilot_full_ui_cleanup_export_media_deleted_count\"",
            "\"netpilot_full_ui_cleanup_callback_to_media_uri_match\"",
            "\"netpilot_full_ui_cleanup_callback_uri_unavailable_after_delete\"",
            "\"netpilot_full_ui_cleanup_preexisting_document_deleted_count\"",
        ).forEach { token ->
            assertTrue("failure cleanup is missing: $token", cleanup.contains(token))
        }
    }

    @Test
    fun `OEM picker and Flutter actions wait for readiness and stay fail-closed`() {
        val source = journeySource()
        val fixtureStore = androidTestSource("FullPhysicalUiFixtureDocuments.kt")
        val debugManifest = requireNotNull(androidManifest("debug")) {
            "debug manifest is required for target-UID picker visibility"
        }
        val nonDebugManifests = listOf("main", "profile", "release", "androidTest")
            .mapNotNull { sourceSet ->
                androidManifest(sourceSet)?.let { manifest -> sourceSet to manifest }
            }
        listOf(
            "awaitAuditedSystemPickerRoot",
            "requireAuditedDefaultSystemPickerResolver",
            "requireAuditedAccessibilitySystemPicker",
            "SUPPORTED_SYSTEM_PICKER_PACKAGES",
            "SUPPORTED_SYSTEM_PICKER_ACTIVITIES",
            "\"com.android.documentsui\"",
            "\"com.google.android.documentsui\"",
            "\"com.coloros.filemanager\"",
            "\"com.oplus.filemanager.picker.PickerActivity\"",
            "resolveActivity(",
            "operationIntent = pickerIntent",
            "instrumentation.targetContext.packageManager",
            "queryIntentActivities(",
            "Intent(operationIntent).setPackage(packageName)",
            "PackageManager.MATCH_DEFAULT_ONLY",
            "canonicalActivityName",
            "activityInfo.applicationInfo.enabled",
            "activityInfo.exported",
            "rejectedHandlers.isEmpty()",
            "\"system_picker_package\"",
            "val container = identified.singleOrNull()",
            "val actions = clickableSelfOrDescendants(container)",
            "uniqueClickableActionOrNull",
            "if (actions.size > 1)",
            "return actions.singleOrNull()",
            "SystemClock.sleep(POLL_INTERVAL_MS)",
            "includeRoot = true",
        ).forEach { token ->
            assertTrue("missing picker/action token: $token", source.contains(token))
        }
        assertFalse(
            "a temporarily disabled Flutter action still fails before its wait budget expires",
            source.contains("if (actions.size != 1)"),
        )
        assertFalse(
            "OEM delegated picker still requires resolver/root package equality",
            source.contains("accessibility root diverged from the audited default"),
        )
        assertFalse(
            "picker usability still relies on guessed component metadata",
            source.contains("getActivityInfo("),
        )
        val pickerVisibilityTokens = listOf(
            "<package android:name=\"com.android.documentsui\" />",
            "<package android:name=\"com.google.android.documentsui\" />",
            "<package android:name=\"com.coloros.filemanager\" />",
            "<action android:name=\"android.intent.action.OPEN_DOCUMENT\" />",
            "<action android:name=\"android.intent.action.CREATE_DOCUMENT\" />",
        )
        pickerVisibilityTokens.forEach { token ->
            assertTrue(
                "debug target-UID picker visibility is missing: $token",
                debugManifest.contains(token),
            )
            nonDebugManifests.forEach { (sourceSet, manifest) ->
                assertFalse(
                    "$sourceSet manifest leaks debug-only picker visibility: $token",
                    manifest.contains(token),
                )
            }
        }
        assertTrue(
            "physical UI fixture is not published in the picker initial Downloads root",
            fixtureStore.contains(
                "private val relativePath = \"\${Environment.DIRECTORY_DOWNLOADS}/\"",
            ),
        )
    }

    @Test
    fun `ColorOS picker guards exact search results with or without category tabs`() {
        val source = journeySource()
        val fixtureStore = androidTestSource("FullPhysicalUiFixtureDocuments.kt")
        listOf(
            "if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE)",
            "require(displayName.length <= COLOROS_SEARCH_MAX_TEXT_LENGTH)",
            "COLOROS_SEARCH_MAX_TEXT_LENGTH = 50",
            "enterExactColorOsPickerSearch(",
            "awaitColorOsSearchResultPage(uiAutomation, displayName)",
            "COLOROS_SEARCH_ALL_FILES_TAB_CONTENT_DESCRIPTION = \"全部\"",
            "COLOROS_SEARCH_ARCHIVE_TAB_CONTENT_DESCRIPTION = \"压缩包\"",
            "allFilesTabs.size > 1 || archiveTabs.size > 1",
            "if (allFilesTab.isSelected)",
            "archiveTab.isSelected",
            "allFilesTab.isEnabled",
            "allFilesTab.isClickable",
            "allFilesTab.performAction(AccessibilityNodeInfo.ACTION_CLICK)",
            "selectionRequested = true",
            "isColorOsSearchResultPageReady(current, displayName)",
            "return allFilesTab.isSelected && !archiveTab.isSelected",
            "archiveTab?.isSelected != true && hasUniqueColorOsSearchResult(root, displayName)",
            "if (field?.text?.toString() != displayName) return false",
            "isExactColorOsResultTitle(it, displayName) && it.isVisibleToUser",
            "val title = titles.singleOrNull() ?: return false",
            "return clickableSelfOrAncestor(title) != null",
            "awaitExactColorOsSearchText(",
            "\"com.coloros.filemanager:id/action_search\"",
            "COLOROS_SEARCH_BUTTON_CONTENT_DESCRIPTION = \"搜索\"",
            "\"com.coloros.filemanager:id/search_src_text\"",
            "COLOROS_SEARCH_FIELD_CLASS_NAME = \"android.widget.EditText\"",
            "COLOROS_SEARCH_FIELD_HINT = \"搜索文件\"",
            "searchButtons.size > 1",
            "searchButton.isEnabled",
            "searchButton.isClickable",
            "searchFields.size > 1",
            "searchField.isEnabled && searchField.isFocusable",
            "AccessibilityNodeInfo.ACTION_SET_TEXT",
            "ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE",
            "searchField.performAction(",
            "lastText == displayName",
            "scrollOne(current, AccessibilityNodeInfo.ACTION_SCROLL_FORWARD)",
            "awaitSystemPickerReturnToNetPilot(",
        ).forEach { token ->
            assertTrue("missing ColorOS exact-search contract token: $token", source.contains(token))
        }
        assertFalse(
            "ColorOS picker search bypasses the rendered picker with the fixture URI",
            source.contains("putExtra(Intent.EXTRA_STREAM, publishedDocument"),
        )
        assertTrue(
            "private filename must retain at least an 80-bit random token under ColorOS max text",
            fixtureStore.contains("replace(\"-\", \"\").take(20)"),
        )
        assertTrue(
            "private filename must retain the complete YAML suffix",
            fixtureStore.contains("}.yaml\""),
        )
        val searchMethod = source
            .substringAfter(
                "private fun enterExactColorOsPickerSearch(",
                missingDelimiterValue = "",
            )
            .substringBefore("private fun awaitColorOsSearchResultPage(")
        assertTrue("could not isolate ColorOS exact-search method", searchMethod.isNotEmpty())
        val setTextAt = searchMethod.indexOf("searchField.performAction(")
        val awaitExactTextAt = searchMethod.indexOf("awaitExactColorOsSearchText(")
        val resultReadyAt = searchMethod.indexOf("awaitColorOsSearchResultPage(uiAutomation, displayName)")
        val returnAt = searchMethod.indexOf("return", startIndex = resultReadyAt)
        assertTrue(
            "ColorOS search ordering must be ACTION_SET_TEXT < exact text readback < " +
                "wait for guarded result page < return",
            setTextAt >= 0 &&
                setTextAt < awaitExactTextAt &&
                awaitExactTextAt < resultReadyAt &&
                resultReadyAt < returnAt,
        )
        val resultSelectionMethod = source
            .substringAfter(
                "private fun selectExactSystemPickerFile(",
                missingDelimiterValue = "",
            )
            .substringBefore("private fun isExactColorOsResultTitle(")
        assertTrue(
            "could not isolate ColorOS guarded result-selection method",
            resultSelectionMethod.isNotEmpty(),
        )
        val resultGuardAt = resultSelectionMethod.indexOf("!isColorOsSearchResultPageReady(current, displayName)")
        val waitForReadyAt = resultSelectionMethod.indexOf("awaitColorOsSearchResultPage(uiAutomation, displayName)")
        val skipUnreadyPageAt = resultSelectionMethod.indexOf("continue", startIndex = waitForReadyAt)
        val exactCandidateScanAt =
            resultSelectionMethod.indexOf("val exact = currentNodes.filter")
        assertTrue(
            "ColorOS result loop must wait for the guarded result page before scanning the next snapshot",
            resultGuardAt >= 0 &&
                resultGuardAt < waitForReadyAt &&
                waitForReadyAt < skipUnreadyPageAt &&
                skipUnreadyPageAt < exactCandidateScanAt,
        )
    }

    @Test
    fun `ColorOS browses Downloads and selects the exact published filename`() {
        val source = journeySource()
        val browse = source.substringAfter("private fun openColorOsDownloadsIfAvailable(")
            .substringBefore("private fun isExactColorOsResultTitle(")
        listOf(
            "root.packageName?.toString() == pkg",
            "it.isVisibleToUser",
            "popup_list_window_item_title",
            "menu.size == 2",
            "setOf(\"最近\", \"文件\")",
            "substringBefore(',')?.trim() == \"全部文件\"",
            "exactStorage.single()",
            "item_title",
            "setOf(\"Download\", \"下载\")",
            "folders.size <= 1",
            "node.viewIdResourceName in folderIds",
            "ancestorWithResourceID(node, container)",
            "isExactColorOsResultTitle(it, displayName)",
            "scanLimit && hasUniqueColorOsSearchControl(visible)",
            "scrollColorOsFileList(uiAutomation, root)",
            "if (root.packageName?.toString() != COLOROS_SYSTEM_PICKER_PACKAGE) return",
            "it.isVisibleToUser && it.isEnabled && it.isScrollable",
            "bounds.intersect(Rect().also(root::getBoundsInScreen))",
            "val x = bounds.centerX()",
        ).forEach { assertTrue("missing exact ColorOS browse guard: $it", browse.contains(it)) }
        assertTrue(source.contains("!browsingDownloads && !isColorOsSearchResultPageReady"))
        assertTrue(source.contains("scrollColorOsFileList(uiAutomation, current)"))
        assertFalse("Do not log other file titles", source.contains("lastColorOsTitleCandidates"))
        val publication = androidTestSource("FullPhysicalUiFixtureDocuments.kt")
            .substringAfter("fun publish(").substringBefore("fun deleteExactAndConfirm(")
        listOf(
            "query(uri, columns, null, null, null)", "row.count == 1 && row.moveToFirst()",
            "row.getString(2) == relativePath", "row.getInt(3) == 0",
            "check(it == displayName)", "displayName = actualName",
        ).forEach { assertTrue("missing exact fixture publication check: $it", publication.contains(it)) }
        listOf(
            "expectedSourceName = fixtureDisplayName",
            "expectedContentSHA256 = expectedFixtureSHA256",
            "expectedContentBytes = expectedFixtureBytes",
        ).forEach { guard ->
            assertEquals("Verify both picker callbacks: $guard", 2, source.split(guard).size - 1)
        }
    }

    @Test
    fun `exact callback publication and process-death cleanup remain fail closed`() {
        val fixtureStore = androidTestSource("FullPhysicalUiFixtureDocuments.kt")
        val publication = fixtureStore
            .substringAfter(
                "private fun awaitExactCallbackMediaStoreRow(",
                missingDelimiterValue = "",
            )
            .substringBefore("private fun queryExactCallbackMediaStoreRow(")
        assertTrue("could not isolate exact callback publication loop", publication.isNotEmpty())
        listOf(
            "do {",
            "queryCount += 1",
            "queryExactCallbackMediaStoreRow(context, mediaStoreUri)",
            "onFirstVisibleRow(snapshot)",
            "snapshot.identity == first.identity",
            "snapshot.generationAdded == first.generationAdded",
            "snapshot.isPending == 0",
            "SystemClock.sleep(EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS)",
            "} while (SystemClock.elapsedRealtime() < deadline)",
            "did not become published and non-pending",
        ).forEach { token ->
            assertTrue(
                "missing bounded exact callback publication token: $token",
                publication.contains(token),
            )
        }
        assertTrue(
            "reference API 29 exact callback mapping must preserve the scanner row ID on the " +
                "legacy external volume alias",
            fixtureStore.contains("MediaStore.Files.getContentUri(MediaStore.VOLUME_EXTERNAL)") &&
                fixtureStore.contains("ContentUris.parseId(scannedMediaStoreUri)"),
        )
        assertFalse(
            "exact callback publication incorrectly enumerates a target-UID MediaStore collection",
            fixtureStore.contains("awaitUniqueNewExportMediaStoreUri") ||
                fixtureStore.contains("awaitUniqueUnboundExportMediaStoreUri"),
        )

        val cleanup = fixtureStore
            .substringAfter(
                "fun cleanupExportObligation(",
                missingDelimiterValue = "",
            )
            .substringBefore("fun remainingExportCleanupObligationCount(")
        val deleteAt = cleanup.indexOf("deleteIfPresentAndConfirm(context, uri)")
        val exactAbsentAt =
            cleanup.indexOf("check(exactMediaStoreRowUnavailable(context, uri))")
        val callbackAbsentAt =
            cleanup.indexOf(
                "awaitCallbackUriInaccessibleAfterDelete(context, boundCallbackUri)",
                startIndex = exactAbsentAt,
            )
        val clearAt =
            cleanup.lastIndexOf("completeAndClearExportCleanupObligation(context)")
        assertTrue(
            "export cleanup must prove exact query/read absence before accepting callback " +
                "inaccessibility and clearing its obligation",
            deleteAt >= 0 &&
                exactAbsentAt > deleteAt &&
                callbackAbsentAt > exactAbsentAt &&
                clearAt > callbackAbsentAt,
        )
        assertTrue(cleanup.contains("check(rawCandidates.size == 1)"))
        assertFalse(cleanup.contains("check(rawCandidates.size <= 1)"))
        assertFalse(cleanup.contains("MediaStore.getMediaUri(context, callbackUri)"))
        assertTrue(cleanup.contains("refusing name-based discovery or deletion"))
        val completion = fixtureStore
            .substringAfter(
                "fun completeExportCleanupObligation(",
                missingDelimiterValue = "",
            )
            .substringBefore("fun cleanupExportObligation(")
        listOf(
            "requireExportCleanupObligation(context)",
            "requireNotNull(obligation.mediaStoreUri)",
            "exactMediaStoreRowUnavailable(context, exactMediaUri)",
            "awaitCallbackUriInaccessibleAfterDelete(context, callbackUri)",
            "completeAndClearExportCleanupObligation(context)",
        ).forEach { token ->
            assertTrue("missing terminal export receipt guard: $token", completion.contains(token))
        }

        val exactUnavailable = fixtureStore
            .substringAfter(
                "fun exactMediaStoreRowUnavailable(",
                missingDelimiterValue = "",
            )
            .substringBefore("private fun callbackUriInaccessibleAfterDelete(")
        assertTrue(
            "exact row absence must distinguish query and stream FileNotFound",
            exactUnavailable.windowed("catch (_: FileNotFoundException)".length)
                .count { it == "catch (_: FileNotFoundException)" } == 2,
        )
        assertFalse(
            "exact row SecurityException must remain fail closed",
            exactUnavailable.contains("catch (_: SecurityException)"),
        )
        assertTrue(exactUnavailable.contains("return !queryable && !readable"))

        val callbackUnavailable = fixtureStore
            .substringAfter(
                "private fun callbackUriInaccessibleAfterDelete(",
                missingDelimiterValue = "",
            )
            .substringBefore("fun documentDisplayName(")
        assertTrue(
            "callback inaccessibility must independently probe query and stream",
            callbackUnavailable.windowed("catch (_: FileNotFoundException)".length)
                .count { it == "catch (_: FileNotFoundException)" } == 2 &&
                callbackUnavailable.windowed("catch (_: SecurityException)".length)
                    .count { it == "catch (_: SecurityException)" } == 2 &&
                callbackUnavailable.contains("return !queryable && !readable"),
        )
    }

    @Test
    fun `host failure cleanup preserves target URI grant until lease recovery`() {
        val gate = File(
            androidRoot(),
            "../../../scripts/android-physical-arm64-full-ui-journey.sh",
        ).canonicalFile.readText()
        val failureCleanup = gate
            .substringAfter("run_failure_cleanup_stop() {", missingDelimiterValue = "")
            .substringBefore("run_final_cleanup_verification() {")
        assertTrue("could not isolate host failure cleanup", failureCleanup.isNotEmpty())
        val stopTestAt =
            failureCleanup.indexOf("adb_shell am force-stop \"\$TEST_PACKAGE_NAME\"")
        val cleanupAt =
            failureCleanup.indexOf("\"\$TEST_PACKAGE_NAME/\$RUNNER\"")
        val stopTargetAt =
            failureCleanup.indexOf("adb_shell am force-stop \"\$PACKAGE_NAME\"")
        assertTrue(
            "host failure cleanup revoked the target URI grant before lease recovery",
            stopTestAt >= 0 && stopTestAt < cleanupAt && cleanupAt < stopTargetAt,
        )
    }

    private fun journeySource(): String =
        androidTestSource("FullPhysicalFlutterUiJourneyInstrumentedTest.kt")

    private fun androidTestSource(fileName: String): String {
        val androidRoot = androidRoot()
        return File(
            androidRoot,
            "app/src/androidTest/kotlin/app/netpilot/android/$fileName",
        ).readText()
    }

    private fun androidManifest(sourceSet: String): String? =
        File(androidRoot(), "app/src/$sourceSet/AndroidManifest.xml")
            .takeIf(File::isFile)
            ?.readText()

    private fun androidRoot(): File =
        generateSequence(
            File(requireNotNull(System.getProperty("user.dir"))).absoluteFile,
        ) { current -> current.parentFile }
            .take(8)
            .firstOrNull { candidate ->
                File(candidate, "app/src/androidTest/kotlin/app/netpilot/android").isDirectory
            }
            ?: error("could not locate Android Gradle root from ${System.getProperty("user.dir")}")
}

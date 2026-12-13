package app.netpilot.android

import app.netpilot.contract.v1.*
import com.google.protobuf.CodedInputStream
import com.google.protobuf.WireFormat

/** Inert diagnostic history only. No cache read or restore grants execution authority. */
internal object AndroidEnhancementTargetCacheValidation {
    private val hash = Regex("sha256:[0-9a-f]{64}")
    private val recordID = Regex("egr1:[0-9a-f]{32}")
    private val snapshotID = Regex("recps1_[A-Za-z0-9_-]{32}")
    private val cursor = Regex("recpc1_[A-Za-z0-9_-]{32}")
    private const val maximumTime = 8_640_000_000_000_000L
    private const val maximumWireBytes = 60 * 1024
    private val mutationOperations = setOf(
        Operation.OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
        Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE,
    )

    private fun check(condition: Boolean, field: String) {
        if (!condition) throw AndroidControlV1ProviderDataException(
            "enhancement_target_cache.$field",
            "diagnostic cache identity, exact revision or pagination is invalid",
        )
    }

    private fun text(value: String): Boolean = value.isNotBlank() &&
        value == value.trim() && value.toByteArray(Charsets.UTF_8).size <= 256 &&
        value.none(Char::isISOControl)

    private fun target(value: RuntimeTargetIdentity) {
        // Core additionally verifies canonical IP/IDNA spelling. This layer
        // forwards the exact identity and must never normalize its CAS scope.
        check(value.kind in setOf("domain", "ipv4", "ipv6") && text(value.value) &&
            value.value.length <= 253 && value.port in 1..65535 &&
            value.protocol in setOf("tcp", "udp") &&
            value.family in setOf("any", "ipv4", "ipv6"), "target")
    }

    private fun time(value: Long): Boolean = value in 0..maximumTime

    // Numeric-only parsing: validation performs no DNS, socket or wall-clock
    // read. Mapped IPv6 compares as the same literal IPv4, as Core does.
    private fun literalAddress(value: String): List<Int>? {
        fun ipv4(v: String): List<Int>? {
            val parts = v.split('.')
            if (parts.size != 4) return null
            return parts.map { part ->
                if (part.isEmpty() || part.length > 3 || part.any { it !in '0'..'9' } ||
                    part.length > 1 && part.startsWith('0')) return null
                part.toIntOrNull()?.takeIf { it in 0..255 } ?: return null
            }
        }
        if (':' !in value) return ipv4(value)
        if (value.isEmpty() || value.any { it !in "0123456789abcdefABCDEF:." }) return null
        var v = value
        if ('.' in v) {
            val tail = ipv4(v.substringAfterLast(':')) ?: return null
            v = v.substringBeforeLast(':') + ":" + ((tail[0] shl 8) + tail[1]).toString(16) +
                ":" + ((tail[2] shl 8) + tail[3]).toString(16)
        }
        val compression = v.indexOf("::")
        if (compression != v.lastIndexOf("::")) return null
        fun words(part: String): List<Int>? {
            if (part.isEmpty()) return emptyList()
            return part.split(':').map {
                if (it.isEmpty() || it.length > 4) return null
                it.toIntOrNull(16)?.takeIf { word -> word in 0..65535 } ?: return null
            }
        }
        val left = words(if (compression < 0) v else v.substring(0, compression)) ?: return null
        val right = if (compression < 0) emptyList() else words(v.substring(compression + 2)) ?: return null
        val count = left.size + right.size
        if (if (compression < 0) count != 8 else count >= 8) return null
        val all = left + List(8 - count) { 0 } + right
        val bytes = all.flatMap { listOf(it shr 8, it and 255) }
        return if (bytes.take(10).all { it == 0 } && bytes[10] == 255 && bytes[11] == 255)
            bytes.takeLast(4) else bytes
    }

    private fun publicAddress(bytes: List<Int>): Boolean = if (bytes.size == 4) {
        bytes[0] != 0 && bytes[0] < 224 && bytes[0] != 127 && bytes[0] != 10 &&
            !(bytes[0] == 172 && bytes[1] in 16..31) && !(bytes[0] == 192 && bytes[1] == 168) &&
            !(bytes[0] == 169 && bytes[1] == 254)
    } else {
        bytes.size == 16 && bytes.any { it != 0 } && !(bytes.take(15).all { it == 0 } && bytes[15] == 1) &&
            bytes[0] != 255 && (bytes[0] and 254) != 252 && !(bytes[0] == 254 && (bytes[1] and 192) == 128)
    }

    // Preserve netip's canonical spelling and address family, including an
    // IPv4-mapped IPv6 peer. This formats parsed bytes only; it never resolves.
    private fun datagramCanonicalAddress(value: String, bytes: List<Int>): String {
        if (bytes.size == 4) {
            val ipv4 = bytes.joinToString(".")
            return if (':' in value) "::ffff:$ipv4" else ipv4
        }
        val words = bytes.chunked(2).map { (it[0] shl 8) + it[1] }
        var bestStart = -1
        var bestCount = 0
        var index = 0
        while (index < words.size) {
            if (words[index] != 0) {
                index++
                continue
            }
            val start = index
            while (index < words.size && words[index] == 0) index++
            val count = index - start
            if (count >= 2 && count > bestCount) {
                bestStart = start
                bestCount = count
            }
        }
        if (bestStart < 0) return words.joinToString(":") { it.toString(16) }
        val left = words.take(bestStart).joinToString(":") { it.toString(16) }
        val right = words.drop(bestStart + bestCount).joinToString(":") { it.toString(16) }
        return "$left::$right"
    }

    // Match Core's nonprivate global-unicast predicate, not a routability or
    // reachability assertion. The existing setup-prior predicate is unchanged.
    private fun datagramPublicAddress(bytes: List<Int>): Boolean = if (bytes.size == 4) {
        bytes.any { it != 0 } && bytes.any { it != 255 } && bytes[0] != 127 &&
            bytes[0] !in 224..239 && bytes[0] != 10 &&
            !(bytes[0] == 172 && bytes[1] in 16..31) && !(bytes[0] == 192 && bytes[1] == 168) &&
            !(bytes[0] == 169 && bytes[1] == 254)
    } else publicAddress(bytes)

    /** Detached scoped UDP history. */
    private fun datagramAttempts(entry: RuntimeEnhancementTargetCacheEntry, capturedAt: Long) {
        check(entry.datagramAttemptsCount <= 16 && entry.datagramAttemptLimit in setOf(0, 16) &&
            (entry.datagramAttemptsCount == 0 || entry.datagramAttemptLimit == 16) &&
            (!entry.datagramAttemptsTruncated || entry.datagramAttemptLimit == 16 && entry.target.protocol == "udp"),
            "datagram_attempts.bound")
        if (entry.datagramAttemptsCount == 0) return
        check(entry.target.protocol == "udp" &&
            entry.setupPriorsCount == 0 && entry.responseStartPriorsCount == 0 &&
            entry.datagramAttemptsList.map { it.attemptId }.distinct().size == entry.datagramAttemptsCount,
            "datagram_attempts.protocol")
        entry.datagramAttemptsList.forEach { attempt ->
            val paths = entry.pathsList.filter { it.candidateIdentity == attempt.candidateIdentity }
            val setupFailed = attempt.stage == "adapter_error"
            val timedOut = attempt.stage == "quic_initial_timeout"
            val quicVersion = attempt.quicInitialState in setOf("quic_v1_initial", "quic_v2_initial")
            val attemptCount = attempt.quicInitialAttemptCount
            check(attempt.identityKind == "scoped_branch" && text(attempt.attemptId) && text(attempt.candidateIdentity) &&
                (setupFailed || timedOut || attempt.stage == "matched_bidirectional") &&
                paths.any { it.level == if (setupFailed || timedOut) "dial" else "bidirectional" } &&
                paths.all { it.identityKind == "scoped_branch" && it.path == paths.first().path },
                "datagram_attempts.candidate")
            check(attemptCount in 0..3 && (!attempt.quicInitialFallbackUsed || quicVersion && attemptCount >= 2),
                "datagram_attempts.fallback")
            if (setupFailed) {
                check(attempt.peerIp.isEmpty() && attempt.peerPort == 0 && attempt.sentBytes == 0L &&
                    attempt.receivedBytes == 0L && attempt.firstReplyElapsedMs == 0 && attempt.quicInitialState.isEmpty() &&
                    attemptCount == 0 && attempt.adapterChainCount == 0, "datagram_attempts.setup")
            } else {
                val peer = if (attempt.peerIp.length in 1..64) literalAddress(attempt.peerIp) else null
                check(peer != null && datagramPublicAddress(peer) &&
                    datagramCanonicalAddress(attempt.peerIp, peer) == attempt.peerIp &&
                    attempt.peerPort == entry.target.port && attempt.peerPort in 1..65535 &&
                    (entry.target.kind == "domain" || entry.target.value == attempt.peerIp &&
                        (entry.target.kind == "ipv6") == (':' in attempt.peerIp)) &&
                    (entry.target.family == "any" || (entry.target.family == "ipv6") == (':' in attempt.peerIp)),
                    "datagram_attempts.peer")
                // Any nonzero Long bit pattern is positive in protobuf uint64.
                check(attempt.sentBytes != 0L, "datagram_attempts.bytes")
                if (timedOut) {
                    check(quicVersion && attemptCount in 1..2 && attempt.receivedBytes == 0L &&
                        attempt.firstReplyElapsedMs == 0, "datagram_attempts.timeout")
                } else {
                    check(attempt.receivedBytes != 0L && attempt.firstReplyElapsedMs in 0..120000 &&
                        (quicVersion || attempt.quicInitialState in setOf("", "non_quic")), "datagram_attempts.reply")
                }
                check(attempt.adapterChainCount in 1..8 && attempt.adapterChainList.all(::text),
                    "datagram_attempts.chain")
            }
            check(time(attempt.startedAtUnixMs) && attempt.startedAtUnixMs > 0 &&
                time(attempt.observedAtUnixMs) && attempt.observedAtUnixMs in attempt.startedAtUnixMs..capturedAt &&
                time(attempt.validUntilUnixMs) && attempt.validUntilUnixMs > capturedAt &&
                attempt.validUntilUnixMs <= entry.validUntilUnixMs,
                "datagram_attempts.interval")
        }
    }

    private fun setupPriors(entry: RuntimeEnhancementTargetCacheEntry, capturedAt: Long) {
        check(entry.setupPriorsCount <= 8 && entry.setupPriorsList.map { it.candidateIdentity }.distinct().size == entry.setupPriorsCount,
            "setup_priors.bound")
        entry.setupPriorsList.forEach { prior ->
            val paths = entry.pathsList.filter { it.candidateIdentity == prior.candidateIdentity }
            check(prior.identityKind == "scoped_branch" && text(prior.candidateIdentity) && paths.isNotEmpty() &&
                paths.all { it.identityKind == "scoped_branch" && it.path.type != "direct" && it.path == paths.first().path } && entry.target.protocol == "tcp" &&
                prior.protocol in setOf("socks5_connect", "http_connect"), "setup_priors.candidate")
            val address = prior.requestedAddress
            val endpoint = AndroidRuntimeDestinationEndpointParser.parse(address)
            check(address.isNotBlank() && address == address.trim() && address.toByteArray(Charsets.UTF_8).size <= 320 &&
                address.none { it.isISOControl() || it.isWhitespace() || it in "@\\%" } && endpoint != null &&
                endpoint.port == entry.target.port, "setup_priors.address")
            val ip = literalAddress(endpoint!!.host)
            check((if (ip != null) publicAddress(ip) else true) &&
                (if (entry.target.kind == "domain") ip != null || endpoint.host.removeSuffix(".").equals(entry.target.value, ignoreCase = true)
                else ip != null && ip == literalAddress(entry.target.value)), "setup_priors.target")
            check(prior.sampleCount in 1..16 && prior.waitingP50Ms in 1..120000 &&
                time(prior.firstObservedUnixMs) && prior.firstObservedUnixMs > 0 &&
                time(prior.lastObservedUnixMs) && prior.lastObservedUnixMs in prior.firstObservedUnixMs..capturedAt &&
                time(prior.validUntilUnixMs) && prior.validUntilUnixMs > prior.lastObservedUnixMs,
                "setup_priors.interval")
            val independentAvailable = paths.any { path ->
                val summary = path.summary
                path.level == "bidirectional" && summary.state == "available" && summary.successCount >= 3 &&
                    summary.lastObservedUnixMs > 0 && summary.lastObservedUnixMs <= capturedAt &&
                    summary.validUntilUnixMs > capturedAt && summary.cooldownUntilUnixMs <= capturedAt
            }
            val enough = prior.sampleCount >= 3 && independentAvailable
            val sourceFalse = prior.hasSourceCurrent() && !prior.sourceCurrent
            val permissionFalse = prior.hasPermissionCurrent() && !prior.permissionCurrent
            val expired = prior.validUntilUnixMs <= capturedAt
            when (prior.state) {
                "waiting_prior_current" -> check(!expired && enough && prior.hasSourceCurrent() && prior.sourceCurrent &&
                    prior.hasPermissionCurrent() && prior.permissionCurrent && prior.hasEligibleForRank() && prior.eligibleForRank,
                    "setup_priors.current")
                "historical" -> check((expired || sourceFalse || permissionFalse) && prior.hasEligibleForRank() && !prior.eligibleForRank,
                    "setup_priors.historical")
                "observed_only" -> check(!expired && !sourceFalse && !permissionFalse &&
                    (if (prior.hasEligibleForRank()) !prior.eligibleForRank else enough &&
                        (!prior.hasSourceCurrent() || !prior.hasPermissionCurrent())), "setup_priors.observed")
                else -> check(false, "setup_priors.state")
            }
        }
    }

    // A separate captured dial-to-first-down observation. CONNECT ACKs,
    // requested-address strings and target RTT/success cannot substitute it.
    private fun responseStartPriors(entry: RuntimeEnhancementTargetCacheEntry, capturedAt: Long) {
        check(entry.responseStartPriorsCount <= 16 && entry.responseStartPriorsList.map { it.candidateIdentity }.distinct().size <= 8 && entry.responseStartPriorsList.map { it.candidateIdentity to it.measurementKind }.distinct().size == entry.responseStartPriorsCount,
            "response_start_priors.bound")
        entry.responseStartPriorsList.forEach { prior ->
            val paths = entry.pathsList.filter { it.candidateIdentity == prior.candidateIdentity }
            check(prior.identityKind == "scoped_branch" && text(prior.candidateIdentity) && paths.isNotEmpty() &&
                paths.all { it.identityKind == "scoped_branch" && it.path == paths.first().path } && entry.target.protocol == "tcp" &&
                (prior.measurementKind == "dial_to_first_down" || prior.measurementKind == "short_exchange_waiting" && prior.waitingP50Ms <= 30000), "response_start_priors.candidate")
            check(prior.sampleCount in 1..16 && prior.waitingP50Ms in 1..120000 &&
                time(prior.firstObservedUnixMs) && prior.firstObservedUnixMs > 0 &&
                time(prior.lastObservedUnixMs) && prior.lastObservedUnixMs in prior.firstObservedUnixMs..capturedAt &&
                time(prior.validUntilUnixMs) && prior.validUntilUnixMs > prior.lastObservedUnixMs,
                "response_start_priors.interval")
            val independentAvailable = paths.any { path ->
                val summary = path.summary
                path.level == "bidirectional" && summary.state == "available" && summary.successCount >= 3 &&
                    summary.lastObservedUnixMs > 0 && summary.lastObservedUnixMs <= capturedAt &&
                    summary.validUntilUnixMs > capturedAt && summary.cooldownUntilUnixMs <= capturedAt
            }
            val enough = prior.sampleCount >= 3 && independentAvailable
            // Candidate-chain truth may narrow an otherwise-current overall
            // publication. Do not borrow a sibling prior or publication flag.
            val sourceFalse = prior.hasSourceCurrent() && !prior.sourceCurrent
            val permissionFalse = prior.hasPermissionCurrent() && !prior.permissionCurrent
            val expired = prior.validUntilUnixMs <= capturedAt
            when (prior.state) {
                "waiting_prior_current" -> check(!expired && enough && prior.hasSourceCurrent() && prior.sourceCurrent &&
                    prior.hasPermissionCurrent() && prior.permissionCurrent && prior.hasEligibleForRank() && prior.eligibleForRank,
                    "response_start_priors.current")
                "historical" -> check((expired || sourceFalse || permissionFalse) && prior.hasEligibleForRank() && !prior.eligibleForRank,
                    "response_start_priors.historical")
                "observed_only" -> check(!expired && !sourceFalse && !permissionFalse &&
                    (if (prior.hasEligibleForRank()) !prior.eligibleForRank else enough &&
                        (!prior.hasSourceCurrent() || !prior.hasPermissionCurrent())), "response_start_priors.observed")
                else -> check(false, "response_start_priors.state")
            }
        }
    }

    private fun readRequest(value: ReadRuntimeEnhancementTargetCacheRequest) {
        // Lite protobuf keeps reserved legacy fields as unknown wire data.
        // A valid First alongside an old offset/revision is still invalid.
        val input = CodedInputStream.newInstance(value.toByteArray())
        while (!input.isAtEnd) {
            val tag = input.readTag()
            check(tag != 0 && WireFormat.getTagFieldNumber(tag) !in 1..6, "read.retired_fields")
            check(input.skipField(tag), "read.wire")
        }
        when (value.selectorCase) {
            ReadRuntimeEnhancementTargetCacheRequest.SelectorCase.FIRST -> {
                val first = value.first
                check(text(first.profileId) && first.pageSize in 0..(if (first.hasTarget()) 2 else 8), "read.first")
                if (first.hasTarget()) target(first.target)
                if (first.hasAddress()) check(!first.hasTarget() && first.address.validSelector(), "read.address")
                if (first.hasMinimumStateVersion()) AndroidCoreStateVersion.fromProto(first.minimumStateVersion,
                    "enhancement_target_cache.minimum_state_version")
            }
            ReadRuntimeEnhancementTargetCacheRequest.SelectorCase.PAGE_TOKEN ->
                check(cursor.matches(value.pageToken), "read.page_token")
            else -> check(false, "read.selector")
        }
    }

    fun request(request: ExecuteRequest) {
        when (request.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                readRequest(request.readRuntimeEnhancementTargetCache)
            }
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                val value = request.clearRuntimeEnhancementTargetCache
                check(text(value.profileId) && hash.matches(value.expectedCacheRevision) &&
                    (value.hasTarget() xor value.hasAll()), "clear")
                if (value.hasTarget()) target(value.target)
            }
            ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                val value = request.restoreRuntimeEnhancementTargetCache
                check(text(value.profileId) && hash.matches(value.expectedCacheRevision) &&
                    hash.matches(value.snapshotId), "restore")
            }
            else -> Unit
        }
    }

    private fun mutationResult(value: RuntimeEnhancementTargetCacheMutationResult, profileID: String) {
        check(value.profileId == profileID && text(profileID) &&
            value.affectedTargets in 0..256 &&
            (value.snapshotId.isEmpty() || hash.matches(value.snapshotId)) &&
            (value.affectedTargets == 0 || value.snapshotId.isNotEmpty()), "mutation.result")
    }

    fun result(request: ExecuteRequest, response: ExecuteResponse) {
        when (request.operationCase) {
            ExecuteRequest.OperationCase.READ_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                val command = request.readRuntimeEnhancementTargetCache
                val page = response.readRuntimeEnhancementTargetCache
                readRequest(command)
                check(response.serializedSize <= maximumWireBytes && text(page.profileId) && page.hasSourceStateVersion() &&
                    hash.matches(page.cacheRevision) && hash.matches(page.readRevision) &&
                    snapshotID.matches(page.snapshotId) && time(page.snapshotUnixMs) && page.snapshotUnixMs > 0, "read.source")
                val version = AndroidCoreStateVersion.fromProto(page.sourceStateVersion, "enhancement_target_cache.source_state_version")
                var limit = if (page.hasSelectedTarget()) 2 else 8
                if (page.hasSelectedTarget()) target(page.selectedTarget)
                if (page.hasSelectedAddress()) check(
                    !page.hasSelectedTarget() && page.selectedAddress.validSelector(), "read.selected_address",
                )
                if (command.hasFirst()) {
                    val first = command.first
                    check(page.profileId == first.profileId && page.offset == 0 &&
                        page.hasSelectedTarget() == first.hasTarget() &&
                        (!first.hasTarget() || page.selectedTarget == first.target) &&
                        page.hasSelectedAddress() == first.hasAddress() &&
                        (!first.hasAddress() || page.selectedAddress == first.address), "read.first_join")
                    if (first.hasMinimumStateVersion()) check(version.covers(AndroidCoreStateVersion.fromProto(
                        first.minimumStateVersion, "enhancement_target_cache.minimum_state_version")), "read.minimum_version")
                    if (first.pageSize != 0) limit = first.pageSize
                } else {
                    check(page.offset > 0, "read.continuation_offset")
                    // PageToken carries no prior profile/header. Core owns its
                    // frozen snapshot; client next(previous) checks cross-page
                    // equality. Host must not invent a second cursor registry.
                }
                check(page.totalEntries in 0..256 && page.offset in 0..page.totalEntries && page.entriesCount <= limit &&
                    page.offset.toLong() + page.entriesCount == page.nextOffset.toLong() &&
                    page.nextOffset in 0..page.totalEntries &&
                    page.complete == page.nextPageToken.isEmpty() &&
                    (if (page.complete) page.nextOffset == page.totalEntries
                        else page.entriesCount > 0 && page.nextOffset < page.totalEntries &&
                            cursor.matches(page.nextPageToken) && page.nextPageToken != command.pageToken) &&
                    page.entriesList.map { it.id }.distinct().size == page.entriesCount, "read.pagination")
                check(if (page.savedSnapshotId.isEmpty()) page.restoreValidUntilUnixMs == 0L && page.savedTargetsCount == 0
                    else hash.matches(page.savedSnapshotId) && time(page.restoreValidUntilUnixMs) && page.restoreValidUntilUnixMs > page.snapshotUnixMs &&
                        page.savedTargetsCount in 1..256, "read.saved_snapshot")
                check(page.savedTargetsList.distinct().size == page.savedTargetsCount, "read.saved_scope")
                page.savedTargetsList.forEach(::target)
                page.entriesList.forEach { entry ->
                    check(hash.matches(entry.id) && recordID.matches(entry.recordId) && entry.hasTarget() &&
                        time(entry.observedAtUnixMs) && entry.observedAtUnixMs > 0 && entry.observedAtUnixMs <= page.snapshotUnixMs &&
                        time(entry.validUntilUnixMs) && entry.validUntilUnixMs > page.snapshotUnixMs &&
                        entry.pathsCount in 1..48 && entry.hasSource() &&
                        (!page.hasSelectedTarget() || entry.target == page.selectedTarget) &&
                        (!page.hasSelectedAddress() || page.selectedAddress.matches(entry.target)), "read.entry")
                    target(entry.target)
                    if (entry.hasLastTlsHelloRace()) {
                        val race = entry.lastTlsHelloRace
                        check(entry.target.protocol == "tcp" && text(race.primaryCandidateIdentity) && text(race.secondaryCandidateIdentity) &&
                            race.primaryCandidateIdentity != race.secondaryCandidateIdentity &&
                            race.winnerCandidateIdentity in setOf(race.primaryCandidateIdentity, race.secondaryCandidateIdentity) &&
                            text(race.winnerAttemptId) && race.clientHelloToServerHelloUs in 1..6_000_000L &&
                            race.observedAtUnixMs in 1..page.snapshotUnixMs, "tls_hello_race")
                    }
                    AndroidScopedTransferValidation.source(entry.source)
                    if (entry.hasTransfer()) AndroidScopedTransferValidation.transfer(entry.transfer, page.snapshotUnixMs, entry.target.protocol)
                    check(entry.pathsList.map { it.candidateIdentity }.distinct().size <= 8 &&
                        entry.pathsList.map { it.candidateIdentity to it.level }.distinct().size == entry.pathsCount, "read.path_identity")
                    entry.pathsList.forEach { path ->
                        check(path.hasPath() && path.hasSummary() && path.identityKind == "scoped_branch" &&
                            text(path.candidateIdentity) &&
                            (if (path.path.type == "direct") path.path.name.isEmpty()
                                else path.path.type in setOf("node", "proxy_group") && text(path.path.name)) &&
                            path.path.graphGeneration != 0L &&
                            path.level in setOf("dns", "dial", "bidirectional", "tls", "http", "application") &&
                            path.retainedEventCount in 0..16, "read.path")
                        val summary = path.summary
                        check(summary.state in setOf("unconfirmed", "available", "degraded", "cooling") &&
                            listOf(summary.successCount, summary.failureCount, summary.unknownCount,
                                summary.cancelledCount, summary.consecutiveFailures).all { it in 0..16 } &&
                            summary.confidenceBps in 0..10000 && summary.latencyP50Ms in 0..120000 &&
                            time(summary.lastObservedUnixMs) && summary.lastObservedUnixMs <= page.snapshotUnixMs &&
                            time(summary.cooldownUntilUnixMs) && time(summary.validUntilUnixMs), "read.summary")
                    }
                    // These are captured read-time hints, never target-connect
                    // evidence, a live authority check or execution permission.
                    setupPriors(entry, page.snapshotUnixMs)
                    responseStartPriors(entry, page.snapshotUnixMs)
                    datagramAttempts(entry, page.snapshotUnixMs)
                }
            }
            ExecuteRequest.OperationCase.CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE,
            ExecuteRequest.OperationCase.RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE -> {
                val restore = request.hasRestoreRuntimeEnhancementTargetCache()
                val value = if (restore) response.restoreRuntimeEnhancementTargetCache
                    else response.clearRuntimeEnhancementTargetCache
                val profileID = if (restore) request.restoreRuntimeEnhancementTargetCache.profileId
                    else request.clearRuntimeEnhancementTargetCache.profileId
                check(value.hasMutation() && value.hasResult(), "mutation.presence")
                mutationResult(value.result, profileID)
                if (restore) check(value.result.snapshotId == request.restoreRuntimeEnhancementTargetCache.snapshotId,
                    "restore.snapshot")
            }
            else -> Unit
        }
    }

    fun query(response: QueryMutationResponse) {
        val expected = response.hasReceipt() &&
            response.receipt.state == MutationState.MUTATION_STATE_COMMITTED &&
            response.receipt.ref.operation in mutationOperations
        check(response.hasEnhancementTargetCache() == expected, "query.presence")
        if (expected) {
            check(response.hasCommittedProfileId(), "query.profile")
            mutationResult(response.enhancementTargetCache, response.committedProfileId)
            if (response.receipt.ref.operation == Operation.OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE)
                check(hash.matches(response.enhancementTargetCache.snapshotId), "query.restore_snapshot")
        }
    }
}

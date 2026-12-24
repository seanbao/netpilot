package appservice

import "sync/atomic"

// Per-process diagnostic totals, once per control operation, never per packet.
// Unconfirmed receipts are not failed connections. No target, profile, path
// identities or exception messages are retained. These totals are not inputs
// to authorization, retry scheduling or ranking.
var learningCounts struct {
	dnsOffered, dnsJoined, dnsSeparate, dnsJoinFailed                                                                                                          atomic.Int64
	blockedDNS, blockedTelemetry, blockedOrdinary, blockedLearning, blockedCatalog, blockedOther                                                               atomic.Int64
	pacedAdmitted, pacedDeferred, pacedShadow, pacedIndependent, pacedResumed                                                                                  atomic.Int64
	revisitQualified, revisitRanked                                                                                                                            atomic.Int64
	coverageClaimed, reusedSlotClaimed, timeoutReviewClaimed                                                                                                   atomic.Int64
	backgroundCoverage                                                                                                                                         atomic.Int64
	backgroundDeferred, backgroundSupported                                                                                                                    atomic.Int64
	setupLease, setupDNS, setupPlan, admissionRefreshed                                                                                                        atomic.Int64
	postHelloClaimed, quicRotatingClaimed, quicRecoveryClaimed, pacedReplyClaimed                                                                              atomic.Int64
	quicSamples, quicPeerChanges, quicPeerResumed, quicBindingChanges, quicCompared, quicPaired                                                                atomic.Int64
	quietPeerFinished, quietCloseRejected                                                                                                                      atomic.Int64
	ordinaryDeadline, ordinaryUnconfirmed, ordinaryQueued, ordinaryBusy, ordinaryCommitted                                                                     atomic.Int64
	compactedHealth                                                                                                                                            atomic.Int64
	quietIneligible, quietActive, quietDenied, quietNoProof, quietDuration, quietOverlap, quietFirst, quietReset, quietNoCandidate, quietOffered, quietClaimed atomic.Int64
	quietBudgetHeld, quietTransferHeld, quietResponseSeen, quietShortFetch, quietFetchOffered                                                                  atomic.Int64
	cacheBusy, writerDeferred, writerQueued, writerAcquired, writerExpired, writerFenced, acceptedRows, ignoredRows                                            atomic.Int64
	prepare, before, after, persistence, deadline, committed, busy, invalid                                                                                    atomic.Int64
}

// AppendLearningCounts adds the closed diagnostic vocabulary to a fresh
// host statistics map. Consumers need deltas within the same process.
func AppendLearningCounts(dst map[string]int64) {
	appendShadowCounts(dst)
	appendTransportCounts(dst)
	totals := receiptTotals.Load()
	if totals == nil {
		totals = &receiptSnapshot{}
	}
	last := &batchSummary{}
	var samples, maxWait, unconfirmed int64
	if totals.recent != nil {
		last = totals.recent[0]
		for _, r := range totals.recent {
			if r == nil {
				break
			}
			samples++
			maxWait = max(maxWait, r.waitMicros)
			unconfirmed += r.closed[LearningUnconfirmed]
		}
	}
	dst["learningRecentQueuedBatches"] = samples
	dst["learningRecentQueuedMaxWaitMicros"] = maxWait
	dst["learningRecentQueuedUnconfirmed"] = unconfirmed
	dst["learningBatchOpened"] = totals.batches
	dst["learningBatchClosed"] = totals.finished
	dst["learningBatchCombined"] = totals.combined
	dst["learningBatchQueued"] = totals.queued
	dst["learningBatchRecovered"] = totals.recovered
	dst["learningBatchSplit"] = totals.splits
	dst["learningBatchRotated"] = totals.rotations
	dst["learningBatchWaits"] = totals.waits
	dst["learningBatchWaitMicros"] = totals.waitMicros
	dst["learningBatchTimeouts"] = totals.timeouts
	dst["learningRowsOriginal"] = totals.original
	dst["learningRowsSubmitted"] = totals.submitted
	dst["learningRowsResubmitted"] = totals.retried
	dst["learningRowsPending"] = totals.pending()
	dst["learningRowsConfirmed"] = totals.closed[LearningConfirmed]
	dst["learningRowsReturned"] = totals.closed[LearningReturned]
	dst["learningRowsExpired"] = totals.closed[LearningExpired]
	dst["learningRowsWithdrawn"] = totals.closed[LearningWithdrawn]
	dst["learningRowsRejected"] = totals.closed[LearningRejected]
	dst["learningRowsUnconfirmed"] = totals.closed[LearningUnconfirmed]
	dst["learningLastQueuedId"] = last.id
	dst["learningLastQueuedRows"] = last.original
	dst["learningLastQueuedRetries"] = last.retried
	dst["learningLastQueuedWaits"] = last.waits
	dst["learningLastQueuedTimeouts"] = last.timeouts
	dst["learningLastQueuedConfirmed"] = last.closed[LearningConfirmed]
	dst["learningLastQueuedReturned"] = last.closed[LearningReturned]
	dst["learningLastQueuedExpired"] = last.closed[LearningExpired]
	dst["learningLastQueuedWithdrawn"] = last.closed[LearningWithdrawn]
	dst["learningLastQueuedRejected"] = last.closed[LearningRejected]
	dst["learningLastQueuedUnconfirmed"] = last.closed[LearningUnconfirmed]

	dst["tcpTrialAdmitted"] = learningCounts.pacedAdmitted.Load()
	dst["tcpTrialDeferred"] = learningCounts.pacedDeferred.Load()
	dst["tcpTrialShadow"] = learningCounts.pacedShadow.Load()
	dst["tcpTrialIndependent"] = learningCounts.pacedIndependent.Load()
	dst["tcpTrialResumed"] = learningCounts.pacedResumed.Load()
	dst["tcpBackgroundCoverage"] = learningCounts.backgroundCoverage.Load()
	dst["tcpBackgroundDeferred"] = learningCounts.backgroundDeferred.Load()
	dst["tcpBackgroundSupported"] = learningCounts.backgroundSupported.Load()
	// Core preparation only. Native also checks readers without a Core
	// ticket and may classify a deadline cancellation separately.
	dst["scopedSetupLease"] = learningCounts.setupLease.Load()
	dst["scopedSetupDNS"] = learningCounts.setupDNS.Load()
	dst["scopedSetupPlan"] = learningCounts.setupPlan.Load()
	dst["scopedAdmissionRefreshed"] = learningCounts.admissionRefreshed.Load()
	dst["learningQUICSamples"] = learningCounts.quicSamples.Load()
	dst["learningQUICPeerChanges"] = learningCounts.quicPeerChanges.Load()
	dst["learningQUICPeerResumed"] = learningCounts.quicPeerResumed.Load()
	dst["learningQUICBindingChanges"] = learningCounts.quicBindingChanges.Load()
	dst["learningQUICCompared"] = learningCounts.quicCompared.Load()
	dst["learningQUICPaired"] = learningCounts.quicPaired.Load()
	dst["ordinaryDeadline"] = learningCounts.ordinaryDeadline.Load()
	dst["ordinaryUnconfirmed"] = learningCounts.ordinaryUnconfirmed.Load()
	dst["ordinaryWriterQueued"] = learningCounts.ordinaryQueued.Load()
	dst["ordinaryBusy"] = learningCounts.ordinaryBusy.Load()
	dst["ordinaryCommitted"] = learningCounts.ordinaryCommitted.Load()
	dst["learningCompactedHealth"] = learningCounts.compactedHealth.Load()
	dst["learningPrepareRejected"] = learningCounts.prepare.Load()
	dst["learningBeforeWrite"] = learningCounts.before.Load()
	dst["learningAfterWrite"] = learningCounts.after.Load()
	dst["learningWriteError"] = learningCounts.persistence.Load()
	dst["learningDeadline"] = learningCounts.deadline.Load()
	dst["learningCommitted"] = learningCounts.committed.Load()
	dst["learningBusy"] = learningCounts.busy.Load()
	dst["learningInvalid"] = learningCounts.invalid.Load()
	// Evaluations include bounded retries, not unique flows. Quiet comparison
	// and reply totals are counted separately by the settled native receipt.
	dst["learningCacheBusy"] = learningCounts.cacheBusy.Load()
	dst["learningDnsOffered"] = learningCounts.dnsOffered.Load()
	dst["learningDnsJoined"] = learningCounts.dnsJoined.Load()
	dst["learningDnsSeparate"] = learningCounts.dnsSeparate.Load()
	dst["learningDnsJoinFailed"] = learningCounts.dnsJoinFailed.Load()
	dst["learningBlockedDNS"] = learningCounts.blockedDNS.Load()
	dst["learningBlockedTelemetry"] = learningCounts.blockedTelemetry.Load()
	dst["learningBlockedOrdinary"] = learningCounts.blockedOrdinary.Load()
	dst["learningBlockedLearning"] = learningCounts.blockedLearning.Load()
	dst["learningBlockedCatalog"] = learningCounts.blockedCatalog.Load()
	dst["learningBlockedOther"] = learningCounts.blockedOther.Load()
	dst["learningWriterDeferred"] = learningCounts.writerDeferred.Load()
	dst["learningWriterQueued"] = learningCounts.writerQueued.Load()
	dst["learningWriterAcquired"] = learningCounts.writerAcquired.Load()
	dst["learningWriterExpired"] = learningCounts.writerExpired.Load()
	dst["learningWriterFenced"] = learningCounts.writerFenced.Load()
	dst["learningAcceptedRows"] = learningCounts.acceptedRows.Load()
	dst["learningIgnoredRows"] = learningCounts.ignoredRows.Load()
	dst["quietIneligible"] = learningCounts.quietIneligible.Load()
	dst["quietPeerFinished"] = learningCounts.quietPeerFinished.Load()
	dst["quietCloseRejected"] = learningCounts.quietCloseRejected.Load()
	dst["quietActive"] = learningCounts.quietActive.Load()
	dst["quietBudgetHeld"] = learningCounts.quietBudgetHeld.Load()
	dst["quietTransferHeld"] = learningCounts.quietTransferHeld.Load()
	dst["quietResponseSeen"] = learningCounts.quietResponseSeen.Load()
	dst["quietShortFetch"] = learningCounts.quietShortFetch.Load()
	dst["quietFetchOffered"] = learningCounts.quietFetchOffered.Load()
	dst["quietDenied"] = learningCounts.quietDenied.Load()
	dst["quietNoProof"] = learningCounts.quietNoProof.Load()
	dst["quietDuration"] = learningCounts.quietDuration.Load()
	dst["quietOverlap"] = learningCounts.quietOverlap.Load()
	dst["quietFirst"] = learningCounts.quietFirst.Load()
	dst["quietReset"] = learningCounts.quietReset.Load()
	dst["quietNoCandidate"] = learningCounts.quietNoCandidate.Load()
	dst["quietOffered"] = learningCounts.quietOffered.Load()
	dst["quietClaimed"] = learningCounts.quietClaimed.Load()
	dst["learningPostHelloClaimed"] = learningCounts.postHelloClaimed.Load()
	dst["learningRevisitQualified"] = learningCounts.revisitQualified.Load()
	dst["learningRevisitRanked"] = learningCounts.revisitRanked.Load()
	dst["learningTCPVisits"] = funnel.tcpVisits.Load()
	dst["learningColdVisits"] = funnel.coldVisits.Load()
	dst["learningNoProofVisits"] = funnel.noProofVisits.Load()
	dst["learningRestoredVisits"] = funnel.restoredVisits.Load()
	dst["learningExactLookups"] = funnel.exactLookups.Load()
	dst["learningExactHit"] = funnel.exactHit.Load()
	dst["learningSessionHit"] = funnel.sessionHit.Load()
	dst["learningShortHit"] = funnel.shortHit.Load()
	dst["learningExactRanked"] = funnel.exactRanked.Load()
	dst["learningShortRanked"] = funnel.shortRanked.Load()
	dst["learningExactAdopted"] = funnel.exactAdopted.Load()
	dst["learningSessionAdopted"] = funnel.sessionAdopted.Load()
	dst["learningShortAdopted"] = funnel.shortAdopted.Load()
	dst["learningHistoryExpired"] = funnel.historyExpired.Load()
	dst["learningHistoryPaused"] = funnel.historyPaused.Load()
	dst["learningTargetsAdded"] = funnel.targetsAdded.Load()
	dst["learningTargetsEvicted"] = funnel.targetsEvicted.Load()
	dst["learningTargetsExpired"] = funnel.targetsExpired.Load()
	dst["learningTLSRaces"] = funnel.tlsRaces.Load()
	dst["learningTLSRepeated"] = funnel.tlsRepeated.Load()
	dst["learningTCPClosed"] = funnel.tcpClosed.Load()
	dst["learningCloseFailed"] = funnel.closeFailed.Load()
	dst["learningShortClosed"] = funnel.shortClosed.Load()
	dst["learningShortEligible"] = funnel.shortEligible.Load()
	dst["learningHistorySaved"] = funnel.historySaved.Load()
	dst["learningHistoryWithdrawn"] = funnel.historyWithdrawn.Load()
	dst["learningShortOneSided"] = funnel.shortOneSided.Load()
	dst["learningShortInsufficient"] = funnel.shortInsufficient.Load()
	dst["learningShortNoProof"] = funnel.shortNoProof.Load()
	dst["learningShortPaired"] = funnel.shortPaired.Load()
	dst["learningShortTargets"] = funnel.shortTargets.Load()
	dst["learningPairedTargets"] = funnel.pairedTargets.Load()
	dst["learningFirstWithinFifty"] = funnel.first[0].Load()
	dst["learningFirstWithinHundred"] = funnel.first[1].Load()
	dst["learningFirstWithinQuarter"] = funnel.first[2].Load()
	dst["learningFirstWithinHalf"] = funnel.first[3].Load()
	dst["learningFirstWithinSecond"] = funnel.first[4].Load()
	dst["learningFirstWithinThree"] = funnel.first[5].Load()
	dst["learningFirstLonger"] = funnel.first[6].Load()
	dst["learningExchangeWithinFifty"] = funnel.exchange[0].Load()
	dst["learningExchangeWithinHundred"] = funnel.exchange[1].Load()
	dst["learningExchangeWithinQuarter"] = funnel.exchange[2].Load()
	dst["learningExchangeWithinHalf"] = funnel.exchange[3].Load()
	dst["learningExchangeWithinSecond"] = funnel.exchange[4].Load()
	dst["learningExchangeWithinThree"] = funnel.exchange[5].Load()
	dst["learningExchangeLonger"] = funnel.exchange[6].Load()
	dst["learningBlockWithinFifty"] = funnel.block[0].Load()
	dst["learningBlockWithinHundred"] = funnel.block[1].Load()
	dst["learningBlockWithinQuarter"] = funnel.block[2].Load()
	dst["learningBlockWithinHalf"] = funnel.block[3].Load()
	dst["learningBlockWithinSecond"] = funnel.block[4].Load()
	dst["learningBlockWithinThree"] = funnel.block[5].Load()
	dst["learningBlockLonger"] = funnel.block[6].Load()
	dst["learningPayloadWithinFifty"] = funnel.payload[0].Load()
	dst["learningPayloadWithinHundred"] = funnel.payload[1].Load()
	dst["learningPayloadWithinQuarter"] = funnel.payload[2].Load()
	dst["learningPayloadWithinHalf"] = funnel.payload[3].Load()
	dst["learningPayloadWithinSecond"] = funnel.payload[4].Load()
	dst["learningPayloadWithinThree"] = funnel.payload[5].Load()
	dst["learningPayloadLonger"] = funnel.payload[6].Load()
	dst["learningPacedReplyClaimed"] = learningCounts.pacedReplyClaimed.Load()
	dst["learningCoverageClaimed"] = learningCounts.coverageClaimed.Load()
	dst["learningReusedSlotClaimed"] = learningCounts.reusedSlotClaimed.Load()
	dst["learningTimeoutReviewClaimed"] = learningCounts.timeoutReviewClaimed.Load()
	dst["learningQUICRotatingClaimed"] = learningCounts.quicRotatingClaimed.Load()
	dst["learningQUICRecoveryClaimed"] = learningCounts.quicRecoveryClaimed.Load()
}

// One set of anonymous deltas per batch, published only after successful
// learning. Busy writers do not turn each retry into another reply.
type quicLearningDeltas struct{ samples, peers, resumed, bindings, compared, paired int64 }

func (q *quicLearningDeltas) observe(prev, next *quicResponseWindow, t *runtimeScopedSelectionTicket) {
	if next == nil || prev == next {
		return
	}
	q.samples++
	if prev != nil && prev.quicResponseOrigin != next.quicResponseOrigin {
		if prev.peer != next.peer {
			q.peers++
			// A new peer starts with one path. Two or more can only
			// appear when that exact peer's own observations rejoined.
			if next.previous != nil && len(next.paths) > 1 {
				q.resumed++
			}
		} else {
			q.bindings++
		}
	}
	if t != nil && t.quicOrigin != nil && t.quicTurn == nil {
		q.compared++
		if t.quicPaired {
			q.paired++
		}
	}
}
func (q quicLearningDeltas) publish() {
	if q.samples == 0 {
		return
	}
	learningCounts.quicSamples.Add(q.samples)
	if q.peers > 0 {
		learningCounts.quicPeerChanges.Add(q.peers)
	}
	if q.resumed > 0 {
		learningCounts.quicPeerResumed.Add(q.resumed)
	}
	if q.bindings > 0 {
		learningCounts.quicBindingChanges.Add(q.bindings)
	}
	if q.compared > 0 {
		learningCounts.quicCompared.Add(q.compared)
	}
	if q.paired > 0 {
		learningCounts.quicPaired.Add(q.paired)
	}
}

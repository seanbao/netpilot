import 'dart:convert';
import 'package:flutter/foundation.dart';

import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/target_evidence_models.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../bridge/control_v1_target_transfer_control.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/target_operation_intent_models.dart';
import '../bridge/target_verification_models.dart';
import '../bridge/control_v1_temporary_target_mutations.dart';
import '../bridge/control_v1_persistent_repair_mutations.dart';
import '../bridge/persistent_repair_models.dart';
import '../bridge/profile_repair_input_models.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import '../rules/persistent_repair_draft_store.dart';

/// Global presentation owner for the single Host intent slot. Read failures,
/// uncertain saves and old-profile requests remain visible across navigation.
/// It never substitutes a current owner while recovering historical commands.
class TargetOperationCoordinator extends ChangeNotifier {
  TargetOperationCoordinator(
      {required this.store,
      required this.clearClient,
      required this.verificationClient,
      this.enhancementCacheClient,
      this.transferControlClient,
      this.enhancementGrantClient,
      this.temporaryClient,
      this.persistentClient,
      this.persistentReader,
      this.repairInputs,
      this.persistentDrafts});
  final TargetOperationIntentClientPort? store;
  final TargetEvidenceClientPort? clearClient;
  final TargetVerificationClientPort? verificationClient;
  final EnhancementTargetCacheClientPort? enhancementCacheClient;
  final TargetTransferControlClientPort? transferControlClient;
  pb.QueryMutationResponse? transferControlStatus;
  pb.RuntimeTargetTransferControlMutationResponse? transferControlCommit;
  final EnhancementGrantClientPort? enhancementGrantClient;
  pb.QueryMutationResponse? enhancementGrantStatus;
  pb.EnhancementGrantMutationResponse? enhancementGrantCommit;
  pb.QueryMutationResponse? enhancementCacheStatus;
  pb.RuntimeEnhancementTargetCacheMutationResponse? enhancementCacheCommit;
  final TemporaryTargetMutationClientPort? temporaryClient;
  final PersistentRepairMutationClientPort? persistentClient;
  final PersistentRepairClientPort? persistentReader;
  final ProfileRepairInputClientPort? repairInputs;
  pb.QueryMutationResponse? repairInputStatus;
  reads.RuntimeMutationResponse? repairInputCommit;
  final PersistentRepairDraftStore? persistentDrafts;
  pb.QueryMutationResponse? persistentStatus;
  pb.RuntimePersistentRepairMutationResponse? persistentCommit;
  pb.QueryMutationResponse? temporaryStatus;
  pb.RuntimeTemporaryTargetRouteMutationResponse? temporaryCommit;
  TargetOperationIntentSnapshotView? snapshot;
  TargetClearStatusView? clearStatus;
  TargetClearCommitView? clearCommit;
  TargetVerificationReceiptView? verificationReceipt;
  Object? storageError, queryError;
  // Deliberately process-local: only a failed mandatory pre-send callback can
  // prove no invocation occurred. A restored file cannot carry this proof.
  String? _locallyUnsentIntentSha256;
  bool busy = false, initialized = false, _disposed = false;
  PendingTargetOperationView? get pending => snapshot?.intent;
  bool get locallyUnsent =>
      pending != null && pending!.contentSha256 == _locallyUnsentIntentSha256;
  bool get canCreate =>
      initialized &&
      !busy &&
      storageError == null &&
      snapshot != null &&
      pending == null &&
      store != null;
  bool get confirmedTerminal =>
      transferControlCommit != null ||
      transferControlStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_COMMITTED ||
      transferControlStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
      enhancementGrantCommit != null ||
      enhancementGrantStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_COMMITTED ||
      enhancementGrantStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
      enhancementCacheCommit != null ||
      enhancementCacheStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_COMMITTED ||
      enhancementCacheStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
      repairInputCommit != null ||
      repairInputStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_COMMITTED ||
      repairInputStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
      persistentCommit != null ||
      persistentStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_COMMITTED ||
      persistentStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
      temporaryCommit != null ||
      temporaryStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_COMMITTED ||
      temporaryStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL ||
      clearCommit != null ||
      clearStatus?.status.state ==
          common.MutationState.MUTATION_STATE_COMMITTED ||
      queryError is TargetClearRejectedException ||
      verificationReceipt?.terminal == true;
  bool get outcomeExpired =>
      transferControlStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_EXPIRED ||
      transferControlStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
      enhancementGrantStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_EXPIRED ||
      enhancementGrantStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
      enhancementCacheStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_EXPIRED ||
      enhancementCacheStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
      repairInputStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_EXPIRED ||
      repairInputStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
      persistentStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_EXPIRED ||
      persistentStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
      temporaryStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_EXPIRED ||
      temporaryStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_OUTCOME_EVICTED ||
      clearStatus?.status.state ==
          common.MutationState.MUTATION_STATE_EXPIRED ||
      clearStatus?.status.state ==
          common.MutationState.MUTATION_STATE_OUTCOME_EVICTED;
  bool get canDismiss =>
      !busy &&
      storageError == null &&
      pending != null &&
      (confirmedTerminal || outcomeExpired || locallyUnsent);

  // A saved Host intent may outlive a process that never reached Core Execute.
  // NOT_FOUND remains unconfirmed, but the user can explicitly remove its
  // exact recovery metadata. It never permits an automatic drop or resend.
  bool get canEndUnconfirmed =>
      !busy &&
      storageError == null &&
      pending != null &&
      !canDismiss &&
      (queryError != null ||
          transferControlStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_UNKNOWN ||
          transferControlStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_NOT_FOUND ||
          enhancementGrantStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_UNKNOWN ||
          enhancementGrantStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_NOT_FOUND ||
          enhancementCacheStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_UNKNOWN ||
          enhancementCacheStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_NOT_FOUND ||
          repairInputStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_UNKNOWN ||
          repairInputStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_NOT_FOUND ||
          persistentStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_UNKNOWN ||
          persistentStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_NOT_FOUND ||
          temporaryStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_UNKNOWN ||
          temporaryStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_NOT_FOUND ||
          verificationReceipt?.outcomeUnknown == true ||
          clearStatus?.status.state ==
              common.MutationState.MUTATION_STATE_UNKNOWN ||
          clearStatus?.status.state ==
              common.MutationState.MUTATION_STATE_NOT_FOUND);

  void _emit() {
    if (!_disposed) notifyListeners();
  }

  void _clearResult() {
    transferControlStatus = null;
    transferControlCommit = null;
    enhancementGrantStatus = null;
    enhancementGrantCommit = null;
    enhancementCacheStatus = null;
    enhancementCacheCommit = null;
    repairInputStatus = null;
    repairInputCommit = null;
    clearStatus = null;
    clearCommit = null;
    temporaryStatus = null;
    temporaryCommit = null;
    persistentStatus = null;
    persistentCommit = null;
    verificationReceipt = null;
    queryError = null;
  }

  Future<void> refresh() async {
    if (busy || _disposed) return;
    busy = true;
    storageError = null;
    _emit();
    try {
      final client = store;
      if (client == null) {
        throw StateError('pending operation storage unavailable');
      }
      final current = await client.read();
      if (_disposed) return;
      if (current.intent?.contentSha256 != pending?.contentSha256) {
        _clearResult();
      }
      snapshot = current;
      if (current.intent?.contentSha256 != _locallyUnsentIntentSha256) {
        _locallyUnsentIntentSha256 = null;
      }
      initialized = true;
      final intent = pending;
      if (intent != null) {
        try {
          if (intent.isTransferControl) {
            final client = transferControlClient;
            if (client == null) {
              throw StateError('target transfer control query unavailable');
            }
            final incoming = await client.query(intent.transferControlCommand);
            if (transferControlCommit == null &&
                !(transferControlStatus?.receipt.state ==
                        common.MutationState.MUTATION_STATE_COMMITTED &&
                    incoming.receipt.state !=
                        common.MutationState.MUTATION_STATE_COMMITTED)) {
              transferControlStatus = incoming;
            }
            queryError = null;
          } else if (intent.isEnhancementGrant) {
            final client = enhancementGrantClient;
            if (client == null) {
              throw StateError('permission receipt query unavailable');
            }
            final incoming = await client.query(intent.enhancementGrantCommand);
            if (enhancementGrantCommit == null &&
                !(enhancementGrantStatus?.receipt.state ==
                        common.MutationState.MUTATION_STATE_COMMITTED &&
                    incoming.receipt.state !=
                        common.MutationState.MUTATION_STATE_COMMITTED)) {
              enhancementGrantStatus = incoming;
            }
            queryError = null;
          } else if (intent.isEnhancementCache) {
            final client = enhancementCacheClient;
            if (client == null) {
              throw StateError('scoped cache receipt query unavailable');
            }
            final incoming = await client.query(intent.enhancementCacheCommand);
            if (enhancementCacheCommit == null &&
                !(enhancementCacheStatus?.receipt.state ==
                        common.MutationState.MUTATION_STATE_COMMITTED &&
                    incoming.receipt.state !=
                        common.MutationState.MUTATION_STATE_COMMITTED)) {
              enhancementCacheStatus = incoming;
            }
            queryError = null;
          } else if (intent.isClear) {
            final client = clearClient;
            if (client == null) {
              throw StateError('clear receipt query unavailable');
            }
            clearStatus = await client.queryClear(
                intent.clearCommand, intent.clearHandle);
            queryError = null;
          } else if (intent.isTemporaryRoute) {
            final client = temporaryClient;
            if (client == null) {
              throw StateError('temporary route receipt query unavailable');
            }
            final incoming = await client.query(intent.temporaryCommand);
            // A saved immutable commit cannot regress to an unknown reply.
            if (temporaryCommit == null &&
                !(temporaryStatus?.receipt.state ==
                        common.MutationState.MUTATION_STATE_COMMITTED &&
                    incoming.receipt.state !=
                        common.MutationState.MUTATION_STATE_COMMITTED)) {
              temporaryStatus = incoming;
            }
            queryError = null;
          } else if (intent.isPersistentRepair) {
            final client = persistentClient;
            if (client == null) {
              throw StateError('persistent repair receipt query unavailable');
            }
            final incoming = await client.query(intent.persistentCommand);
            if (persistentCommit == null &&
                !(persistentStatus?.receipt.state ==
                        common.MutationState.MUTATION_STATE_COMMITTED &&
                    incoming.receipt.state !=
                        common.MutationState.MUTATION_STATE_COMMITTED)) {
              persistentStatus = incoming;
            }
            queryError = null;
          } else if (intent.isRepairInputDelete) {
            final client = repairInputs;
            if (client == null) {
              throw StateError('restored repair deletion query unavailable');
            }
            final incoming = await client.query(intent.repairInputDeletion);
            if (repairInputCommit == null &&
                !(repairInputStatus?.receipt.state ==
                        common.MutationState.MUTATION_STATE_COMMITTED &&
                    incoming.receipt.state !=
                        common.MutationState.MUTATION_STATE_COMMITTED)) {
              repairInputStatus = incoming;
            }
            queryError = null;
          } else if (intent.isVerification) {
            final client = verificationClient;
            if (client == null) {
              throw StateError('verification receipt query unavailable');
            }
            final incoming = await client.query(intent.verificationCommand);
            if (!(verificationReceipt?.terminal == true &&
                !incoming.terminal)) {
              verificationReceipt = incoming;
            }
            queryError = null;
          }
        } catch (error) {
          queryError = error;
        }
      }
    } catch (error) {
      storageError = error;
    } finally {
      busy = false;
      _emit();
    }
  }

  Future<void> _persist(
      PendingTargetOperationView intent, String revision) async {
    try {
      final current = await store!.create(revision, intent);
      snapshot = current;
      initialized = true;
      storageError = null;
      _clearResult();
      _emit();
    } catch (error) {
      // The rename may already have happened. Block all dependent writes until
      // a successful reload; do not fabricate an empty slot or retry the send.
      storageError = error;
      _emit();
      rethrow;
    }
  }

  Future<pb.RuntimeTargetTransferControlMutationResponse> changeTransferControl(
      pb.ExecuteRequest command,
      {required String profileDisplayName,
      required bool Function() canSendReviewed}) async {
    final client = transferControlClient;
    if (!canCreate || client == null || !canSendReviewed()) {
      throw StateError('target transfer review or durable storage unavailable');
    }
    final prepared = client.prepare(command);
    final intent = PendingTargetOperationView.transferControl(
        command: prepared,
        profileDisplayName: _displayName(profileDisplayName));
    final revision = snapshot!.revision;
    busy = true;
    _locallyUnsentIntentSha256 = null;
    _clearResult();
    _emit();
    try {
      final commit =
          await client.sendPrepared(prepared, persistBeforeSend: () async {
        try {
          await _persist(intent, revision);
          if (_disposed || !canSendReviewed()) {
            throw StateError('target transfer review changed before send');
          }
        } catch (_) {
          _locallyUnsentIntentSha256 = intent.contentSha256;
          rethrow;
        }
      });
      transferControlCommit = commit.deepCopy()..freeze();
      _emit();
      return transferControlCommit!;
    } catch (error) {
      queryError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  Future<pb.EnhancementGrantMutationResponse> changeEnhancementGrant(
      pb.ExecuteRequest command,
      {pb.EnhancementGrantReview? reviewed,
      pb.EnhancementGrantRecord? reviewedRecord,
      ValueChanged<common.MutationRef>? onPrepared,
      required String profileDisplayName,
      required bool Function() canSendReviewed}) async {
    final client = enhancementGrantClient;
    if (!canCreate || client == null || !canSendReviewed()) {
      throw StateError('permission review or durable storage unavailable');
    }
    final prepared = client.prepare(command);
    final intent = PendingTargetOperationView.enhancementGrant(
        command: prepared,
        reviewed: reviewed,
        reviewedRecord: reviewedRecord,
        profileDisplayName: _displayName(profileDisplayName));
    final revision = snapshot!.revision;
    onPrepared?.call(prepared.handle.toProto());
    busy = true;
    _locallyUnsentIntentSha256 = null;
    _clearResult();
    _emit();
    try {
      final commit = await client.send(prepared, persistBeforeSend: () async {
        try {
          await _persist(intent, revision);
          if (_disposed || !canSendReviewed()) {
            throw StateError('permission review changed before send');
          }
        } catch (_) {
          _locallyUnsentIntentSha256 = intent.contentSha256;
          rethrow;
        }
      });
      enhancementGrantCommit = commit.deepCopy()..freeze();
      _emit();
      return enhancementGrantCommit!;
    } catch (error) {
      queryError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  Future<pb.RuntimeEnhancementTargetCacheMutationResponse>
      changeEnhancementCache(pb.ExecuteRequest command,
          {required String profileDisplayName,
          required bool Function() canSendReviewed}) async {
    final client = enhancementCacheClient;
    if (!canCreate || client == null || !canSendReviewed()) {
      throw StateError('cache review or durable operation storage unavailable');
    }
    final prepared = client.prepare(command);
    final intent = PendingTargetOperationView.enhancementCache(
        command: prepared,
        profileDisplayName: _displayName(profileDisplayName));
    final revision = snapshot!.revision;
    busy = true;
    _locallyUnsentIntentSha256 = null;
    _clearResult();
    _emit();
    try {
      final commit =
          await client.sendPrepared(prepared, persistBeforeSend: () async {
        try {
          await _persist(intent, revision);
          if (_disposed || !canSendReviewed()) {
            throw StateError('cache review owner changed before send');
          }
        } catch (_) {
          _locallyUnsentIntentSha256 = intent.contentSha256;
          rethrow;
        }
      });
      enhancementCacheCommit = commit.deepCopy()..freeze();
      _emit();
      return enhancementCacheCommit!;
    } catch (error) {
      queryError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  Future<TargetClearCommitView> clear(TargetClearCommandView command,
      {required String profileDisplayName,
      required bool Function() isCurrentOwner}) async {
    final client = clearClient;
    if (!canCreate ||
        client is! PreparedTargetClearClientPort ||
        !isCurrentOwner()) {
      throw StateError(
          'pending operation storage or reviewed clear owner unavailable');
    }
    final prepared = client as PreparedTargetClearClientPort;
    final handle = prepared.prepareClear(command);
    final intent = PendingTargetOperationView.clear(
        command: command,
        handle: handle,
        profileDisplayName: _displayName(profileDisplayName));
    final revision = snapshot!.revision;
    busy = true;
    _locallyUnsentIntentSha256 = null;
    _clearResult();
    _emit();
    try {
      final commit = await prepared.sendPreparedClear(command, handle,
          persistBeforeSend: (_, __) async {
        try {
          await _persist(intent, revision);
          if (!isCurrentOwner() || _disposed) {
            throw StateError('reviewed owner changed before send');
          }
        } catch (_) {
          // sendPreparedClear awaits this callback before its first Execute.
          // Even a storage timeout cannot turn this failed callback into send.
          _locallyUnsentIntentSha256 = intent.contentSha256;
          rethrow;
        }
      });
      clearCommit = commit;
      _emit();
      return commit;
    } catch (error) {
      queryError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  Future<pb.RuntimeTemporaryTargetRouteMutationResponse> changeTemporaryRoute(
      pb.ExecuteRequest command,
      {pb.RuntimeTemporaryTargetMatchScope? reviewedScope,
      reads.PathRef? reviewedPath,
      pb.RuntimeTemporaryTargetScopedContext? reviewedScopedContext,
      int reviewedDurationSeconds = 0,
      required String profileDisplayName,
      required bool Function() canSendReviewed}) async {
    final client = temporaryClient;
    if (!canCreate || client == null || !canSendReviewed()) {
      throw StateError(
          'temporary route review or operation storage unavailable');
    }
    final prepared = client.prepare(command);
    final intent = PendingTargetOperationView.temporaryRoute(
        command: prepared,
        reviewedScope: reviewedScope,
        reviewedPath: reviewedPath,
        reviewedScopedContext: reviewedScopedContext,
        reviewedDurationSeconds: reviewedDurationSeconds,
        profileDisplayName: _displayName(profileDisplayName));
    final revision = snapshot!.revision;
    busy = true;
    _locallyUnsentIntentSha256 = null;
    _clearResult();
    _emit();
    try {
      final commit =
          await client.sendPrepared(prepared, persistBeforeSend: (_) async {
        try {
          await _persist(intent, revision);
          if (_disposed || !canSendReviewed()) {
            throw StateError('temporary route review changed before send');
          }
        } catch (_) {
          _locallyUnsentIntentSha256 = intent.contentSha256;
          rethrow;
        }
      });
      temporaryCommit = commit.deepCopy()..freeze();
      _emit();
      return temporaryCommit!;
    } catch (error) {
      queryError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  Future<pb.RuntimePersistentRepairMutationResponse> changePersistentRepair(
      pb.ExecuteRequest command,
      {pb.RuntimePersistentRepairReview? reviewed,
      pb.RuntimeScopedPersistentRepairReview? scoped,
      Iterable<pb.RuntimePersistentRepairPriorityChange> priorityChanges =
          const [],
      required String profileDisplayName,
      required bool Function() canSendReviewed}) async {
    final client = persistentClient;
    if (!canCreate || client == null || !canSendReviewed()) {
      throw StateError(
          'persistent repair review or operation storage unavailable');
    }
    final prepared = client.prepare(command);
    final intent = PendingTargetOperationView.persistentRepair(
        command: prepared,
        reviewed: reviewed,
        scoped: scoped,
        priorityChanges: priorityChanges,
        profileDisplayName: _displayName(profileDisplayName));
    final revision = snapshot!.revision;
    busy = true;
    _locallyUnsentIntentSha256 = null;
    _clearResult();
    _emit();
    try {
      final commit =
          await client.sendPrepared(prepared, persistBeforeSend: (_) async {
        try {
          await _persist(intent, revision);
          if (_disposed || !canSendReviewed()) {
            throw StateError('persistent repair review changed before send');
          }
        } catch (_) {
          _locallyUnsentIntentSha256 = intent.contentSha256;
          rethrow;
        }
      });
      persistentCommit = commit.deepCopy()..freeze();
      _emit();
      return persistentCommit!;
    } catch (error) {
      queryError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  Future<reads.RuntimeMutationResponse> deleteRepairInput(
      pb.DeleteProfileRepairInputRequest command,
      {required pb.ProfileRepairInput input,
      required String profileDisplayName,
      required bool Function() canSendReviewed}) async {
    final client = repairInputs;
    if (!canCreate || client == null || !canSendReviewed()) {
      throw StateError('restored repair input review or storage unavailable');
    }
    final prepared = client.prepare(command);
    final intent = PendingTargetOperationView.repairInputDelete(
        command: prepared,
        input: input,
        profileDisplayName: _displayName(profileDisplayName));
    final revision = snapshot!.revision;
    busy = true;
    _locallyUnsentIntentSha256 = null;
    _clearResult();
    _emit();
    try {
      final commit =
          await client.sendPrepared(prepared, persistBeforeSend: () async {
        try {
          await _persist(intent, revision);
          if (_disposed || !canSendReviewed()) {
            throw StateError('restored repair input changed before send');
          }
        } catch (_) {
          _locallyUnsentIntentSha256 = intent.contentSha256;
          rethrow;
        }
      });
      repairInputCommit = commit.deepCopy()..freeze();
      _emit();
      return repairInputCommit!;
    } catch (error) {
      queryError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  /// OP226's mandatory persistBeforeBegin callback uses this method. The
  /// caller must not invoke Begin after this callback throws.
  Future<void> persistVerificationBeforeBegin(
      TargetVerificationCommandView command,
      {String profileDisplayName = ''}) async {
    if (!canCreate) {
      throw StateError('resolve the pending operation before verification');
    }
    final revision = snapshot!.revision;
    final intent = PendingTargetOperationView.verification(
        command: command,
        createdUnixMs: DateTime.now().millisecondsSinceEpoch,
        profileDisplayName: _displayName(profileDisplayName));
    busy = true;
    _emit();
    try {
      await _persist(intent, revision);
    } catch (_) {
      // A failed mandatory callback cannot have reached OP226 Begin, even
      // when the atomic store rename succeeded but its reply was lost.
      _locallyUnsentIntentSha256 = intent.contentSha256;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  void recordVerificationNotSent(TargetVerificationCommandView command) {
    final intent = pending;
    if (intent != null &&
        intent.isVerification &&
        intent.verificationCommand.facts == command.facts) {
      _locallyUnsentIntentSha256 = intent.contentSha256;
      _emit();
    }
  }

  void recordVerificationReceipt(TargetVerificationCommandView command,
      TargetVerificationReceiptView receipt) {
    final intent = pending;
    if (intent == null ||
        !intent.isVerification ||
        intent.verificationCommand.facts != command.facts ||
        receipt.facts.ticket != command.facts.ticket) {
      return;
    }
    // A delayed initial running reply cannot overwrite an already observed
    // immutable terminal receipt for the same native ticket.
    if (verificationReceipt?.terminal == true && !receipt.terminal) return;
    verificationReceipt = receipt;
    queryError = null;
    _emit();
  }

  bool isReviewedIntent(TargetOperationIntentSnapshotView reviewed) =>
      reviewed.intent != null &&
      snapshot?.revision == reviewed.revision &&
      pending?.contentSha256 == reviewed.intent!.contentSha256;

  /// A terminal receipt, definitively expired/evicted Core reference, or
  /// process-local proof that the pre-send callback failed may be dismissed.
  /// Restored unknown/native not_found remains queryable.
  /// Removing this metadata does not cancel a request or assert success.
  Future<void> dismissReviewed(
      TargetOperationIntentSnapshotView reviewed) async {
    if (!canDismiss || !isReviewedIntent(reviewed)) {
      throw StateError('pending result changed; inspect it again');
    }
    busy = true;
    _emit();
    try {
      snapshot = await store!.delete(reviewed);
      _locallyUnsentIntentSha256 = null;
      _clearResult();
      storageError = null;
    } catch (error) {
      storageError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  /// Called only after the UI explicitly confirms an unconfirmed outcome.
  /// Deletes the exact metadata snapshot, without cancelling or replaying work.
  Future<void> endUnconfirmedReviewed(
      TargetOperationIntentSnapshotView reviewed) async {
    if (!canEndUnconfirmed || !isReviewedIntent(reviewed)) {
      throw StateError('unconfirmed operation changed; inspect it again');
    }
    busy = true;
    _emit();
    try {
      snapshot = await store!.delete(reviewed);
      _locallyUnsentIntentSha256 = null;
      _clearResult();
      storageError = null;
    } catch (error) {
      storageError = error;
      rethrow;
    } finally {
      busy = false;
      _emit();
    }
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }

  String _displayName(String value) {
    final out = StringBuffer();
    var bytes = 0;
    for (final rune in value.runes) {
      final character = rune < 32 || rune >= 127 && rune <= 159
          ? ' '
          : String.fromCharCode(rune);
      final length = utf8.encode(character).length;
      if (bytes + length > 160) break;
      out.write(character);
      bytes += length;
    }
    return out.toString().trim();
  }
}

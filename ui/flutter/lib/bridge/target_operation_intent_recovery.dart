import 'target_operation_intent_models.dart';
import 'target_evidence_models.dart';
import 'control_v1_enhancement_target_cache.dart';
import 'control_v1_target_transfer_control.dart';
import 'control_v1_enhancement_grants.dart';
import 'target_verification_models.dart';
import 'control_v1_temporary_target_mutations.dart';
import 'control_v1_persistent_repair_mutations.dart';
import 'gen/netpilot/v1/control.pb.dart' as pb;

class TargetOperationRecoveryView {
  const TargetOperationRecoveryView(this.snapshot,
      {this.clearStatus,
      this.verificationReceipt,
      this.temporaryStatus,
      this.persistentStatus,
      this.enhancementCacheStatus,
      this.enhancementGrantStatus,
      this.transferControlStatus,
      this.queryError});
  final TargetOperationIntentSnapshotView snapshot;
  final TargetClearStatusView? clearStatus;
  final TargetVerificationReceiptView? verificationReceipt;
  final Object? queryError;
  final pb.QueryMutationResponse? temporaryStatus;
  final pb.QueryMutationResponse? persistentStatus;
  final pb.QueryMutationResponse? enhancementCacheStatus;
  final pb.QueryMutationResponse? enhancementGrantStatus;
  final pb.QueryMutationResponse? transferControlStatus;
}

/// Startup recovery performs one exact historical query. Neither not_found,
/// expiry nor an unavailable current owner authorizes resending or deletion.
/// UI confirmation and conditional deletion remain separate actions.
Future<TargetOperationRecoveryView> recoverPendingTargetOperation({
  required TargetOperationIntentClientPort store,
  required TargetEvidenceClientPort clearClient,
  required TargetVerificationClientPort verificationClient,
  TemporaryTargetMutationClientPort? temporaryClient,
  PersistentRepairMutationClientPort? persistentClient,
  EnhancementTargetCacheClientPort? enhancementCacheClient,
  EnhancementGrantClientPort? enhancementGrantClient,
  TargetTransferControlClientPort? transferControlClient,
}) async {
  final snapshot = await store.read();
  final intent = snapshot.intent;
  if (intent == null) return TargetOperationRecoveryView(snapshot);
  try {
    if (intent.isTransferControl) {
      if (transferControlClient == null) {
        throw StateError('target transfer control recovery unavailable');
      }
      return TargetOperationRecoveryView(snapshot,
          transferControlStatus:
              await transferControlClient.query(intent.transferControlCommand));
    }
    if (intent.isEnhancementGrant) {
      if (enhancementGrantClient == null) {
        throw StateError('permission recovery unavailable');
      }
      return TargetOperationRecoveryView(snapshot,
          enhancementGrantStatus: await enhancementGrantClient
              .query(intent.enhancementGrantCommand));
    }
    if (intent.isEnhancementCache) {
      if (enhancementCacheClient == null) {
        throw StateError('scoped cache recovery unavailable');
      }
      return TargetOperationRecoveryView(snapshot,
          enhancementCacheStatus: await enhancementCacheClient
              .query(intent.enhancementCacheCommand));
    }
    if (intent.isClear) {
      return TargetOperationRecoveryView(snapshot,
          clearStatus: await clearClient.queryClear(
              intent.clearCommand, intent.clearHandle));
    }
    if (intent.isTemporaryRoute) {
      if (temporaryClient == null) {
        throw StateError('temporary route recovery unavailable');
      }
      return TargetOperationRecoveryView(snapshot,
          temporaryStatus:
              await temporaryClient.query(intent.temporaryCommand));
    }
    if (intent.isPersistentRepair) {
      if (persistentClient == null) {
        throw StateError('persistent repair recovery unavailable');
      }
      return TargetOperationRecoveryView(snapshot,
          persistentStatus:
              await persistentClient.query(intent.persistentCommand));
    }
    return TargetOperationRecoveryView(snapshot,
        verificationReceipt:
            await verificationClient.query(intent.verificationCommand));
  } catch (error) {
    return TargetOperationRecoveryView(snapshot, queryError: error);
  }
}

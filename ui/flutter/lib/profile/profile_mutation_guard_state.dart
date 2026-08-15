import '../app_operation_state.dart';

class ProfileMutationGuardUpdate {
  const ProfileMutationGuardUpdate({
    required this.allowed,
    required this.operation,
    this.dismissNotice = false,
  });

  final bool allowed;
  final UiOperationState operation;
  final bool dismissNotice;
}

ProfileMutationGuardUpdate profileMutationGuardUpdate({
  required bool blocked,
  required UiOperationState current,
}) {
  if (!blocked) {
    return ProfileMutationGuardUpdate(
      allowed: true,
      operation: current,
    );
  }
  return ProfileMutationGuardUpdate(
    allowed: false,
    operation: current.showNotice(
      const UiMessage(UiMessageKind.profileSwitchBlocked),
    ),
    dismissNotice: true,
  );
}

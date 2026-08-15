import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/profile/profile_mutation_guard_state.dart';

void main() {
  test('allows profile mutation without changing operation state', () {
    final current = const UiOperationState.idle().showNotice(
      UiMessage.text('keep'),
    );

    final update = profileMutationGuardUpdate(
      blocked: false,
      current: current,
    );

    expect(update.allowed, isTrue);
    expect(update.operation, same(current));
    expect(update.dismissNotice, isFalse);
  });

  test('blocks profile mutation with localized structured notice', () {
    final update = profileMutationGuardUpdate(
      blocked: true,
      current: const UiOperationState.idle(),
    );

    expect(update.allowed, isFalse);
    expect(update.operation.notice?.kind, UiMessageKind.profileSwitchBlocked);
    expect(
      update.operation.notice?.text(const AppStrings(AppLanguage.zh)),
      'VPN 运行或启动处理中，停止后再切换配置。',
    );
    expect(
      update.operation.notice?.text(const AppStrings(AppLanguage.en)),
      'Stop the VPN before switching profiles.',
    );
    expect(update.dismissNotice, isTrue);
  });
}

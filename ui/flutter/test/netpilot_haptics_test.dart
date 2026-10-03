import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/design/netpilot_haptics.dart';

void main() {
  final binding = TestWidgetsFlutterBinding.ensureInitialized();
  final messenger = binding.defaultBinaryMessenger;

  tearDown(() {
    messenger.setMockMethodCallHandler(SystemChannels.platform, null);
  });

  test('the host test platform skips feedback', () async {
    final calls = <MethodCall>[];
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      calls.add(call);
      return null;
    });
    const haptics = NetPilotHaptics();
    await haptics.selectionClick();
    await haptics.lightImpact();
    await haptics.mediumImpact();
    expect(calls, isEmpty);
  });

  test('Android plays each requested feedback type', () async {
    final calls = <MethodCall>[];
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      calls.add(call);
      return null;
    });
    const haptics = NetPilotHaptics.forTesting(isAndroid: true);
    await haptics.selectionClick();
    await haptics.lightImpact();
    await haptics.mediumImpact();
    expect(calls.map((call) => call.method),
        everyElement('HapticFeedback.vibrate'));
    expect(calls.map((call) => call.arguments), [
      'HapticFeedbackType.selectionClick',
      'HapticFeedbackType.lightImpact',
      'HapticFeedbackType.mediumImpact',
    ]);
  });

  test('a rejecting or missing platform handler is safe', () async {
    const haptics = NetPilotHaptics.forTesting(isAndroid: true);
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      throw PlatformException(code: 'feedback-unavailable');
    });
    await expectLater(haptics.lightImpact(), completes);

    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      throw MissingPluginException();
    });
    await expectLater(haptics.mediumImpact(), completes);
  });
}

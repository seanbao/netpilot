import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/system_diagnostics.dart';

void main() {
  test('classifies vendor stop process exits as relevant but not failures', () {
    expect(
      processExitLooksRelevant(
        reason: 'other',
        description: '[UNKNOWN] stop app.netpilot.android due to o-stop(40)',
      ),
      isTrue,
    );
    expect(
      processExitLooksRelevant(
        reason: 'other',
        description: '[UNKNOWN] o-kill(40)',
      ),
      isTrue,
    );
    expect(processExitLooksLikeFailure('other'), isFalse);
  });

  test('classifies crash and ANR exits as failures', () {
    expect(
      processExitLooksRelevant(reason: 'anr', description: ''),
      isTrue,
    );
    expect(processExitLooksLikeFailure('anr'), isTrue);
    expect(processExitLooksLikeFailure('crash_native'), isTrue);
  });

  test('does not treat unrelated other exits as relevant', () {
    expect(
      processExitLooksRelevant(reason: 'other', description: 'normal trim'),
      isFalse,
    );
  });

  test('detects Flutter window teardown watchdog stacks', () {
    expect(
      watchdogStackLooksLikeWindowTeardown(
        'io.flutter.embedding.engine.FlutterJNI.nativeSurfaceDestroyed | '
        'android.view.SurfaceView.notifySurfaceDestroyed | '
        'android.view.WindowManagerGlobal.setStoppedState',
      ),
      isTrue,
    );
    expect(
      watchdogStackLooksLikeWindowTeardown(
        'app.netpilot.android.MainActivity.runDiagnosticsCallAsync',
      ),
      isFalse,
    );
  });
}

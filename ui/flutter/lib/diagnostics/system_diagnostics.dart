const relevantProcessExitReasons = {
  'anr',
  'crash',
  'crash_native',
  'excessive_resource_usage',
  'low_memory',
  'dependency_died',
  'initialization_failure',
  'signaled',
  'unknown',
};

const errorProcessExitReasons = {
  'anr',
  'crash',
  'crash_native',
  'initialization_failure',
};

bool processExitLooksRelevant({
  required String reason,
  required String description,
}) {
  return relevantProcessExitReasons.contains(reason) ||
      processExitLooksLikeVendorStop(
        reason: reason,
        description: description,
      );
}

bool processExitLooksLikeVendorStop({
  required String reason,
  required String description,
}) {
  if (reason != 'other') {
    return false;
  }
  final value = description.toLowerCase();
  return value.contains('o-stop') ||
      value.contains('o-kill') ||
      value.contains('stop app') ||
      value.contains('force stop') ||
      value.contains('kill background');
}

bool processExitLooksLikeFailure(String reason) {
  return errorProcessExitReasons.contains(reason);
}

bool watchdogStackLooksLikeWindowTeardown(String stack) {
  final value = stack.toLowerCase();
  return value.contains('surfacedestroyed') ||
      value.contains('nativesurfacedestroyed') ||
      value.contains('setwindowstopped') ||
      value.contains('notify surfacedestroyed') ||
      value.contains('windowmanagerglobal.setstoppedstate');
}

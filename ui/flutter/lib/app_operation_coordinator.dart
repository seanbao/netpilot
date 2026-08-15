import 'dart:async';

import 'app_operation_state.dart';

typedef AppOperationTimerFactory = Timer Function(
  Duration duration,
  void Function() callback,
);

typedef AppOperationNoticeDismissed = void Function(UiOperationState state);

class AppOperationCoordinator {
  AppOperationCoordinator({
    UiOperationState initialState = const UiOperationState.idle(),
    Duration noticeDismissDelay = const Duration(seconds: 4),
    AppOperationTimerFactory? timerFactory,
  })  : _state = initialState,
        _noticeDismissDelay = noticeDismissDelay,
        _timerFactory =
            timerFactory ?? ((duration, callback) => Timer(duration, callback));

  final Duration _noticeDismissDelay;
  final AppOperationTimerFactory _timerFactory;

  UiOperationState _state;
  Timer? _noticeDismissTimer;
  int _noticeGeneration = 0;
  bool _disposed = false;

  UiOperationState get state => _state;

  UiOperationState replaceState(UiOperationState value) {
    if (!identical(_state.notice, value.notice)) {
      cancelNoticeDismiss();
    }
    _state = value;
    return _state;
  }

  int get noticeGeneration => _noticeGeneration;

  UiOperationState begin({String busyPhase = 'action'}) {
    cancelNoticeDismiss();
    _state = _state.begin(busyPhase: busyPhase);
    return _state;
  }

  UiOperationState showBridgeError(Object error) {
    _state = _state.showBridgeError(error);
    return _state;
  }

  UiOperationState complete() {
    _state = _state.complete();
    return _state;
  }

  void cancelNoticeDismiss() {
    _noticeDismissTimer?.cancel();
    _noticeDismissTimer = null;
    _noticeGeneration++;
  }

  void scheduleNoticeDismiss({
    required AppOperationNoticeDismissed onDismissed,
  }) {
    _noticeDismissTimer?.cancel();
    _noticeDismissTimer = null;
    final generation = ++_noticeGeneration;
    if (_state.notice == null) {
      return;
    }
    _noticeDismissTimer = _timerFactory(_noticeDismissDelay, () {
      if (_disposed ||
          generation != _noticeGeneration ||
          _state.notice == null) {
        return;
      }
      _noticeDismissTimer = null;
      _state = _state.clearNotice();
      onDismissed(_state);
    });
  }

  void dispose() {
    _disposed = true;
    _noticeDismissTimer?.cancel();
    _noticeDismissTimer = null;
  }
}

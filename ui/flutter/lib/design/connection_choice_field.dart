import 'package:flutter/material.dart';

import '../app_strings.dart';
import 'connection_controls.dart';

/// A typed selection without a second controller or an implicit submission.
class ConnectionChoiceOption<T extends Object> {
  const ConnectionChoiceOption(
      {required this.value, required this.child, this.enabled = true});

  final T value;
  final Widget child;
  final bool enabled;
}

bool _sameChoiceOptions<T extends Object>(
    List<ConnectionChoiceOption<T>> before,
    List<ConnectionChoiceOption<T>> after) {
  if (before.length != after.length) return false;
  for (var index = 0; index < before.length; index++) {
    if (before[index].value != after[index].value ||
        before[index].enabled != after[index].enabled) {
      return false;
    }
  }
  return true;
}

/// Captures the originating scope before opening the next Navigator route.
/// Cancel/Back/barrier dismissal return null and never invoke a change callback.
Future<T?> showConnectionChoice<T extends Object>({
  required BuildContext context,
  required Widget title,
  required List<ConnectionChoiceOption<T>> items,
  T? selectedValue,
  ConnectionControlsBuilder? connectionControlsBuilder,
}) {
  final controls =
      connectionControlsBuilder ?? ConnectionControlsScope.maybeOf(context);
  final cancel = context.t.cancel;
  return showDialog<T>(
      context: context,
      builder: (dialogContext) => connectionAwareDialog(dialogContext,
          controlsBuilder: controls,
          child: SimpleDialog(title: title, children: [
            for (final item in items)
              Semantics(
                  selected: item.value == selectedValue,
                  enabled: item.enabled,
                  child: SimpleDialogOption(
                      onPressed: item.enabled
                          ? () => Navigator.pop(dialogContext, item.value)
                          : null,
                      child: Row(children: [
                        Expanded(child: item.child),
                        if (item.value == selectedValue)
                          const Padding(
                              padding: EdgeInsetsDirectional.only(start: 12),
                              child: Icon(Icons.check, size: 20)),
                      ]))),
            SimpleDialogOption(
                onPressed: () => Navigator.pop(dialogContext),
                child: Text(cancel)),
          ])));
}

/// The existing form value and validation remain separate from opening a choice.
/// The foreground dialog owns the live cancel/Stop/recovery controls.
class ConnectionChoiceField<T extends Object> extends FormField<T> {
  ConnectionChoiceField({
    super.key,
    super.initialValue,
    required this.items,
    required this.decoration,
    required this.onChanged,
    this.selectionAuthority,
    this.isSelectionCurrent,
    this.connectionControlsBuilder,
    super.validator,
    super.onSaved,
    super.autovalidateMode,
  })  : assert(items.map((item) => item.value).toSet().length == items.length),
        super(
            enabled: onChanged != null && items.any((item) => item.enabled),
            builder: (field) =>
                (field as _ConnectionChoiceFieldState<T>)._buildField());

  final List<ConnectionChoiceOption<T>> items;
  final InputDecoration decoration;
  final ValueChanged<T?>? onChanged;

  /// A stable, value-equal owner/input revision, not a callback or widget identity.
  final Object? selectionAuthority;
  final bool Function()? isSelectionCurrent;
  final ConnectionControlsBuilder? connectionControlsBuilder;

  @override
  FormFieldState<T> createState() => _ConnectionChoiceFieldState<T>();
}

class _ConnectionChoiceFieldState<T extends Object> extends FormFieldState<T> {
  bool _opening = false;
  bool _focused = false;
  int _selectionEpoch = 0;

  @override
  ConnectionChoiceField<T> get widget =>
      super.widget as ConnectionChoiceField<T>;

  @override
  void didUpdateWidget(covariant ConnectionChoiceField<T> oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.selectionAuthority != widget.selectionAuthority ||
        oldWidget.enabled != widget.enabled ||
        oldWidget.initialValue != widget.initialValue ||
        !_sameChoiceOptions(oldWidget.items, widget.items)) {
      _selectionEpoch++;
    }
    if (oldWidget.initialValue != widget.initialValue) {
      setValue(widget.initialValue);
    }
  }

  @override
  void didChange(T? value) {
    if (value != this.value) _selectionEpoch++;
    super.didChange(value);
    widget.onChanged?.call(value);
  }

  @override
  void reset() {
    _selectionEpoch++;
    super.reset();
    widget.onChanged?.call(value);
  }

  Future<void> _choose() async {
    if (_opening || !widget.enabled) return;
    final epoch = _selectionEpoch;
    final isCurrent = widget.isSelectionCurrent;
    if (isCurrent?.call() == false) return;
    setState(() => _opening = true);
    try {
      final selected = await showConnectionChoice<T>(
          context: context,
          title: Text(widget.decoration.labelText ?? ''),
          items: widget.items,
          selectedValue: value,
          connectionControlsBuilder: widget.connectionControlsBuilder);
      if (!mounted ||
          epoch != _selectionEpoch ||
          isCurrent?.call() == false ||
          selected == null ||
          !widget.enabled ||
          !widget.items.any((item) => item.enabled && item.value == selected)) {
        return;
      }
      didChange(selected);
    } finally {
      if (mounted) setState(() => _opening = false);
    }
  }

  Widget _buildField() {
    final selected =
        widget.items.where((item) => item.value == value).firstOrNull;
    return Semantics(
        button: true,
        enabled: widget.enabled,
        child: InkWell(
            onTap: widget.enabled ? _choose : null,
            onFocusChange: (focused) => setState(() => _focused = focused),
            child: ConstrainedBox(
                constraints:
                    const BoxConstraints(minHeight: kMinInteractiveDimension),
                child: InputDecorator(
                    decoration: widget.decoration.copyWith(
                        enabled: widget.enabled, errorText: errorText),
                    isFocused: _focused,
                    isEmpty: selected == null,
                    child: ConstrainedBox(
                        constraints: const BoxConstraints(minHeight: 24),
                        child: Row(children: [
                          Expanded(
                              child:
                                  selected?.child ?? const SizedBox.shrink()),
                          const SizedBox(width: 8),
                          const Icon(Icons.arrow_drop_down),
                        ]))))));
  }
}

/// A compact action chooser using the same foreground route as form choices.
class ConnectionChoiceActionButton<T extends Object> extends StatefulWidget {
  const ConnectionChoiceActionButton({
    super.key,
    required this.tooltip,
    required this.items,
    required this.onSelected,
    this.selectionAuthority,
    this.isSelectionCurrent,
    this.enabled = true,
    this.icon = const Icon(Icons.more_vert),
    this.connectionControlsBuilder,
  });

  final String tooltip;
  final List<ConnectionChoiceOption<T>> items;
  final ValueChanged<T> onSelected;
  final Object? selectionAuthority;
  final bool Function()? isSelectionCurrent;
  final bool enabled;
  final Widget icon;
  final ConnectionControlsBuilder? connectionControlsBuilder;

  @override
  State<ConnectionChoiceActionButton<T>> createState() =>
      _ConnectionChoiceActionButtonState<T>();
}

class _ConnectionChoiceActionButtonState<T extends Object>
    extends State<ConnectionChoiceActionButton<T>> {
  bool _opening = false;
  int _selectionEpoch = 0;

  @override
  void didUpdateWidget(covariant ConnectionChoiceActionButton<T> oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.selectionAuthority != widget.selectionAuthority ||
        oldWidget.enabled != widget.enabled ||
        !_sameChoiceOptions(oldWidget.items, widget.items)) {
      _selectionEpoch++;
    }
  }

  Future<void> _choose() async {
    if (_opening || !widget.enabled) return;
    final epoch = _selectionEpoch;
    final isCurrent = widget.isSelectionCurrent;
    if (isCurrent?.call() == false) return;
    setState(() => _opening = true);
    try {
      final selected = await showConnectionChoice<T>(
          context: context,
          title: Text(widget.tooltip),
          items: widget.items,
          connectionControlsBuilder: widget.connectionControlsBuilder);
      if (!mounted ||
          epoch != _selectionEpoch ||
          isCurrent?.call() == false ||
          selected == null ||
          !widget.enabled ||
          !widget.items.any((item) => item.enabled && item.value == selected)) {
        return;
      }
      widget.onSelected(selected);
    } finally {
      if (mounted) setState(() => _opening = false);
    }
  }

  @override
  Widget build(BuildContext context) => IconButton(
      tooltip: widget.tooltip,
      onPressed: widget.enabled ? _choose : null,
      icon: widget.icon);
}

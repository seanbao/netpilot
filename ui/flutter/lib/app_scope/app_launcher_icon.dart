import 'package:flutter/material.dart';
import 'package:flutter/foundation.dart' show Uint8List;

typedef AppLauncherIconLoader = Future<Uint8List?> Function(String packageName,
    {int? uid});

class AppLauncherIcon extends StatefulWidget {
  const AppLauncherIcon({
    super.key,
    required this.packageName,
    this.uid,
    this.load,
    this.size = 24,
  });

  final String? packageName;
  final int? uid;
  final AppLauncherIconLoader? load;
  final double size;

  @override
  State<AppLauncherIcon> createState() => _AppLauncherIconState();
}

class _AppLauncherIconState extends State<AppLauncherIcon> {
  Future<Uint8List?>? _icon;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(AppLauncherIcon oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.packageName != widget.packageName ||
        oldWidget.uid != widget.uid ||
        oldWidget.load != widget.load) {
      _load();
    }
  }

  void _load() {
    final package = widget.packageName;
    _icon =
        package == null ? null : widget.load?.call(package, uid: widget.uid);
  }

  @override
  Widget build(BuildContext context) {
    final size = widget.size;
    final fallback = Icon(Icons.apps_outlined, size: size);
    return ExcludeSemantics(
      child: FutureBuilder<Uint8List?>(
        future: _icon,
        builder: (context, snapshot) {
          final bytes = snapshot.data;
          if (bytes == null ||
              snapshot.connectionState != ConnectionState.done) {
            return fallback;
          }
          return ClipRRect(
            borderRadius: BorderRadius.circular(6),
            child: Image.memory(bytes,
                width: size,
                height: size,
                fit: BoxFit.contain,
                errorBuilder: (_, __, ___) => fallback),
          );
        },
      ),
    );
  }
}

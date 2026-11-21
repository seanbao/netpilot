import 'package:flutter/material.dart';
import 'package:flutter/foundation.dart' show SynchronousFuture, Uint8List;

typedef AppLauncherIconLoader = Future<Uint8List?> Function(String packageName,
    {int? uid});

typedef _IconKey = (AppLauncherIconLoader, String, int?);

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

  static final _cache = <_IconKey, Uint8List>{};
  static final _inFlight = <_IconKey, Future<Uint8List?>>{};
  static int _generation = 0;

  static void clearCache() {
    _generation++;
    _cache.clear();
    _inFlight.clear();
  }

  static Future<Uint8List?> _fetch(
      AppLauncherIconLoader load, String package, int? uid) {
    final key = (load, package, uid);
    final cached = _cache.remove(key);
    if (cached != null) {
      _cache[key] = cached;
      return SynchronousFuture(cached);
    }
    return _inFlight.putIfAbsent(key, () {
      late final Future<Uint8List?> request;
      request = Future<Uint8List?>.microtask(() => load(package, uid: uid))
          .then((bytes) {
        if (bytes != null && identical(_inFlight[key], request)) {
          _cache[key] = bytes;
          if (_cache.length > 192) _cache.remove(_cache.keys.first);
        }
        return bytes;
      }).whenComplete(() {
        // A reload can start a new request for the same package before this one completes.
        if (identical(_inFlight[key], request)) _inFlight.remove(key);
      });
      return request;
    });
  }

  @override
  State<AppLauncherIcon> createState() => _AppLauncherIconState();
}

class _AppLauncherIconState extends State<AppLauncherIcon> {
  Future<Uint8List?>? _icon;
  late int _generation;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(AppLauncherIcon oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_generation != AppLauncherIcon._generation ||
        oldWidget.packageName != widget.packageName ||
        oldWidget.uid != widget.uid ||
        oldWidget.load != widget.load) {
      _load();
    }
  }

  void _load() {
    _generation = AppLauncherIcon._generation;
    final package = widget.packageName;
    final load = widget.load;
    _icon = package == null || load == null
        ? null
        : AppLauncherIcon._fetch(load, package, widget.uid);
  }

  @override
  Widget build(BuildContext context) {
    final size = widget.size;
    final fallback = Icon(Icons.apps_outlined, size: size);
    return ExcludeSemantics(
      child: RepaintBoundary(
          child: FutureBuilder<Uint8List?>(
        future: _icon,
        builder: (context, snapshot) {
          final bytes = snapshot.data;
          if (bytes == null ||
              snapshot.connectionState != ConnectionState.done) {
            return fallback;
          }
          final pixels =
              (size * MediaQuery.devicePixelRatioOf(context)).round();
          return ClipRRect(
            borderRadius: BorderRadius.circular(6),
            child: Image.memory(bytes,
                width: size,
                height: size,
                fit: BoxFit.contain,
                gaplessPlayback: true,
                cacheWidth: pixels,
                cacheHeight: pixels,
                filterQuality: FilterQuality.medium,
                errorBuilder: (_, __, ___) => fallback),
          );
        },
      )),
    );
  }
}

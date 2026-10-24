import 'dart:convert';
import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';

/// QR Code Model 2, byte mode, error correction M, versions 1–6.
class NetPilotQrMatrix {
  NetPilotQrMatrix._(this.version, this._modules);

  final int version;
  final List<List<bool>> _modules;

  int get size => _modules.length;
  bool isDark(int x, int y) => _modules[y][x];

  factory NetPilotQrMatrix.encode(String text) {
    final bytes = utf8.encode(text);
    final utf8Eci = bytes.any((byte) => byte >= 0x80);
    final headerBytes = utf8Eci ? 3 : 2;
    final index = _blockLayouts.indexWhere(
      (layout) =>
          bytes.length + headerBytes <= layout.blocks * layout.dataPerBlock,
    );
    if (index == -1) throw ArgumentError('QR data exceeds version 6 capacity');
    final (
      blocks: blocks,
      dataPerBlock: dataPerBlock,
      eccPerBlock: eccPerBlock
    ) = _blockLayouts[index];
    final version = index + 1;
    final codewords =
        _encodeCodewords(bytes, blocks, dataPerBlock, eccPerBlock, utf8Eci);
    final pattern = _QrPattern(version);
    return NetPilotQrMatrix._(version, pattern.placeData(codewords));
  }
}

// All blocks within one of these M-level versions have the same length.
const _blockLayouts = [
  (blocks: 1, dataPerBlock: 16, eccPerBlock: 10),
  (blocks: 1, dataPerBlock: 28, eccPerBlock: 16),
  (blocks: 1, dataPerBlock: 44, eccPerBlock: 26),
  (blocks: 2, dataPerBlock: 32, eccPerBlock: 18),
  (blocks: 2, dataPerBlock: 43, eccPerBlock: 24),
  (blocks: 4, dataPerBlock: 27, eccPerBlock: 16),
];

List<int> _encodeCodewords(
  List<int> bytes,
  int blocks,
  int dataPerBlock,
  int eccPerBlock,
  bool utf8Eci,
) {
  final capacity = blocks * dataPerBlock;
  final data = <int>[];
  if (utf8Eci) {
    // ECI (0111), assignment 26 (00011010), byte mode (0100), then the byte count.
    data.addAll([0x71, 0xa4, bytes.length, ...bytes]);
    if (data.length < capacity) data.add(0); // Terminator and byte alignment.
  } else {
    data.add(0x40 | (bytes.length >> 4));
    var highNibble = (bytes.length & 15) << 4;
    for (final byte in bytes) {
      data.add(highNibble | (byte >> 4));
      highNibble = (byte & 15) << 4;
    }
    data.add(highNibble);
  }
  for (var pad = 0; data.length < capacity; pad++) {
    data.add(pad.isEven ? 0xec : 0x11);
  }

  final generator = _reedSolomonGenerator(eccPerBlock);
  final errorCorrection = [
    for (var i = 0; i < blocks; i++)
      _reedSolomonRemainder(
          data.sublist(i * dataPerBlock, (i + 1) * dataPerBlock), generator),
  ];
  return [
    for (var i = 0; i < dataPerBlock; i++)
      for (var block = 0; block < blocks; block++)
        data[block * dataPerBlock + i],
    for (var i = 0; i < eccPerBlock; i++)
      for (final block in errorCorrection) block[i],
  ];
}

List<int> _reedSolomonGenerator(int degree) {
  var coefficients = [1];
  var root = 1;
  for (var i = 0; i < degree; i++) {
    final next = List<int>.filled(coefficients.length + 1, 0);
    for (var j = 0; j < coefficients.length; j++) {
      next[j] ^= coefficients[j];
      next[j + 1] ^= _gfMultiply(coefficients[j], root);
    }
    coefficients = next;
    root = _gfMultiply(root, 2);
  }
  return coefficients;
}

List<int> _reedSolomonRemainder(List<int> data, List<int> generator) {
  final dividend = [...data, ...List<int>.filled(generator.length - 1, 0)];
  for (var i = 0; i < data.length; i++) {
    final factor = dividend[i];
    if (factor == 0) continue;
    for (var j = 0; j < generator.length; j++) {
      dividend[i + j] ^= _gfMultiply(generator[j], factor);
    }
  }
  return dividend.sublist(data.length);
}

int _gfMultiply(int left, int right) {
  var product = 0;
  while (right != 0) {
    if (right.isOdd) product ^= left;
    right >>= 1;
    left <<= 1;
    if (left >= 256) left ^= 0x11d;
  }
  return product;
}

class _QrPattern {
  _QrPattern(int version) : size = 17 + 4 * version {
    _modules = List.generate(size, (_) => List.filled(size, false));
    _reserved = List.generate(size, (_) => List.filled(size, false));
    for (var i = 8; i < size - 8; i++) {
      _function(6, i, i.isEven);
      _function(i, 6, i.isEven);
    }
    _finder(3, 3);
    _finder(size - 4, 3);
    _finder(3, size - 4);
    if (version > 1) {
      final center = size - 7;
      for (var dy = -2; dy <= 2; dy++) {
        for (var dx = -2; dx <= 2; dx++) {
          _function(
              center + dx, center + dy, math.max(dx.abs(), dy.abs()) != 1);
        }
      }
    }
    _format(0, _function);
  }

  final int size;
  late final List<List<bool>> _modules;
  late final List<List<bool>> _reserved;

  void _function(int x, int y, bool dark) {
    _modules[y][x] = dark;
    _reserved[y][x] = true;
  }

  void _finder(int x, int y) {
    for (var dy = -4; dy <= 4; dy++) {
      for (var dx = -4; dx <= 4; dx++) {
        final px = x + dx;
        final py = y + dy;
        if (px < 0 || px >= size || py < 0 || py >= size) continue;
        final distance = math.max(dx.abs(), dy.abs());
        _function(px, py, distance != 2 && distance != 4);
      }
    }
  }

  void _format(int mask, void Function(int, int, bool) set) {
    // M is encoded as 00. BCH(15,5) protects the level and mask index.
    var remainder = mask << 10;
    for (var bit = 14; bit >= 10; bit--) {
      if (((remainder >> bit) & 1) != 0) remainder ^= 0x537 << (bit - 10);
    }
    final word = ((mask << 10) | remainder) ^ 0x5412;
    bool bitAt(int index) => ((word >> index) & 1) != 0;

    for (var i = 0; i <= 5; i++) {
      set(8, i, bitAt(i));
    }
    set(8, 7, bitAt(6));
    set(8, 8, bitAt(7));
    set(7, 8, bitAt(8));
    for (var i = 9; i <= 14; i++) {
      set(14 - i, 8, bitAt(i));
    }
    for (var i = 0; i <= 7; i++) {
      set(size - 1 - i, 8, bitAt(i));
    }
    for (var i = 8; i <= 14; i++) {
      set(8, size - 15 + i, bitAt(i));
    }
    set(8, size - 8, true);
  }

  List<List<bool>> placeData(List<int> codewords) {
    var index = 0;
    var upward = true;
    for (var right = size - 1; right > 0; right -= 2) {
      if (right == 6) right--; // Skip the vertical timing column.
      for (var step = 0; step < size; step++) {
        final y = upward ? size - 1 - step : step;
        for (var x = right; x >= right - 1; x--) {
          if (_reserved[y][x]) continue;
          if (index < codewords.length * 8) {
            _modules[y][x] =
                ((codewords[index ~/ 8] >> (7 - index % 8)) & 1) != 0;
          }
          index++;
        }
      }
      upward = !upward;
    }
    assert(index >= codewords.length * 8 && index < codewords.length * 8 + 8);

    var best = _withMask(0);
    var lowestPenalty = _penalty(best);
    for (var mask = 1; mask < 8; mask++) {
      final candidate = _withMask(mask);
      final penalty = _penalty(candidate);
      if (penalty < lowestPenalty) {
        best = candidate;
        lowestPenalty = penalty;
      }
    }
    return best;
  }

  List<List<bool>> _withMask(int mask) {
    final result = List.generate(size, (y) {
      return List.generate(size, (x) {
        return _modules[y][x] ^ (!_reserved[y][x] && _maskAt(mask, x, y));
      });
    });
    _format(mask, (x, y, dark) => result[y][x] = dark);
    return result;
  }

  bool _maskAt(int mask, int x, int y) => switch (mask) {
        0 => (x + y).isEven,
        1 => y.isEven,
        2 => x % 3 == 0,
        3 => (x + y) % 3 == 0,
        4 => (y ~/ 2 + x ~/ 3).isEven,
        5 => (x * y) % 2 + (x * y) % 3 == 0,
        6 => ((x * y) % 2 + (x * y) % 3).isEven,
        7 => ((x + y) % 2 + (x * y) % 3).isEven,
        _ => throw ArgumentError.value(mask),
      };

  int _penalty(List<List<bool>> modules) {
    var score = 0;
    var darkCount = 0;
    for (var y = 0; y < size; y++) {
      score += _linePenalty(modules[y]);
      score += _linePenalty([for (final row in modules) row[y]]);
      for (var x = 0; x < size; x++) {
        final dark = modules[y][x];
        if (dark) darkCount++;
        if (x > 0 &&
            y > 0 &&
            modules[y - 1][x - 1] == dark &&
            modules[y - 1][x] == dark &&
            modules[y][x - 1] == dark) {
          score += 3;
        }
      }
    }
    final total = size * size;
    return score + ((20 * darkCount - 10 * total).abs() ~/ total) * 10;
  }

  int _linePenalty(List<bool> line) {
    var score = 0;
    var run = 0;
    var previous = false;
    var window = 0;
    for (var i = 0; i < line.length; i++) {
      final dark = line[i];
      run = dark == previous ? run + 1 : 1;
      previous = dark;
      if (run == 5) score += 3;
      if (run > 5) score++;
      window = ((window << 1) | (dark ? 1 : 0)) & 0x7ff;
      if (i >= 10 && (window == 0x5d0 || window == 0x05d)) score += 40;
    }
    return score;
  }
}

class NetPilotQrCode extends StatelessWidget {
  const NetPilotQrCode({
    super.key,
    required this.matrix,
    required this.semanticLabel,
    this.dimension = 160,
  });

  final NetPilotQrMatrix matrix;
  final String semanticLabel;
  final double dimension;

  @override
  Widget build(BuildContext context) => Semantics(
        image: true,
        label: semanticLabel,
        child: RepaintBoundary(
          child: SizedBox.square(
            dimension: dimension,
            child: CustomPaint(
              painter:
                  _QrPainter(matrix, MediaQuery.devicePixelRatioOf(context)),
            ),
          ),
        ),
      );
}

class _QrPainter extends CustomPainter {
  const _QrPainter(this.matrix, this.pixelRatio);

  final NetPilotQrMatrix matrix;
  final double pixelRatio;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.drawRect(Offset.zero & size, Paint()..color = Colors.white);
    // Keep each module a whole number of physical pixels and leave at least
    // four white modules on every edge.
    final step = (size.shortestSide * pixelRatio / (matrix.size + 8)).floor() /
        pixelRatio;
    final origin = Offset(
      (size.width - matrix.size * step) / 2,
      (size.height - matrix.size * step) / 2,
    );
    final paint = Paint()
      ..color = NetPilotTheme.graphInk
      ..isAntiAlias = false;
    for (var y = 0; y < matrix.size; y++) {
      for (var x = 0; x < matrix.size; x++) {
        if (matrix.isDark(x, y)) {
          canvas.drawRect(
            Rect.fromLTWH(
                origin.dx + x * step, origin.dy + y * step, step, step),
            paint,
          );
        }
      }
    }
  }

  @override
  bool shouldRepaint(_QrPainter oldDelegate) =>
      oldDelegate.matrix != matrix || oldDelegate.pixelRatio != pixelRatio;
}

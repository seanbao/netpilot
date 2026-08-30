import 'dart:io';

import '../bridge/target_evidence_models.dart';

/// The destination from a pasted address. URL paths and query parameters do
/// not become part of a check. Core still validates the requested target.
class TargetAddressInput {
  const TargetAddressInput._(this.host, this.kind, this.port);

  final String host, kind;
  final int? port;

  static final _webUrl =
      RegExp(r'^(https?)://([^/?#]*)(?:[/?#]|$)', caseSensitive: false);
  static final _bracketed = RegExp(r'^\[([^\[\]]+)\](?::([0-9]+))?$');
  static final _hostPort = RegExp(r'^([^:\s]+)(?::|\s+)([0-9]+)$');
  static final _domainLabel = RegExp(r'^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$');
  static final _numericHost = RegExp(r'^[0-9.]+$');

  static TargetAddressInput? parse(String input) {
    final value = input.trim();
    if (RegExp(r'[\x00-\x1f\x7f]').hasMatch(value)) return null;
    final url = _webUrl.firstMatch(value);
    final authority = url?[2] ?? value;
    if (url != null && RegExp(r'[@\s\\]').hasMatch(authority)) return null;

    final bracketed = _bracketed.firstMatch(authority);
    final endpoint = bracketed ?? _hostPort.firstMatch(authority);
    final rawHost = endpoint?[1] ?? authority;
    final portText = endpoint?[2];
    final int? port;
    if (portText != null) {
      port = int.tryParse(portText);
      if (port == null || port < 1 || port > 65535) return null;
    } else if (url != null) {
      port = url[1]!.toLowerCase() == 'https' ? 443 : 80;
    } else {
      port = null;
    }

    final ip = InternetAddress.tryParse(rawHost);
    if (ip?.type == InternetAddressType.IPv6) {
      if (url != null && bracketed == null) return null;
      final bytes = ip!.rawAddress;
      // Core stores IPv4-mapped addresses under their IPv4 identity.
      if (bytes.take(10).every((byte) => byte == 0) &&
          bytes[10] == 255 &&
          bytes[11] == 255) {
        return TargetAddressInput._(bytes.skip(12).join('.'), 'ipv4', port);
      }
      final address = InternetAddress.fromRawAddress(bytes).address;
      // Some platforms format IPv4-compatible IPv6 in mixed notation. Core
      // keeps these addresses in IPv6 hexadecimal form.
      final host = address.contains('.')
          ? '::${((bytes[12] << 8) | bytes[13]).toRadixString(16)}:'
              '${((bytes[14] << 8) | bytes[15]).toRadixString(16)}'
          : address;
      return TargetAddressInput._(host, 'ipv6', port);
    }
    if (bracketed != null) return null;
    if (ip != null) return TargetAddressInput._(ip.address, 'ipv4', port);

    var host = rawHost.toLowerCase();
    if (host.endsWith('.')) host = host.substring(0, host.length - 1);
    if (host.length > 253 ||
        _numericHost.hasMatch(host) ||
        !host.split('.').every(_domainLabel.hasMatch)) {
      return null;
    }
    return TargetAddressInput._(host, 'domain', port);
  }

  TargetIdentityView tcpTarget(int port) => target(port, protocol: 'tcp');

  TargetIdentityView target(int port, {required String protocol}) =>
      TargetIdentityView(
          kind: kind,
          value: host,
          port: port,
          protocol: protocol,
          family: kind == 'domain' ? 'any' : kind);
}

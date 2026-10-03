import 'dart:convert';

final _invalidUrlCharacter = RegExp(r'[\s\x00-\x1f\x7f\\]|%(?![\da-fA-F]{2})');
final _safeHost = RegExp(r'^[a-zA-Z0-9.-]+$');
final _safeIpv6Host = RegExp(r'^[a-fA-F0-9:.]+$');

/// Validates a proposed form value. Fetching still uses the subscription
/// client's HTTPS and network policy when the user taps Download.
Uri? subscriptionPrefillUri(String text) {
  const maxBytes = 4096;
  if (text.length > maxBytes ||
      utf8.encode(text).length > maxBytes ||
      _invalidUrlCharacter.hasMatch(text)) {
    return null;
  }
  final uri = Uri.tryParse(text);
  if (uri == null ||
      (uri.scheme != 'https' && uri.scheme != 'http') ||
      !uri.hasAuthority ||
      uri.authority.contains('@') ||
      uri.hasFragment ||
      (uri.hasPort && (uri.port < 1 || uri.port > 65535))) {
    return null;
  }
  final host = uri.host;
  final safeHost = host.contains(':') ? _safeIpv6Host : _safeHost;
  return safeHost.hasMatch(host) ? uri : null;
}

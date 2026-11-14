import 'dart:convert';

final _invalidUrlCharacter =
    RegExp(r'[\s\x00-\x1f\x7f-\x9f\\"<>^`{|}]|%(?![\da-fA-F]{2})');
final _authority = RegExp(r'^https?://([^/?#]+)', caseSensitive: false);
final _safeHost = RegExp(
    r'^[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?)*\.?$');
final _safeIpv6Host = RegExp(r'^[a-fA-F0-9:.]+$');

bool hasInvalidHandoffUriCharacters(String value) =>
    _invalidUrlCharacter.hasMatch(value);

/// Validates a proposed form value. Fetching still uses the subscription
/// client's HTTPS and network policy when the user taps Download.
Uri? subscriptionPrefillUri(String text) {
  const maxBytes = 4096;
  if (text.length > maxBytes ||
      utf8.encode(text).length > maxBytes ||
      _invalidUrlCharacter.hasMatch(text)) {
    return null;
  }
  // Uri normalizes empty user info and ports. Check the original authority
  // before that normalization, as the Android install-link parser does.
  final authority = _authority.firstMatch(text)?.group(1);
  if (authority == null ||
      authority.contains('@') ||
      authority.contains('%') ||
      authority.endsWith(':')) {
    return null;
  }
  try {
    final uri = Uri.tryParse(text);
    if (uri == null ||
        (uri.scheme != 'https' && uri.scheme != 'http') ||
        !uri.hasAuthority ||
        uri.authority.contains('@') ||
        uri.hasFragment ||
        uri.port < 1 ||
        uri.port > 65535) {
      return null;
    }
    final host = uri.host;
    final safeHost = host.contains(':') ? _safeIpv6Host : _safeHost;
    return safeHost.hasMatch(host) ? uri : null;
  } on FormatException {
    return null;
  }
}

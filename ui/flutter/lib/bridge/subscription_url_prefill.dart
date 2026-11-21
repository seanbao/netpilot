import 'dart:convert';

typedef SubscriptionPrefillCandidate = ({String url, String? suggestedName});

const maxSubscriptionPrefillInputLength = 16 * 1024;
final _installLink = RegExp(r'^([a-zA-Z]+)://install-config/?\?([^#]+)$');
final _nonAscii = RegExp(r'[^\x00-\x7f]+');
final _invalidName = RegExp(r'[\x00-\x1f\x7f-\x9f\u2028\u2029\ufffd]');
final _invalidUrlCharacter =
    RegExp(r'[\s\x00-\x1f\x7f-\x9f\\"<>^`{|}]|%(?![\da-fA-F]{2})');
final _authority = RegExp(r'^https?://([^/?#]+)', caseSensitive: false);
final _safeHost = RegExp(
    r'^[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?)*\.?$');
final _safeIpv6Host = RegExp(r'^[a-fA-F0-9:.]+$');

bool hasInvalidHandoffUriCharacters(String value) =>
    _invalidUrlCharacter.hasMatch(value);

/// Extracts editable form values while preserving the subscription token.
SubscriptionPrefillCandidate? parseSubscriptionPrefillInput(String raw) {
  if (raw.length > maxSubscriptionPrefillInputLength) return null;
  final text = raw.trim();
  if (subscriptionPrefillUri(text) != null) {
    return (url: text, suggestedName: null);
  }
  return parseInstallLinkPrefillInput(raw);
}

SubscriptionPrefillCandidate? parseInstallLinkPrefillInput(String raw) {
  if (raw.length > maxSubscriptionPrefillInputLength) return null;
  final text = raw.trim();
  if (hasInvalidHandoffUriCharacters(text)) return null;
  final match = _installLink.firstMatch(text);
  if (match == null) return null;
  final scheme = match[1]!.toLowerCase();
  if (scheme != 'clash' && scheme != 'netpilot') return null;

  final fields = match[2]!.split('&');
  String? parameter(String key) {
    final field = fields
        .where((field) => field == key || field.startsWith('$key='))
        .singleOrNull;
    if (field == null || field == key) return null;
    // decodeComponent preserves '+'. Encode literal Unicode before decoding
    // mixed escaped/unescaped input, and split only on the outer delimiters.
    final encoded = field
        .substring(key.length + 1)
        .replaceAllMapped(_nonAscii, (match) => Uri.encodeComponent(match[0]!));
    try {
      return Uri.decodeComponent(encoded);
    } on FormatException {
      return null;
    }
  }

  final url = parameter('url');
  if (url == null ||
      url.contains('\ufffd') ||
      subscriptionPrefillUri(url) == null) {
    return null;
  }
  final rawName = parameter('name');
  final name =
      rawName == null || _invalidName.hasMatch(rawName) ? '' : rawName.trim();
  return (
    url: url,
    suggestedName:
        name.isNotEmpty && utf8.encode(name).length <= 256 ? name : null,
  );
}

/// Validates a proposed form value. Fetching still uses the subscription
/// client's HTTPS and network policy when the user taps Download.
Uri? subscriptionPrefillUri(String text,
    {bool allowInternationalHost = false}) {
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
    if (safeHost.hasMatch(host)) return uri;
    // Dart percent-encodes Unicode in Uri.host. Validate the literal labels
    // from the original authority, keeping ASCII punctuation checks intact.
    final literalHost = authority.split(':').first;
    if (allowInternationalHost &&
        _nonAscii.hasMatch(literalHost) &&
        _safeHost.hasMatch(literalHost.replaceAll(_nonAscii, 'x'))) {
      return uri;
    }
    return null;
  } on FormatException {
    return null;
  }
}

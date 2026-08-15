List<String> domainFilterTerms(String value) {
  final out = <String>[];
  void add(String term) {
    final normalized = term.trim().toLowerCase();
    if (normalized.isNotEmpty && !out.contains(normalized)) {
      out.add(normalized);
    }
  }

  final raw = value.trim();
  add(raw);
  add(domainFilterHost(raw));
  return out;
}

bool isKeywordDomainQuery(String value) {
  final host = value.trim();
  if (host.isEmpty) {
    return false;
  }
  if (RegExp(r'^\d{1,3}(\.\d{1,3}){3}$').hasMatch(host)) {
    return false;
  }
  return !host.contains('.');
}

String domainFilterHost(String value) {
  var raw = value.trim();
  if (raw.isEmpty) {
    return '';
  }
  final parsed = Uri.tryParse(raw.contains('://') ? raw : 'https://$raw');
  if (parsed != null && parsed.host.isNotEmpty) {
    raw = parsed.host;
  } else {
    raw = raw.split('/').first;
  }
  raw = raw.trim();
  while (raw.startsWith('.')) {
    raw = raw.substring(1);
  }
  if (raw.startsWith('[') && raw.endsWith(']') && raw.length > 2) {
    raw = raw.substring(1, raw.length - 1);
  }
  final portIndex = raw.lastIndexOf(':');
  if (portIndex > 0 && raw.indexOf(':') == portIndex) {
    raw = raw.substring(0, portIndex);
  }
  return raw.trim().toLowerCase();
}

bool domainHostMatchesTerms(String host, List<String> terms) {
  final normalizedHost = domainFilterHost(host);
  if (normalizedHost.isEmpty || terms.isEmpty) {
    return false;
  }
  return terms.any(
    (term) =>
        normalizedHost == term ||
        normalizedHost.endsWith('.$term') ||
        term.endsWith('.$normalizedHost'),
  );
}

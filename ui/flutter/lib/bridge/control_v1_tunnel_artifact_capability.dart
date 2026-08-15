import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;

/// Validates the Host-authored execution contract used by OP109.
///
/// The platform is provenance only. This validator deliberately does not
/// synthesize any platform defaults; every value that shapes artifact bytes
/// must be present in the negotiated capability.
String? validateTunnelArtifactHostExecutionCapability(
  common.TunnelArtifactHostExecutionCapability capability, {
  required common.Platform expectedPlatform,
}) {
  final identifier = RegExp(r'^[a-z0-9]+(?:[._-][a-z0-9]+)*$');
  if (capability.capabilityId.isEmpty ||
      capability.capabilityId.length > 128 ||
      !identifier.hasMatch(capability.capabilityId)) {
    return 'capability_id must be a canonical lowercase identifier';
  }
  if (capability.revision <= 0) {
    return 'revision must be positive';
  }
  if (expectedPlatform == common.Platform.PLATFORM_UNSPECIFIED ||
      !common.Platform.values.contains(expectedPlatform) ||
      capability.platform != expectedPlatform) {
    return 'platform must match the negotiated Host';
  }
  if (capability.ingressMode !=
      common.TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN) {
    return 'ingress_mode is unsupported';
  }
  if (!capability.hasTun()) {
    return 'tun is required for TUN ingress';
  }

  final tun = capability.tun;
  if (tun.addresses.isEmpty || tun.addresses.length > 8) {
    return 'tun.addresses must contain between one and eight prefixes';
  }
  final prefixes = <_IpPrefix>[];
  final seenPrefixes = <String>{};
  var containsIpv6 = false;
  for (var index = 0; index < tun.addresses.length; index += 1) {
    final raw = tun.addresses[index];
    final prefix = _parsePrefix(raw);
    if (raw.trim() != raw || prefix == null) {
      return 'tun.addresses[$index] must be a valid IP prefix';
    }
    final key =
        '${prefix.address.bits}:${prefix.address.value}/${prefix.length}';
    if (!seenPrefixes.add(key)) {
      return 'tun.addresses must not contain duplicates';
    }
    prefixes.add(prefix);
    containsIpv6 = containsIpv6 || prefix.address.bits == 128;
  }
  if (tun.mtu < 576 || tun.mtu > 65535 || (containsIpv6 && tun.mtu < 1280)) {
    return 'tun.mtu is outside the supported IP range';
  }
  if (tun.dnsCaptureMode !=
      common.TunnelArtifactDNSCaptureMode
          .TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK) {
    return 'tun.dns_capture_mode is unsupported';
  }
  if (tun.dnsAddresses.isEmpty || tun.dnsAddresses.length > 8) {
    return 'tun.dns_addresses must contain between one and eight addresses';
  }
  final seenDns = <String>{};
  for (var index = 0; index < tun.dnsAddresses.length; index += 1) {
    final raw = tun.dnsAddresses[index];
    final address = _parseIp(raw);
    if (raw.trim() != raw || address == null) {
      return 'tun.dns_addresses[$index] must be a valid IP address';
    }
    final key = '${address.bits}:${address.value}';
    if (!seenDns.add(key)) {
      return 'tun.dns_addresses must not contain duplicates';
    }
    if (!prefixes.any((prefix) => prefix.contains(address))) {
      return 'tun.dns_addresses[$index] must belong to a configured TUN prefix';
    }
  }
  if (!tun.hasAutoRoute()) {
    return 'tun.auto_route must be specified';
  }
  if (!tun.hasStrictRoute()) {
    return 'tun.strict_route must be specified';
  }
  if (tun.strictRoute && !tun.autoRoute) {
    return 'tun.strict_route requires tun.auto_route';
  }
  if (!capability.hasRouteAutoDetectInterface()) {
    return 'route_auto_detect_interface must be specified';
  }
  if (capability.ruleSetPolicy !=
      common.TunnelArtifactRuleSetPolicy
          .TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE) {
    return 'rule_set_policy is unsupported';
  }
  if (capability.ownerRuleResolution ==
          common.TunnelArtifactOwnerRuleResolution
              .TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED ||
      !common.TunnelArtifactOwnerRuleResolution.values
          .contains(capability.ownerRuleResolution)) {
    return 'owner_rule_resolution must be specified';
  }
  if (!const {'system', 'gvisor', 'mixed'}.contains(tun.stack)) {
    return 'tun.stack is unsupported';
  }
  return null;
}

/// Exact semantic equality for an immutable negotiated capability.
///
/// Comparing the deterministic protobuf payload also covers optional-field
/// presence, repeated-field order, and future fields unknown to this client.
bool equalTunnelArtifactHostExecutionCapabilities(
  common.TunnelArtifactHostExecutionCapability left,
  common.TunnelArtifactHostExecutionCapability right,
) {
  final leftBytes = left.writeToBuffer();
  final rightBytes = right.writeToBuffer();
  if (leftBytes.length != rightBytes.length) {
    return false;
  }
  for (var index = 0; index < leftBytes.length; index += 1) {
    if (leftBytes[index] != rightBytes[index]) {
      return false;
    }
  }
  return true;
}

final class _ParsedIp {
  const _ParsedIp(this.value, this.bits);

  final BigInt value;
  final int bits;
}

final class _IpPrefix {
  const _IpPrefix(this.address, this.length);

  final _ParsedIp address;
  final int length;

  bool contains(_ParsedIp candidate) {
    if (candidate.bits != address.bits) {
      return false;
    }
    final shift = address.bits - length;
    return candidate.value >> shift == address.value >> shift;
  }
}

_IpPrefix? _parsePrefix(String raw) {
  final separator = raw.indexOf('/');
  if (separator <= 0 || separator != raw.lastIndexOf('/')) {
    return null;
  }
  final address = _parseIp(raw.substring(0, separator));
  final length = int.tryParse(raw.substring(separator + 1));
  if (address == null ||
      length == null ||
      length < 0 ||
      length > address.bits) {
    return null;
  }
  return _IpPrefix(address, length);
}

_ParsedIp? _parseIp(String raw) {
  if (raw.isEmpty || raw.contains('%')) {
    return null;
  }
  if (!raw.contains(':')) {
    final value = _parseIpv4(raw);
    return value == null ? null : _ParsedIp(value, 32);
  }
  final value = _parseIpv6(raw);
  return value == null ? null : _ParsedIp(value, 128);
}

BigInt? _parseIpv4(String raw) {
  final parts = raw.split('.');
  if (parts.length != 4) {
    return null;
  }
  var value = BigInt.zero;
  for (final part in parts) {
    if (part.isEmpty ||
        (part.length > 1 && part.startsWith('0')) ||
        !RegExp(r'^[0-9]+$').hasMatch(part)) {
      return null;
    }
    final octet = int.tryParse(part);
    if (octet == null || octet > 255) {
      return null;
    }
    value = (value << 8) | BigInt.from(octet);
  }
  return value;
}

BigInt? _parseIpv6(String raw) {
  final compressedIndex = raw.indexOf('::');
  if (compressedIndex >= 0 && compressedIndex != raw.lastIndexOf('::')) {
    return null;
  }
  final compressed = compressedIndex >= 0;
  final sides = compressed ? raw.split('::') : <String>[raw];
  if (sides.length > 2) {
    return null;
  }
  final left = _parseIpv6Groups(sides.first);
  final right = compressed ? _parseIpv6Groups(sides.last) : const <int>[];
  if (left == null || right == null) {
    return null;
  }
  final explicit = left.length + right.length;
  if ((!compressed && explicit != 8) || (compressed && explicit >= 8)) {
    return null;
  }
  final groups = <int>[
    ...left,
    if (compressed) ...List<int>.filled(8 - explicit, 0),
    ...right,
  ];
  if (groups.length != 8) {
    return null;
  }
  var value = BigInt.zero;
  for (final group in groups) {
    value = (value << 16) | BigInt.from(group);
  }
  return value;
}

List<int>? _parseIpv6Groups(String side) {
  if (side.isEmpty) {
    return const <int>[];
  }
  final parts = side.split(':');
  final groups = <int>[];
  for (var index = 0; index < parts.length; index += 1) {
    final part = parts[index];
    if (part.contains('.')) {
      if (index != parts.length - 1) {
        return null;
      }
      final ipv4 = _parseIpv4(part);
      if (ipv4 == null) {
        return null;
      }
      groups
        ..add(((ipv4 >> 16) & BigInt.from(0xffff)).toInt())
        ..add((ipv4 & BigInt.from(0xffff)).toInt());
      continue;
    }
    if (part.isEmpty ||
        part.length > 4 ||
        !RegExp(r'^[0-9a-fA-F]+$').hasMatch(part)) {
      return null;
    }
    groups.add(int.parse(part, radix: 16));
  }
  return groups;
}

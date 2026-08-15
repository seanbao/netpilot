final RegExp _coreStateLineagePattern = RegExp(r'^s1:[0-9a-f]{32}$');
final RegExp _hostStateLineagePattern = RegExp(r'^h1:[0-9a-f]{32}$');

/// Immutable identity of one durable Core state snapshot.
///
/// Generations are ordered only inside one lineage. A restored or migrated
/// state receives a different lineage, so a numerically larger generation
/// from another lineage never covers this version.
final class CoreStateVersionView {
  factory CoreStateVersionView({
    required String lineage,
    required int generation,
  }) {
    if (!_coreStateLineagePattern.hasMatch(lineage) || generation <= 0) {
      throw const FormatException('Core state version is invalid');
    }
    return CoreStateVersionView._(lineage, generation);
  }

  const CoreStateVersionView._(this.lineage, this.generation);

  final String lineage;
  final int generation;

  factory CoreStateVersionView.fromJson(Object? value) {
    if (value is! Map) {
      throw const FormatException('Core state version must be an object');
    }
    final json = value.cast<Object?, Object?>();
    if (json.length != 2 ||
        !json.containsKey('lineage') ||
        !json.containsKey('generation')) {
      throw const FormatException(
        'Core state version must contain exactly lineage and generation',
      );
    }
    final lineage = json['lineage'];
    final rawGeneration = json['generation'];
    final generation = switch (rawGeneration) {
      int value => value,
      String value when RegExp(r'^[1-9][0-9]*$').hasMatch(value) =>
        int.tryParse(value),
      _ => null,
    };
    if (lineage is! String || generation == null) {
      throw const FormatException('Core state version is malformed');
    }
    return CoreStateVersionView(
      lineage: lineage,
      generation: generation,
    );
  }

  bool sameLineage(CoreStateVersionView other) => lineage == other.lineage;

  bool covers(CoreStateVersionView other) =>
      sameLineage(other) && generation >= other.generation;

  Map<String, Object> toJson() => {
        'lineage': lineage,
        'generation': generation,
      };

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is CoreStateVersionView &&
          lineage == other.lineage &&
          generation == other.generation;

  @override
  int get hashCode => Object.hash(lineage, generation);

  @override
  String toString() => '$lineage@$generation';
}

/// Immutable identity of one durable platform-host state envelope.
///
/// Host generations are intentionally incomparable with Core generations.
final class HostStateVersionView {
  factory HostStateVersionView({
    required String lineage,
    required int generation,
  }) {
    if (!_hostStateLineagePattern.hasMatch(lineage) || generation <= 0) {
      throw const FormatException('Host state version is invalid');
    }
    return HostStateVersionView._(lineage, generation);
  }

  const HostStateVersionView._(this.lineage, this.generation);

  final String lineage;
  final int generation;

  factory HostStateVersionView.fromJson(Object? value) {
    if (value is! Map) {
      throw const FormatException('Host state version must be an object');
    }
    final json = value.cast<Object?, Object?>();
    if (json.length != 2 ||
        !json.containsKey('lineage') ||
        !json.containsKey('generation')) {
      throw const FormatException(
        'Host state version must contain exactly lineage and generation',
      );
    }
    final lineage = json['lineage'];
    final rawGeneration = json['generation'];
    final generation = switch (rawGeneration) {
      int value => value,
      String value when RegExp(r'^[1-9][0-9]*$').hasMatch(value) =>
        int.tryParse(value),
      _ => null,
    };
    if (lineage is! String || generation == null) {
      throw const FormatException('Host state version is malformed');
    }
    return HostStateVersionView(
      lineage: lineage,
      generation: generation,
    );
  }

  bool sameLineage(HostStateVersionView other) => lineage == other.lineage;

  bool covers(HostStateVersionView other) =>
      sameLineage(other) && generation >= other.generation;

  Map<String, Object> toJson() => {
        'lineage': lineage,
        'generation': generation,
      };

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is HostStateVersionView &&
          lineage == other.lineage &&
          generation == other.generation;

  @override
  int get hashCode => Object.hash(lineage, generation);

  @override
  String toString() => '$lineage@$generation';
}

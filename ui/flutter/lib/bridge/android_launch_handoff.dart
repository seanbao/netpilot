import 'dart:convert';

import 'control_v1_profile_file_adapter.dart'
    show controlV1ProfileContentMaxBytes;
import 'subscription_url_prefill.dart';
import 'daily_use_models.dart' show ProfileSubscriptionSource;

enum AndroidShortcutDestination { profiles, activity, access }

typedef AndroidLaunchDelivery = ({int handoffId, AndroidLaunchHandoff handoff});

AndroidLaunchDelivery? decodeAndroidLaunchDelivery(Object? event) {
  if (event case {'handoffId': final int id} when id > 0) {
    final handoff = AndroidLaunchHandoff.decode(event);
    if (handoff != null) return (handoffId: id, handoff: handoff);
  }
  return null;
}

enum AndroidLaunchError {
  invalidSubscription,
  invalidFile,
  invalidYaml,
  fileTooLarge,
  fileUnreadable
}

/// One-shot Android presentation inputs, independent of Control V1 mutations.
sealed class AndroidLaunchHandoff {
  const AndroidLaunchHandoff();

  static AndroidLaunchHandoff? decode(Object? event) {
    if (event is! Map) return null;
    switch (event) {
      case {
          'kind': 'subscriptionReview',
          'profileId': final String profile,
          'sourceId': final String source,
          'urlSha256': final String hash
        }:
        final digest = RegExp(r'^sha256:[0-9a-f]{64}$');
        if (profile.isEmpty ||
            profile.length > 256 ||
            profile != profile.trim() ||
            profile.contains(RegExp(r'[\x00-\x1f\x7f-\x9f]')) ||
            !digest.hasMatch(source) ||
            !digest.hasMatch(hash)) {
          return null;
        }
        return AndroidSubscriptionReviewHandoff(
            (profileId: profile, sourceId: source, urlSha256: hash));
      case {'kind': 'shortcut', 'destination': final String destination}:
        final target = switch (destination) {
          'profiles' => AndroidShortcutDestination.profiles,
          'activity' => AndroidShortcutDestination.activity,
          'access' => AndroidShortcutDestination.access,
          _ => null,
        };
        return target == null ? null : AndroidShortcutHandoff(target);
      case {
          'kind': 'subscription',
          'url': final String url,
          'name': final name
        }:
        if (subscriptionPrefillUri(url) == null ||
            (name != null && name is! String)) {
          return const AndroidLaunchFailure(
              AndroidLaunchError.invalidSubscription);
        }
        return AndroidSubscriptionHandoff(url: url, name: name as String?);
      case {
          'kind': 'yaml',
          'name': final String name,
          'content': final String content
        }:
        if (content.length > controlV1ProfileContentMaxBytes ||
            utf8.encode(content).length > controlV1ProfileContentMaxBytes) {
          return const AndroidLaunchFailure(AndroidLaunchError.fileTooLarge);
        }
        return AndroidYamlHandoff(name: name, content: content);
      case {'kind': 'error', 'code': final String code}:
        final error = switch (code) {
          'invalidSubscription' => AndroidLaunchError.invalidSubscription,
          'invalidFile' => AndroidLaunchError.invalidFile,
          'invalidYaml' => AndroidLaunchError.invalidYaml,
          'fileTooLarge' => AndroidLaunchError.fileTooLarge,
          'fileUnreadable' => AndroidLaunchError.fileUnreadable,
          _ => null,
        };
        return error == null ? null : AndroidLaunchFailure(error);
      default:
        return null;
    }
  }
}

final class AndroidShortcutHandoff extends AndroidLaunchHandoff {
  const AndroidShortcutHandoff(this.destination);

  final AndroidShortcutDestination destination;
}

final class AndroidSubscriptionReviewHandoff extends AndroidLaunchHandoff {
  const AndroidSubscriptionReviewHandoff(this.source);
  final ProfileSubscriptionSource source;
}

final class AndroidSubscriptionHandoff extends AndroidLaunchHandoff {
  const AndroidSubscriptionHandoff({required this.url, this.name});

  final String url;
  final String? name;
}

final class AndroidYamlHandoff extends AndroidLaunchHandoff {
  const AndroidYamlHandoff({required this.name, required this.content});

  final String name;
  final String content;
}

final class AndroidLaunchFailure extends AndroidLaunchHandoff {
  const AndroidLaunchFailure(this.error);

  final AndroidLaunchError error;
}

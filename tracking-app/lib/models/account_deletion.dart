/// Data and subscription summary returned by the server before an account is
/// deleted. Mirrors the JSON of GET /api/v1/account/deletion-info.
class AccountDeletionInfo {
  final bool enabled;
  final List<AccountSubscriptionInfo> subscriptions;
  final AccountDeletionSummary data;

  const AccountDeletionInfo({
    required this.enabled,
    required this.subscriptions,
    required this.data,
  });

  factory AccountDeletionInfo.fromJson(Map<String, dynamic> json) {
    final subscriptions = json['subscriptions'];
    return AccountDeletionInfo(
      enabled: json['enabled'] == true,
      subscriptions: subscriptions is List
          ? subscriptions
              .whereType<Map<String, dynamic>>()
              .map(AccountSubscriptionInfo.fromJson)
              .toList()
          : const [],
      data: AccountDeletionSummary.fromJson(
        json['data'] is Map<String, dynamic>
            ? json['data'] as Map<String, dynamic>
            : const {},
      ),
    );
  }
}

/// An active subscription of the user. Store subscriptions (App Store / Google
/// Play) cannot be cancelled by the server; web subscriptions can.
class AccountSubscriptionInfo {
  final String store;
  final bool willBeCancelled;
  final String? managementUrl;
  final DateTime? endsAt;

  const AccountSubscriptionInfo({
    required this.store,
    required this.willBeCancelled,
    this.managementUrl,
    this.endsAt,
  });

  factory AccountSubscriptionInfo.fromJson(Map<String, dynamic> json) {
    final endsAt = json['endsAt'];
    return AccountSubscriptionInfo(
      store: json['store'] as String? ?? '',
      willBeCancelled: json['willBeCancelled'] == true,
      managementUrl: json['managementUrl'] as String?,
      endsAt: endsAt is String ? DateTime.tryParse(endsAt) : null,
    );
  }

  /// Human readable store name used in the confirmation dialog.
  String get displayName {
    switch (store) {
      case 'app_store':
        return 'App Store';
      case 'play_store':
        return 'Google Play';
      case 'paddle':
      case 'rc_billing':
      case 'web_billing':
        return 'Web';
      default:
        return store;
    }
  }
}

class AccountDeletionSummary {
  final int projects;
  final int timeEntries;
  final int teams;

  const AccountDeletionSummary({
    required this.projects,
    required this.timeEntries,
    required this.teams,
  });

  factory AccountDeletionSummary.fromJson(Map<String, dynamic> json) {
    return AccountDeletionSummary(
      projects: _asInt(json['projects']),
      timeEntries: _asInt(json['timeEntries']),
      teams: _asInt(json['teams']),
    );
  }

  static int _asInt(Object? value) {
    if (value is int) return value;
    if (value is num) return value.toInt();
    return 0;
  }
}

/// Result of a successful account deletion.
class AccountDeletionResult {
  final bool deleted;
  final int cancelledSubscriptions;
  final List<String> storeSubscriptions;

  const AccountDeletionResult({
    required this.deleted,
    required this.cancelledSubscriptions,
    required this.storeSubscriptions,
  });

  factory AccountDeletionResult.fromJson(Map<String, dynamic> json) {
    final subscription = json['subscription'];
    final subscriptionMap =
        subscription is Map<String, dynamic> ? subscription : const {};
    final stores = subscriptionMap['storeSubscriptions'];
    return AccountDeletionResult(
      deleted: json['deleted'] == true,
      cancelledSubscriptions: _asInt(subscriptionMap['cancelled']),
      storeSubscriptions: stores is List
          ? stores.whereType<String>().toList()
          : const [],
    );
  }

  static int _asInt(Object? value) {
    if (value is int) return value;
    if (value is num) return value.toInt();
    return 0;
  }
}

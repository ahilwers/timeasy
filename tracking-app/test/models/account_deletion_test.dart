import 'package:test/test.dart';
import 'package:timeasy/models/account_deletion.dart';

void main() {
  test('parses deletion info with subscriptions and summary', () {
    final info = AccountDeletionInfo.fromJson({
      'enabled': true,
      'subscriptions': [
        {
          'store': 'paddle',
          'willBeCancelled': true,
        },
        {
          'store': 'app_store',
          'willBeCancelled': false,
          'managementUrl': 'https://apps.apple.com/account/subscriptions',
          'endsAt': '2026-12-01T00:00:00Z',
        },
      ],
      'data': {
        'projects': 3,
        'timeEntries': 12,
        'teams': 2,
      },
    });

    expect(info.enabled, isTrue);
    expect(info.subscriptions, hasLength(2));
    expect(info.subscriptions.first.willBeCancelled, isTrue);
    expect(info.subscriptions.last.managementUrl,
        'https://apps.apple.com/account/subscriptions');
    expect(info.subscriptions.last.endsAt, isNotNull);
    expect(info.data.projects, 3);
    expect(info.data.timeEntries, 12);
    expect(info.data.teams, 2);
  });

  test('tolerates missing optional fields', () {
    final info = AccountDeletionInfo.fromJson({
      'enabled': false,
      'data': <String, dynamic>{},
    });

    expect(info.enabled, isFalse);
    expect(info.subscriptions, isEmpty);
    expect(info.data.projects, 0);
    expect(info.data.timeEntries, 0);
    expect(info.data.teams, 0);
  });

  test('parses the deletion result', () {
    final result = AccountDeletionResult.fromJson({
      'deleted': true,
      'subscription': {
        'cancelled': 1,
        'storeSubscriptions': ['app_store'],
      },
    });

    expect(result.deleted, isTrue);
    expect(result.cancelledSubscriptions, 1);
    expect(result.storeSubscriptions, ['app_store']);
  });

  test('maps store identifiers to readable names', () {
    expect(
      const AccountSubscriptionInfo(store: 'app_store', willBeCancelled: false)
          .displayName,
      'App Store',
    );
    expect(
      const AccountSubscriptionInfo(store: 'play_store', willBeCancelled: false)
          .displayName,
      'Google Play',
    );
    expect(
      const AccountSubscriptionInfo(store: 'paddle', willBeCancelled: true)
          .displayName,
      'Web',
    );
  });
}

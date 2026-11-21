import 'dart:convert';

import 'package:timeasy/environment.dart';
import 'package:timeasy/models/account_deletion.dart';
import 'package:timeasy/repositories/api_credentials_repository.dart';
import 'package:timeasy/services/api_service.dart';

/// The server requires a fresh login before deleting an account. The caller
/// should run [OpenIdAuthenticationService.reauthenticate] and retry.
class ReauthRequiredException implements Exception {
  const ReauthRequiredException();
}

/// Account deletion is not configured on this server (for example a
/// self-hosted instance without a Keycloak admin client).
class AccountDeletionUnavailableException implements Exception {
  const AccountDeletionUnavailableException();
}

/// The application data was deleted, but the Keycloak identity could not be
/// removed. The user should contact support; retrying is safe.
class AccountDeletionIncompleteException implements Exception {
  const AccountDeletionIncompleteException();
}

class AccountDeletionException implements Exception {
  final String message;

  const AccountDeletionException(this.message);

  @override
  String toString() => 'AccountDeletionException: $message';
}

/// Account deletion endpoints. They are deliberately outside the subscription
/// gate on the server, so users without an active subscription can delete their
/// account too.
class AccountService {
  Future<AccountDeletionInfo> getDeletionInfo() async {
    final api = await _createApiService();
    final response = await api.get('/account/deletion-info');
    if (response.statusCode == 200) {
      final body = jsonDecode(response.body);
      if (body is Map<String, dynamic>) {
        return AccountDeletionInfo.fromJson(body);
      }
      throw const AccountDeletionException('Invalid deletion info response');
    }
    throw AccountDeletionException(
        'Failed to load account deletion info (status ${response.statusCode})');
  }

  Future<AccountDeletionResult> deleteAccount() async {
    final api = await _createApiService();
    final response = await api.delete('/account', data: {
      'confirmation': 'DELETE',
    });

    if (response.statusCode == 200) {
      final body = jsonDecode(response.body);
      if (body is Map<String, dynamic>) {
        return AccountDeletionResult.fromJson(body);
      }
      throw const AccountDeletionException('Invalid deletion response');
    }

    if (response.statusCode == 401 && _errorCode(response.body) == 'reauth_required') {
      throw const ReauthRequiredException();
    }
    if (response.statusCode == 503) {
      throw const AccountDeletionUnavailableException();
    }
    if (response.statusCode == 502 &&
        _errorCode(response.body) == 'account_deletion_incomplete') {
      throw const AccountDeletionIncompleteException();
    }
    throw AccountDeletionException(
        'Failed to delete account (status ${response.statusCode})');
  }

  Future<ApiService> _createApiService() async {
    final credentials = await ApiCredentialsRepository().getApiCredentials();
    final token = credentials.accessToken;
    if (token == null || token.isEmpty) {
      throw const AccountDeletionException('Not authenticated');
    }
    return ApiService(baseUrl: Environment.apiBaseUrl, token: token);
  }

  String? _errorCode(String body) {
    try {
      final decoded = jsonDecode(body);
      if (decoded is Map<String, dynamic>) {
        return decoded['error'] as String?;
      }
    } catch (_) {
      // Not JSON; the status code is the only signal.
    }
    return null;
  }
}

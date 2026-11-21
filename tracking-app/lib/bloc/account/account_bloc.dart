import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:timeasy/bloc/account/account_event.dart';
import 'package:timeasy/bloc/account/account_state.dart';
import 'package:timeasy/environment.dart';
import 'package:timeasy/models/account_deletion.dart';
import 'package:timeasy/repositories/api_credentials_repository.dart';
import 'package:timeasy/services/account_service.dart';
import 'package:timeasy/services/openid_authentication_service.dart';
import 'package:timeasy/utils/app_logger.dart';

/// Loads the account deletion summary and performs the deletion. The server
/// requires a fresh Keycloak login for destructive operations, so the bloc
/// re-authenticates with `prompt=login` and retries once when asked to.
class AccountBloc extends Bloc<AccountEvent, AccountState> {
  final AccountService _accountService;
  final OpenIdAuthenticationService Function() _authenticatorFactory;

  AccountBloc({
    AccountService? accountService,
    OpenIdAuthenticationService Function()? authenticatorFactory,
  })  : _accountService = accountService ?? AccountService(),
        _authenticatorFactory = authenticatorFactory ??
            (() => OpenIdAuthenticationService(Environment.authUrl)),
        super(AccountInitial()) {
    on<LoadAccountDeletionInfo>(_onLoadInfo);
    on<DeleteAccount>(_onDelete);
  }

  Future<void> _onLoadInfo(
      LoadAccountDeletionInfo event, Emitter<AccountState> emit) async {
    emit(AccountDeletionInfoLoading(_currentInfo()));
    try {
      final info = await _accountService.getDeletionInfo();
      emit(AccountDeletionInfoLoaded(info));
    } catch (e, stackTrace) {
      AppLogger.e('Could not load account deletion info',
          error: e, stackTrace: stackTrace);
      emit(AccountDeletionError(e.toString()));
    }
  }

  Future<void> _onDelete(DeleteAccount event, Emitter<AccountState> emit) async {
    final info = _currentInfo();
    emit(AccountDeletionInProgress(info));
    try {
      final result = await _accountService.deleteAccount();
      emit(AccountDeleted(result));
    } on ReauthRequiredException {
      await _reauthAndDelete(info, emit);
    } on AccountDeletionUnavailableException {
      emit(AccountDeletionError(
        'account_deletion_unavailable',
        unavailable: true,
      ));
    } on AccountDeletionIncompleteException {
      emit(AccountDeletionError(
        'account_deletion_incomplete',
        incomplete: true,
      ));
    } catch (e, stackTrace) {
      AppLogger.e('Account deletion failed', error: e, stackTrace: stackTrace);
      emit(AccountDeletionError(e.toString()));
    }
  }

  Future<void> _reauthAndDelete(
      AccountDeletionInfo? info, Emitter<AccountState> emit) async {
    try {
      final credentials = await _authenticatorFactory().reauthenticate();
      if (credentials == null) {
        // The user cancelled the login window.
        emit(AccountDeletionError('reauth_cancelled', reauthRequired: true));
        return;
      }
      await ApiCredentialsRepository().saveApiCredentials(credentials);
      final result = await _accountService.deleteAccount();
      emit(AccountDeleted(result));
    } on ReauthRequiredException {
      emit(AccountDeletionError('reauth_required', reauthRequired: true));
    } on AccountDeletionUnavailableException {
      emit(AccountDeletionError(
        'account_deletion_unavailable',
        unavailable: true,
      ));
    } on AccountDeletionIncompleteException {
      emit(AccountDeletionError(
        'account_deletion_incomplete',
        incomplete: true,
      ));
    } catch (e, stackTrace) {
      AppLogger.e('Account deletion after re-authentication failed',
          error: e, stackTrace: stackTrace);
      emit(AccountDeletionError(e.toString(), reauthRequired: true));
    }
  }

  AccountDeletionInfo? _currentInfo() {
    final current = state;
    if (current is AccountDeletionInfoLoaded) {
      return current.info;
    }
    if (current is AccountDeletionInProgress) {
      return current.info;
    }
    return null;
  }
}

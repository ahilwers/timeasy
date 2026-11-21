import 'package:timeasy/models/account_deletion.dart';

abstract class AccountState {}

class AccountInitial extends AccountState {}

/// The deletion summary is being loaded. [previous] keeps the last known info
/// so the settings card does not flicker while refreshing.
class AccountDeletionInfoLoading extends AccountState {
  final AccountDeletionInfo? previous;

  AccountDeletionInfoLoading([this.previous]);
}

class AccountDeletionInfoLoaded extends AccountState {
  final AccountDeletionInfo info;

  AccountDeletionInfoLoaded(this.info);
}

class AccountDeletionInProgress extends AccountState {
  final AccountDeletionInfo? info;

  AccountDeletionInProgress(this.info);
}

class AccountDeleted extends AccountState {
  final AccountDeletionResult result;

  AccountDeleted(this.result);
}

class AccountDeletionError extends AccountState {
  final String message;
  final bool reauthRequired;
  final bool unavailable;
  final bool incomplete;

  AccountDeletionError(
    this.message, {
    this.reauthRequired = false,
    this.unavailable = false,
    this.incomplete = false,
  });
}

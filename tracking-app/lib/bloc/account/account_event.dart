abstract class AccountEvent {}

/// Loads the account deletion summary and subscription warnings.
class LoadAccountDeletionInfo extends AccountEvent {}

/// Permanently deletes the account. Re-authenticates and retries when the
/// server requires a fresh login.
class DeleteAccount extends AccountEvent {}

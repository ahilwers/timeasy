/** Subscription summary returned by the account deletion info endpoint. */
export interface AccountSubscriptionInfo {
  store: string;
  willBeCancelled: boolean;
  managementUrl?: string;
  endsAt?: string;
}

/** Data volume shown in the delete-account confirmation dialog. */
export interface AccountDeletionSummary {
  projects: number;
  timeEntries: number;
  teams: number;
}

/**
 * Response of GET /api/v1/account/deletion-info. `enabled` is false when the
 * server cannot delete the Keycloak identity (missing admin configuration).
 */
export interface AccountDeletionInfo {
  enabled: boolean;
  subscriptions: AccountSubscriptionInfo[];
  data: AccountDeletionSummary;
}

/** Response of DELETE /api/v1/account. */
export interface AccountDeletionResult {
  deleted: boolean;
  subscription: {
    cancelled: number;
    storeSubscriptions: string[];
  };
}

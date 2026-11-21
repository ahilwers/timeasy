
import { Component, OnInit, computed, inject, signal, ChangeDetectionStrategy } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import Keycloak from 'keycloak-js';
import { MessageService } from '@openng/optimus-ui/api';
import { ButtonModule } from '@openng/optimus-ui/button';
import { CardModule } from '@openng/optimus-ui/card';
import { Checkbox } from '@openng/optimus-ui/checkbox';
import { Dialog } from '@openng/optimus-ui/dialog';
import { InputText } from '@openng/optimus-ui/inputtext';
import { ProgressSpinnerModule } from '@openng/optimus-ui/progressspinner';
import { ToastModule } from '@openng/optimus-ui/toast';

import { Router } from '@angular/router';
import { UserProfile } from '../../interfaces/auth-provider.interface';
import { AccountDeletionInfo } from '../../models/account.model';
import { AccountService } from '../../services/account.service';
import { BillingService } from '../../services/billing.service';

@Component({
    selector: 'app-user-profile',
    standalone: true,
    imports: [
    FormsModule,
    CardModule,
    ButtonModule,
    Checkbox,
    Dialog,
    InputText,
    ToastModule,
    ProgressSpinnerModule,
    TranslatePipe
],
    templateUrl: './user-profile.component.html',
    changeDetection: ChangeDetectionStrategy.Eager,
    styleUrl: './user-profile.component.css'
})
export class UserProfileComponent implements OnInit {
    private readonly messageService = inject(MessageService);
    private readonly keycloak = inject(Keycloak);
    private readonly translateService = inject(TranslateService);
    private readonly billingService = inject(BillingService);
    private readonly accountService = inject(AccountService);

    user = signal<UserProfile | null>(null);
    isLoading = signal(false);
    isPortalLoading = signal(false);
    /** Exposed for the template: billing UI (manage subscription) only shows when enabled. */
    readonly billingEnabled = this.billingService.billingEnabled;

    /** Account deletion info; null while loading or when the server cannot delete accounts. */
    deletionInfo = signal<AccountDeletionInfo | null>(null);
    showDeleteDialog = signal(false);
    confirmationText = signal('');
    acknowledgeStoreSubscription = signal(false);
    isDeleting = signal(false);

    /** Subscriptions the server cancels automatically (web/Paddle). */
    webSubscriptions = computed(() =>
        (this.deletionInfo()?.subscriptions ?? []).filter((subscription) => subscription.willBeCancelled));
    /** Store subscriptions the user has to cancel in the App Store / Play Store. */
    storeSubscriptions = computed(() =>
        (this.deletionInfo()?.subscriptions ?? []).filter((subscription) => !subscription.willBeCancelled));
    canDelete = computed(() =>
        this.confirmationText().trim().toUpperCase() === 'DELETE' &&
        (this.storeSubscriptions().length === 0 || this.acknowledgeStoreSubscription()));

    /** RevenueCat store identifiers are technical; show a friendly name. */
    storeDisplayName(store: string): string {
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

    availableLanguages = [
        { code: 'en', name: 'English' },
        { code: 'de', name: 'Deutsch' },
        { code: 'es', name: 'Español' },
        { code: 'fr', name: 'Français' }
    ];

    get currentUserLanguageName(): string {
        const currentUser = this.user();
        if (!currentUser?.language) return 'English';
        const lang = this.availableLanguages.find(l => l.code === currentUser.language);
        return lang?.name || 'English';
    }

    constructor(private router: Router) { }

    async ngOnInit() {
        await this.loadUserProfile();
        this.billingService.loadBillingStatus().subscribe();
        this.loadDeletionInfo();
    }

    openSubscriptionPortal() {
        if (!this.keycloak.authenticated) {
            this.showError('user.profile.errors.authenticationRequired');
            return;
        }
        this.isPortalLoading.set(true);
        this.billingService.getManagementURL().subscribe({
            next: (url) => {
                this.isPortalLoading.set(false);
                if (url) {
                    // Paddle customer portal for web purchases, App Store /
                    // Play Store management for mobile purchases.
                    window.location.href = url;
                } else {
                    // No active subscription yet — offer the upgrade flow.
                    this.router.navigate(['/upgrade']);
                }
            },
            error: () => {
                this.isPortalLoading.set(false);
                this.showError('license.portalError');
            }
        });
    }

    openDeleteDialog() {
        this.confirmationText.set('');
        this.acknowledgeStoreSubscription.set(false);
        this.showDeleteDialog.set(true);
    }

    closeDeleteDialog() {
        if (this.isDeleting()) {
            return;
        }
        this.showDeleteDialog.set(false);
    }

    /**
     * Deletes the account. The server requires a fresh login (auth_time < 5
     * minutes); when the current session is older, the user is sent through
     * Keycloak with prompt=login and can retry afterwards.
     */
    deleteAccount() {
        if (!this.canDelete() || this.isDeleting()) {
            return;
        }
        this.isDeleting.set(true);
        this.accountService.deleteAccount().subscribe({
            next: () => {
                this.isDeleting.set(false);
                this.showDeleteDialog.set(false);
                this.logoutAfterDeletion();
            },
            error: (error) => {
                this.isDeleting.set(false);
                if (error?.status === 401 && error?.error?.error === 'reauth_required') {
                    this.showDeleteDialog.set(false);
                    this.showError('user.profile.deleteAccount.reauthRequired');
                    this.reauthenticate();
                    return;
                }
                if (error?.status === 503) {
                    this.showError('user.profile.deleteAccount.unavailable');
                    return;
                }
                if (error?.status === 502 && error?.error?.error === 'account_deletion_incomplete') {
                    this.showError('user.profile.deleteAccount.incomplete');
                    return;
                }
                this.showError('user.profile.deleteAccount.failed');
            }
        });
    }

    private loadDeletionInfo() {
        this.accountService.getDeletionInfo().subscribe({
            next: (info) => this.deletionInfo.set(info),
            error: () => {
                // The delete action stays hidden; the rest of the profile works.
                this.deletionInfo.set(null);
            }
        });
    }

    /** Forces a fresh Keycloak login so the server accepts the deletion. */
    private reauthenticate() {
        this.keycloak.login({
            prompt: 'login',
            redirectUri: window.location.href
        }).catch(() => {
            this.showError('user.profile.deleteAccount.reauthFailed');
        });
    }

    /** Clears the local session after the account no longer exists. */
    private async logoutAfterDeletion() {
        try {
            await this.keycloak.logout({ redirectUri: window.location.origin + '/' });
        } catch {
            // The Keycloak user is gone, so the end-session call may fail.
            this.keycloak.clearToken();
            window.location.href = '/';
        }
    }

    private async loadUserProfile() {
        this.isLoading.set(true);
        try {
            if (!this.keycloak.authenticated) {
                this.showError('user.profile.errors.authenticationRequired');
                this.isLoading.set(false);
                return;
            }

            const keycloakProfile = await this.keycloak.loadUserProfile();
            const userProfile: UserProfile = {
                id: this.keycloak.subject || '',
                username: keycloakProfile.username || '',
                email: keycloakProfile.email || '',
                firstName: keycloakProfile.firstName || '',
                lastName: keycloakProfile.lastName || '',
                displayName: `${keycloakProfile.firstName} ${keycloakProfile.lastName}`.trim() || keycloakProfile.username || '',
                language: this.extractLanguageFromAttributes(keycloakProfile.attributes) || 'en',
                attributes: this.convertAttributes(keycloakProfile.attributes)
            };

            this.user.set(userProfile);
            this.isLoading.set(false);
        } catch (error) {
            console.error('Failed to load user profile:', error);
            this.showError('user.profile.errors.failedToLoadProfile');
            this.isLoading.set(false);
        }
    }

    openAccountManagement() {
        try {
            if (!this.keycloak.authenticated) {
                this.showError('user.profile.errors.authenticationRequired');
                return;
            }
            this.keycloak.createLoginUrl().then(url => {
                const loginUrl = `${url}&kc_action=UPDATE_PROFILE`
                window.location.href = loginUrl;
            });
        }
        catch (error) {
            console.error('All methods failed:', error);
            this.showError('user.profile.errors.accountManagementUnavailable');
        }
    }

    openPasswordManagement() {
        try {
            if (!this.keycloak.authenticated) {
                this.showError('user.profile.errors.passwordAuthenticationRequired');
                return;
            }
            this.keycloak.createLoginUrl().then(url => {
                const changePasswordUrl = `${url}&kc_action=UPDATE_PASSWORD`
                window.location.href = changePasswordUrl;
            });
        }
        catch (error) {
            this.showError('user.profile.errors.passwordChangeUnavailable');
        }
    }


    private showSuccess(message: string) {
        this.messageService.add({
            severity: 'success',
            summary: 'Success',
            detail: message,
            life: 3000
        });
    }

    private showError(messageKey: string) {
        const translatedMessage = this.translateService.instant(messageKey);
        const errorTitle = this.translateService.instant('globals.error');
        this.messageService.add({
            severity: 'error',
            summary: errorTitle,
            detail: translatedMessage,
            life: 5000
        });
    }

    private extractLanguageFromAttributes(attributes: Record<string, unknown> | undefined): string | undefined {
        if (!attributes || !attributes['locale']) {
            return undefined;
        }

        const locale = attributes['locale'];
        if (Array.isArray(locale) && locale.length > 0) {
            return String(locale[0]);
        }

        return String(locale);
    }

    private convertAttributes(attributes: Record<string, unknown> | undefined): { [key: string]: string[] } | undefined {
        if (!attributes) {
            return undefined;
        }

        const converted: { [key: string]: string[] } = {};

        Object.entries(attributes).forEach(([key, value]) => {
            if (Array.isArray(value)) {
                converted[key] = value.map(v => String(v));
            } else if (value !== undefined && value !== null) {
                converted[key] = [String(value)];
            }
        });

        return Object.keys(converted).length > 0 ? converted : undefined;
    }

}

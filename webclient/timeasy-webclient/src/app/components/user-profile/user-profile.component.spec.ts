import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { provideTranslateService, TranslateLoader } from '@ngx-translate/core';
import { MessageService } from '@openng/optimus-ui/api';
import { of } from 'rxjs';
import Keycloak from 'keycloak-js';
import { AccountDeletionInfo } from '../../models/account.model';
import { AccountService } from '../../services/account.service';
import { BillingService } from '../../services/billing.service';
import { UserProfileComponent } from './user-profile.component';

describe('UserProfileComponent account deletion', () => {
    function setup(info: AccountDeletionInfo) {
        const keycloak = {
            authenticated: true,
            subject: 'user-1',
            loadUserProfile: () => Promise.resolve({
                username: 'user',
                email: 'user@example.com',
                firstName: 'Test',
                lastName: 'User',
                attributes: {}
            }),
            login: vi.fn().mockName('login').mockResolvedValue(undefined),
            logout: vi.fn().mockName('logout').mockResolvedValue(undefined),
            clearToken: vi.fn().mockName('clearToken')
        };
        const accountService = {
            getDeletionInfo: () => of(info),
            deleteAccount: vi.fn().mockName('deleteAccount').mockReturnValue(of({
                deleted: true,
                subscription: { cancelled: 0, storeSubscriptions: [] }
            }))
        };
        const billingService = {
            billingEnabled: signal(false),
            loadBillingStatus: () => of({ enabled: false }),
            getManagementURL: () => of(null)
        };

        TestBed.configureTestingModule({
            imports: [UserProfileComponent],
            providers: [
                provideNoopAnimations(),
                provideTranslateService({ loader: { provide: TranslateLoader, useValue: { getTranslation: () => of({}) } } }),
                { provide: Keycloak, useValue: keycloak },
                { provide: AccountService, useValue: accountService },
                { provide: BillingService, useValue: billingService },
                MessageService
            ]
        });

        const fixture = TestBed.createComponent(UserProfileComponent);
        return { fixture, keycloak, accountService };
    }

    async function create(info: AccountDeletionInfo) {
        const result = setup(info);
        result.fixture.detectChanges();
        await result.fixture.whenStable();
        return result;
    }

    it('hides the delete action when the server cannot delete accounts', async () => {
        const { fixture } = await create({
            enabled: false,
            subscriptions: [],
            data: { projects: 0, timeEntries: 0, teams: 0 }
        });

        expect(fixture.componentInstance.deletionInfo()?.enabled).toBe(false);
    });

    it('requires the literal DELETE confirmation before deleting', async () => {
        const { fixture, accountService } = await create({
            enabled: true,
            subscriptions: [],
            data: { projects: 1, timeEntries: 2, teams: 0 }
        });
        const component = fixture.componentInstance;

        component.openDeleteDialog();
        expect(component.canDelete()).toBe(false);

        component.confirmationText.set('DELET');
        expect(component.canDelete()).toBe(false);

        component.confirmationText.set('DELETE');
        expect(component.canDelete()).toBe(true);

        component.deleteAccount();
        expect(accountService.deleteAccount).toHaveBeenCalledTimes(1);
    });

    it('requires acknowledging a store subscription that is not cancelled automatically', async () => {
        const { fixture } = await create({
            enabled: true,
            subscriptions: [{ store: 'app_store', willBeCancelled: false }],
            data: { projects: 0, timeEntries: 0, teams: 0 }
        });
        const component = fixture.componentInstance;

        component.confirmationText.set('DELETE');
        expect(component.canDelete()).toBe(false);

        component.acknowledgeStoreSubscription.set(true);
        expect(component.canDelete()).toBe(true);
    });

    it('does not require acknowledgement for web subscriptions cancelled by the server', async () => {
        const { fixture } = await create({
            enabled: true,
            subscriptions: [{ store: 'paddle', willBeCancelled: true }],
            data: { projects: 0, timeEntries: 0, teams: 0 }
        });
        const component = fixture.componentInstance;

        component.confirmationText.set('DELETE');
        expect(component.canDelete()).toBe(true);
    });
});

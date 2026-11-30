import {TestBed} from '@angular/core/testing';
import {provideRouter, Router} from '@angular/router';
import {provideTranslateService, TranslateLoader} from '@ngx-translate/core';
import {signal} from '@angular/core';
import {of} from 'rxjs';
import {LandingComponent} from './landing.component';
import {BillingService} from '../../services/billing.service';
import {PublicConfigService} from '../../services/public-config.service';

describe('LandingComponent', () => {
  function setup(billingEnabled: boolean) {
    const billingService = {
      billingEnabled: signal<boolean | null>(billingEnabled),
      loadBillingStatus: () => of({enabled: billingEnabled}),
      getPublicPackages: vi.fn().mockResolvedValue({monthly: null, annual: null})
    };
    const publicConfig = {productName: signal('example')};

    TestBed.configureTestingModule({
      imports: [LandingComponent],
      providers: [
        provideRouter([]),
        provideTranslateService({loader: {provide: TranslateLoader, useValue: {getTranslation: () => of({})}}}),
        {provide: BillingService, useValue: billingService},
        {provide: PublicConfigService, useValue: publicConfig}
      ]
    });

    const fixture = TestBed.createComponent(LandingComponent);
    fixture.detectChanges();
    return {fixture, component: fixture.componentInstance, billingService};
  }

  it('sends visitors to the login page', () => {
    const {component} = setup(true);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    component.signIn();

    expect(navigate).toHaveBeenCalledWith(['/login']);
  });

  it('sends visitors to the registration page', () => {
    const {component} = setup(true);
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    component.signUp();

    expect(navigate).toHaveBeenCalledWith(['/register']);
  });

  it('does not load prices when billing is disabled', () => {
    const {fixture, billingService} = setup(false);

    expect(billingService.getPublicPackages).not.toHaveBeenCalled();
    expect(fixture.nativeElement.querySelector('.landing-plans')).toBeNull();
  });
});

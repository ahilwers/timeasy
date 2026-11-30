import {TestBed} from '@angular/core/testing';
import {provideRouter, Router} from '@angular/router';
import Keycloak from 'keycloak-js';
import {signal} from '@angular/core';
import {landingGuard} from './landing.guard';
import {PublicConfigService} from '../services/public-config.service';

describe('landingGuard', () => {
  function setup(landingEnabled: boolean, authenticated: boolean) {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        {provide: PublicConfigService, useValue: {landingEnabled: signal(landingEnabled)}},
        {provide: Keycloak, useValue: {authenticated}}
      ]
    });
    return TestBed.runInInjectionContext(() => landingGuard({} as never, {} as never));
  }

  it('shows the landing page to anonymous visitors when it is enabled', () => {
    expect(setup(true, false)).toBe(true);
  });

  it('sends authenticated users to the dashboard', () => {
    const result = setup(true, true);
    expect(result).toEqual(TestBed.inject(Router).parseUrl('/dashboard'));
  });

  it('sends anonymous visitors to the dashboard when the landing page is disabled', () => {
    const result = setup(false, false);
    expect(result).toEqual(TestBed.inject(Router).parseUrl('/dashboard'));
  });
});

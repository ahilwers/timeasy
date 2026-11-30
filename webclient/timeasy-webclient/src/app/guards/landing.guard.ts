import {inject} from '@angular/core';
import {CanActivateFn, Router} from '@angular/router';
import Keycloak from 'keycloak-js';
import {PublicConfigService} from '../services/public-config.service';

/**
 * Guards the app root. When the server enables the public landing page it is
 * shown to anonymous visitors; authenticated users and self-hosted instances
 * (landing disabled) go straight to the dashboard, which enforces the login as
 * before.
 */
export const landingGuard: CanActivateFn = () => {
  const router = inject(Router);
  const keycloak = inject(Keycloak);
  const publicConfig = inject(PublicConfigService);

  if (!publicConfig.landingEnabled() || keycloak.authenticated) {
    return router.parseUrl('/dashboard');
  }
  return true;
};

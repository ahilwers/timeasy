import {ApplicationConfig, LOCALE_ID, inject, provideAppInitializer} from '@angular/core';
import {provideHttpClient, withInterceptors, withXhr} from '@angular/common/http';
import {appRoutes} from './app.routes';
import {
  AutoRefreshTokenService,
  createInterceptorCondition,
  INCLUDE_BEARER_TOKEN_INTERCEPTOR_CONFIG,
  IncludeBearerTokenCondition,
  includeBearerTokenInterceptor,
  provideKeycloak,
  UserActivityService,
  withAutoRefreshToken
} from 'keycloak-angular';
import {provideAnimationsAsync} from '@angular/platform-browser/animations/async';
import {provideOptimus} from '@openng/optimus-ui/config';
import {ColorPreset} from './color.preset';
import localeDe from '@angular/common/locales/de';
import {registerLocaleData} from '@angular/common';
import {provideTranslateService, TranslateLoader} from '@ngx-translate/core';
import {TranslateHttpLoader, TRANSLATE_HTTP_LOADER_CONFIG} from '@ngx-translate/http-loader';
import {MessageService} from '@openng/optimus-ui/api';
import Keycloak, {KeycloakInitOptions} from 'keycloak-js';
import { environment } from '../environments/environment';
import { licenseErrorInterceptor } from './interceptors/license-error.interceptor';
import {PublicConfigService} from './services/public-config.service';
import {forgetSessionHint, hasSessionHint, rememberSessionHint} from './utils/session-hint';

/**
 * Keycloak initialization options. On self-hosted instances (no public landing
 * page) they stay as before: every page load checks for an existing SSO
 * session. On the hosted service the public landing page must be visible to
 * anonymous visitors, so the mandatory redirect to the login server is skipped
 * unless this browser recently had a session (see session-hint.ts). The object
 * is mutated by the initializer below; keycloak-angular reads it after the
 * initializers have run.
 */
const keycloakInitOptions: KeycloakInitOptions = {
  onLoad: 'check-sso',
  enableLogging: true,
  checkLoginIframe: false
};

export const provideKeycloakAngular = () => [
  // Runs before Keycloak initialization (initializers run in registration
  // order): decide whether an existing SSO session may be restored.
  provideAppInitializer(async () => {
    const config = await inject(PublicConfigService).load();
    keycloakInitOptions.onLoad = config.landing.enabled && !hasSessionHint() ? undefined : 'check-sso';
  }),
  provideKeycloak({
    config: {
      url: environment.authUrl,
      realm: 'timeasy',
      clientId: 'timeasy-webclient'
    },
    initOptions: keycloakInitOptions,
    features: [
      withAutoRefreshToken({
        onInactivityTimeout: 'logout',
        sessionTimeout: 60000
      })
    ],
    providers: [AutoRefreshTokenService, UserActivityService]
  }),
  // Runs after Keycloak initialization (initializers run in registration order):
  // keep the session hint in sync with the actual authentication state.
  provideAppInitializer(() => {
    if (inject(Keycloak).authenticated) {
      rememberSessionHint();
    } else {
      forgetSessionHint();
    }
  })
];

const apiUrl = environment.apiUrl.replace(/\/$/, '');
const urlCondition = createInterceptorCondition<IncludeBearerTokenCondition>({
  urlPattern: new RegExp(`^${apiUrl.replace(/[-/\\^$*+?.()|[\]{}]/g, '\\$&')}(\\/.*)?$`, 'i'),
  bearerPrefix: 'Bearer'
});

registerLocaleData(localeDe);
const supportedLocales = ['en-US', 'de-DE'];
const userLocale = navigator.language;
const locale = supportedLocales.includes(userLocale) ? userLocale : 'en-US';



export const appConfig: ApplicationConfig = {
  providers: [
    appRoutes,
    {
      provide: INCLUDE_BEARER_TOKEN_INTERCEPTOR_CONFIG,
      useValue: [urlCondition]
    },
    provideHttpClient(withXhr(), withInterceptors([includeBearerTokenInterceptor, licenseErrorInterceptor])),
    ...provideKeycloakAngular(),
    provideAnimationsAsync(),
    provideOptimus({
      theme: {
        preset: ColorPreset,
        options: {
          darkModeSelector: 'system'
        }
      },
      ripple: true
    }),
    { provide: LOCALE_ID, useValue: locale },
    provideTranslateService({
      lang: 'en',
      fallbackLang: 'en',
      loader: {
        provide: TranslateLoader,
        useClass: TranslateHttpLoader,
      },
    }),
    { provide: TRANSLATE_HTTP_LOADER_CONFIG, useValue: { resources: [{ prefix: './i18n/', suffix: '.json' }] } },
    MessageService
  ],
};

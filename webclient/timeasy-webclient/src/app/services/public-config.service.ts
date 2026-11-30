import {computed, inject, Injectable, signal} from '@angular/core';
import {HttpClient} from '@angular/common/http';
import {firstValueFrom, timeout} from 'rxjs';
import {environment} from '../../environments/environment';

export interface LandingConfig {
  enabled: boolean;
  productName?: string | null;
  legalBaseUrl?: string | null;
}

export interface PublicConfig {
  landing: LandingConfig;
}

/** Configuration used when the server does not answer or does not opt in. */
const DISABLED: PublicConfig = {landing: {enabled: false}};

/** How long the app waits for the public config before falling back to the default. */
const LOAD_TIMEOUT_MS = 2000;

/**
 * Public runtime configuration of the server this client talks to.
 *
 * Self-hosted instances do not enable the public landing page, so the default
 * is "off" and the client behaves exactly like a build without one. The hosted
 * service enables it on the server, which keeps the web image
 * environment-neutral and no branding or legal links of the hosted service in
 * this repository.
 */
@Injectable({
  providedIn: 'root'
})
export class PublicConfigService {
  private readonly http = inject(HttpClient);
  private readonly config = signal<PublicConfig>(DISABLED);
  private loadPromise: Promise<PublicConfig> | null = null;

  readonly landingEnabled = computed(() => this.config().landing.enabled);
  /** Product name for the landing page; falls back to the app name. */
  readonly productName = computed(() => this.config().landing.productName || 'timeasy');
  /** Base URL (e.g. https://example.org) for terms, privacy and refund pages. */
  readonly legalBaseUrl = computed(() => this.config().landing.legalBaseUrl || null);

  /**
   * Loads the public config once. Never rejects: an unreachable or
   * misconfigured server falls back to "landing disabled".
   */
  load(): Promise<PublicConfig> {
    if (!this.loadPromise) {
      this.loadPromise = this.fetchConfig();
    }
    return this.loadPromise;
  }

  /** Builds a link to a legal page (terms, privacy, refunds, imprint). */
  legalLink(page: 'terms' | 'privacy' | 'refunds' | 'imprint', language: string): string | null {
    const baseUrl = this.legalBaseUrl();
    if (!baseUrl) {
      return null;
    }
    const lang = language.toLowerCase().startsWith('de') ? 'de' : 'en';
    return `${baseUrl}/${lang}/${page}`;
  }

  private async fetchConfig(): Promise<PublicConfig> {
    const url = `${environment.apiUrl.replace(/\/$/, '')}/public/config`;
    try {
      const response = await firstValueFrom(this.http.get<PublicConfig>(url).pipe(timeout(LOAD_TIMEOUT_MS)));
      this.config.set({
        landing: {
          enabled: response?.landing?.enabled === true,
          productName: response?.landing?.productName ?? null,
          legalBaseUrl: response?.landing?.legalBaseUrl ?? null
        }
      });
    } catch {
      this.config.set(DISABLED);
    }
    return this.config();
  }
}

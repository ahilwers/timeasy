import {ChangeDetectionStrategy, Component, computed, inject} from '@angular/core';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {PublicConfigService} from '../../services/public-config.service';

interface LegalLink {
  label: string;
  url: string;
}

/**
 * Links to the operator's legal pages (terms, privacy, refunds, imprint).
 *
 * Rendered only when the server configures a legal base URL, so self-hosted
 * instances keep their footer unchanged and no page of the hosted service is
 * linked from the open source web client.
 */
@Component({
  selector: 'app-legal-links',
  standalone: true,
  imports: [TranslatePipe],
  templateUrl: './legal-links.component.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './legal-links.component.css'
})
export class LegalLinksComponent {
  private readonly publicConfig = inject(PublicConfigService);
  private readonly translateService = inject(TranslateService);

  readonly links = computed<LegalLink[]>(() => {
    const language = this.translateService.currentLang() ?? 'en';
    const pages: {label: string; page: 'terms' | 'privacy' | 'refunds' | 'imprint'}[] = [
      {label: 'legal.terms', page: 'terms'},
      {label: 'legal.privacy', page: 'privacy'},
      {label: 'legal.refunds', page: 'refunds'},
      {label: 'legal.imprint', page: 'imprint'}
    ];
    return pages
      .map(({label, page}) => ({label, url: this.publicConfig.legalLink(page, language)}))
      .filter((link): link is LegalLink => link.url !== null);
  });
}

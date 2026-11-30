import {ChangeDetectionStrategy, Component, OnInit, computed, inject, signal} from '@angular/core';
import {Router} from '@angular/router';
import {TranslatePipe} from '@ngx-translate/core';
import {ButtonModule} from '@openng/optimus-ui/button';
import {BillingService} from '../../services/billing.service';
import {PublicConfigService} from '../../services/public-config.service';
import {CardComponent} from '../card/card.component';

interface LandingFeature {
  icon: string;
  title: string;
  description: string;
}

/**
 * Public entry page shown to anonymous visitors when the server enables the
 * public landing page (hosted service). It describes the product and its
 * pricing without requiring an account, so reviewers and customers can inspect
 * the site before signing in. Self-hosted instances never see this page.
 */
@Component({
  selector: 'app-landing',
  standalone: true,
  imports: [TranslatePipe, CardComponent, ButtonModule],
  templateUrl: './landing.component.html',
  changeDetection: ChangeDetectionStrategy.Eager,
  styleUrl: './landing.component.css'
})
export class LandingComponent implements OnInit {
  private readonly router = inject(Router);
  private readonly billingService = inject(BillingService);
  private readonly publicConfig = inject(PublicConfigService);

  readonly productName = this.publicConfig.productName;
  readonly billingEnabled = computed(() => this.billingService.billingEnabled() === true);
  readonly monthlyPrice = signal<string | null>(null);
  readonly annualPrice = signal<string | null>(null);

  readonly features: LandingFeature[] = [
    {icon: 'pi pi-clock', title: 'landing.features.tracking.title', description: 'landing.features.tracking.description'},
    {icon: 'pi pi-clipboard', title: 'landing.features.projects.title', description: 'landing.features.projects.description'},
    {icon: 'pi pi-chart-bar', title: 'landing.features.reports.title', description: 'landing.features.reports.description'}
  ];

  ngOnInit(): void {
    this.billingService.loadBillingStatus().subscribe(() => {
      if (this.billingEnabled()) {
        this.loadPrices();
      }
    });
  }

  signIn(): void {
    this.router.navigate(['/login']);
  }

  signUp(): void {
    this.router.navigate(['/register']);
  }

  private loadPrices(): void {
    this.billingService.getPublicPackages().then(({monthly, annual}) => {
      this.monthlyPrice.set(monthly?.webBillingProduct.price.formattedPrice ?? null);
      this.annualPrice.set(annual?.webBillingProduct.price.formattedPrice ?? null);
    }).catch(() => {
      // Prices are informative only; signed-in users see the live price in the checkout.
    });
  }
}

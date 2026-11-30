import {provideRouter, Routes} from '@angular/router';
import {canActivateAuth} from './guards/auth.guard';
import {landingGuard} from './guards/landing.guard';

const routes: Routes = [
  { path: 'register', canActivate: [canActivateAuth], data: { authAction: 'register' }, children: [] },
  { path: 'login', canActivate: [canActivateAuth], data: { authAction: 'login' }, children: [] },
  { path: 'forbidden', loadComponent: () => import('./components/forbidden/forbidden.component').then(m => m.ForbiddenComponent) },
  // Old paywall route kept as a redirect so existing bookmarks/links keep working
  { path: 'no-license', redirectTo: '/upgrade' },
  {
    path: 'upgrade',
    loadComponent: () => import('./components/billing/upgrade/upgrade.component').then(m => m.UpgradeComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'upgrade/success',
    loadComponent: () => import('./components/billing/upgrade-success/upgrade-success.component').then(m => m.UpgradeSuccessComponent),
    canActivate: [canActivateAuth],
  },
  {
    // Public landing page when the server enables it (hosted service); otherwise
    // the guard redirects to the dashboard, which requires authentication.
    path: '',
    canActivate: [landingGuard],
    loadComponent: () => import('./components/landing/landing.component').then(m => m.LandingComponent),
  },
  {
    path: 'dashboard',
    loadComponent: () => import('./components/dashboard/dashboard.component').then(m => m.DashboardComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'admin',
    loadComponent: () => import('./components/admin/admin.component').then(m => m.AdminComponent),
    canActivate: [canActivateAuth],
    data: { role: 'admin' }
  },
  {
    path: 'user',
    loadComponent: () => import('./components/user-profile/user-profile.component').then(m => m.UserProfileComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'user/external-accounts',
    loadComponent: () => import('./components/user-profile/external-accounts/external-accounts.component').then(m => m.ExternalAccountsComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'projects',
    loadComponent: () => import('./components/project/project-list/project-list.component').then(m => m.ProjectListComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'projects/edit/:projectId',
    loadComponent: () => import('./components/project/project-form/project-form.component').then(m => m.ProjectFormComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'projects/add',
    loadComponent: () => import('./components/project/project-form/project-form.component').then(m => m.ProjectFormComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'timeentries',
    loadComponent: () => import('./components/time-entry/time-entry-list/time-entry-list.component').then(m => m.TimeEntryListComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'timeentries/edit/:timeEntryId',
    loadComponent: () => import('./components/time-entry/time-entry-form/time-entry-form.component').then(m => m.TimeEntryFormComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'timeentries/add',
    loadComponent: () => import('./components/time-entry/time-entry-form/time-entry-form.component').then(m => m.TimeEntryFormComponent),
    canActivate: [canActivateAuth],
  },
  {
    path: 'statistics/weeklyoverview',
    loadComponent: () => import('./components/statistics/weekly-overview/weekly-overview.component').then(m => m.WeeklyOverviewComponent),
    canActivate: [canActivateAuth],
  },
  { path: '**', redirectTo: '' },
];

export const appRoutes = provideRouter(routes);



import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { environment } from '../../environments/environment';
import { AccountDeletionInfo, AccountDeletionResult } from '../models/account.model';

/**
 * Account deletion endpoints. They are deliberately outside the subscription
 * middleware on the server: a user without an active subscription must still be
 * able to delete their account.
 */
@Injectable({
  providedIn: 'root'
})
export class AccountService {
  private readonly http = inject(HttpClient);
  private readonly apiUrl = environment.apiUrl;

  getDeletionInfo(): Observable<AccountDeletionInfo> {
    return this.http.get<AccountDeletionInfo>(`${this.apiUrl}/account/deletion-info`);
  }

  deleteAccount(): Observable<AccountDeletionResult> {
    return this.http.delete<AccountDeletionResult>(`${this.apiUrl}/account`, {
      body: { confirmation: 'DELETE' }
    });
  }
}

<script>
  import { loginUser } from '../services/api.js';
  import { setAuth } from '../stores/auth.js';

  let email = '';
  let password = '';
  let loading = false;
  let error = '';

  async function handleLogin() {
    error = '';
    loading = true;

    try {
      const data = await loginUser(email, password);
      setAuth(data);
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  const showDevQuickFill = import.meta.env.DEV;

  function fillAdmin() {
    if (!import.meta.env.DEV) return;
    email = 'admin1@isaretle.org';
    password = 'AdminPassword123!';
  }

  function fillReferee() {
    if (!import.meta.env.DEV) return;
    email = 'hakem1@isaretle.org';
    password = 'HakemSifre123!';
  }

  function fillUser() {
    if (!import.meta.env.DEV) return;
    email = 'ahmet@example.com';
    password = 'GuvenliSifre123!';
  }
</script>

<div class="card">
  <div class="card-header">
    <h3>Kullanıcı Oturumu</h3>
    <p class="desc">Sistemde kayıtlı e-posta ve şifrenizi giriniz.</p>
  </div>

  {#if error}
    <div class="gov-alert error">{error}</div>
  {/if}

  <form on:submit|preventDefault={handleLogin}>
    <div class="form-group">
      <label for="login-email">E-Posta Adresi</label>
      <input
        id="login-email"
        type="email"
        placeholder="ornek@kurum.org"
        bind:value={email}
        required
      />
    </div>

    <div class="form-group">
      <label for="login-password">Giriş Şifresi</label>
      <input
        id="login-password"
        type="password"
        placeholder="••••••••"
        bind:value={password}
        required
      />
    </div>

    <button type="submit" class="primary-btn" disabled={loading}>
      {loading ? 'Doğrulanıyor...' : 'Giriş Yap'}
    </button>
  </form>

  {#if showDevQuickFill}
    <div class="quick-fill">
      <span class="quick-label">Geliştirme Test Hesapları:</span>
      <div class="quick-btns">
        <button type="button" class="chip-btn" on:click={fillUser}>Katılımcı</button>
        <button type="button" class="chip-btn" on:click={fillReferee}>Uzman</button>
        <button type="button" class="chip-btn" on:click={fillAdmin}>Yönetici</button>
      </div>
    </div>
  {/if}
</div>

<style>
  .card {
    background: #ffffff;
    padding: 24px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.05);
  }

  .card-header {
    margin-bottom: 20px;
    border-bottom: 1px solid #e2e8f0;
    padding-bottom: 12px;
  }

  h3 {
    margin: 0 0 4px;
    font-size: 16px;
    font-weight: 700;
    color: #0f172a;
    letter-spacing: -0.01em;
  }

  .desc {
    margin: 0;
    font-size: 13px;
    color: #64748b;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 16px;
  }

  label {
    font-size: 12px;
    font-weight: 600;
    color: #334155;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  input {
    padding: 9px 12px;
    border-radius: 4px;
    border: 1px solid #cbd5e1;
    font-size: 14px;
    color: #0f172a;
    background: #ffffff;
    outline: none;
    transition: border-color 0.15s;
  }

  input:focus {
    border-color: #0f172a;
    box-shadow: 0 0 0 1px #0f172a;
  }

  .primary-btn {
    width: 100%;
    padding: 11px;
    background: #0f172a;
    color: #ffffff;
    border: 1px solid #0f172a;
    border-radius: 4px;
    font-weight: 600;
    font-size: 14px;
    cursor: pointer;
    transition: background-color 0.15s;
  }

  .primary-btn:hover:not(:disabled) {
    background: #1e293b;
  }

  .primary-btn:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .quick-fill {
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid #e2e8f0;
  }

  .quick-label {
    font-size: 11px;
    color: #64748b;
    display: block;
    margin-bottom: 8px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .quick-btns {
    display: flex;
    gap: 8px;
  }

  .chip-btn {
    flex: 1;
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    padding: 6px 8px;
    border-radius: 4px;
    font-size: 12px;
    font-weight: 600;
    color: #334155;
    cursor: pointer;
    text-align: center;
    transition: background-color 0.15s, border-color 0.15s;
  }

  .chip-btn:hover {
    background: #e2e8f0;
    border-color: #94a3b8;
  }
</style>

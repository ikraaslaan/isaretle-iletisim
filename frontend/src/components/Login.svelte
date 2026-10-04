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

  // Hızlı test için alanları otomatik dolduran yardımcı butonlar
  function fillAdmin() {
    email = 'admin1@isaretle.org';
    password = 'AdminPassword123!';
  }

  function fillReferee() {
    email = 'hakem1@isaretle.org';
    password = 'HakemSifre123!';
  }

  function fillUser() {
    email = 'ahmet@example.com';
    password = 'GuvenliSifre123!';
  }
</script>

<div class="card">
  <h3>Giriş Yap</h3>
  <p class="desc">Kullanıcı, Hakem veya Yönetici hesabınızla giriş yapın.</p>

  {#if error}
    <div class="alert error">{error}</div>
  {/if}

  <form on:submit|preventDefault={handleLogin}>
    <div class="form-group">
      <label for="login-email">E-Posta Adresi</label>
      <input
        id="login-email"
        type="email"
        placeholder="ornek@isaretle.org"
        bind:value={email}
        required
      />
    </div>

    <div class="form-group">
      <label for="login-password">Şifre</label>
      <input
        id="login-password"
        type="password"
        placeholder="••••••••"
        bind:value={password}
        required
      />
    </div>

    <button type="submit" class="primary-btn" disabled={loading}>
      {loading ? 'Giriş Yapılıyor...' : 'Giriş Yap'}
    </button>
  </form>

  <div class="quick-fill">
    <span>Hızlı Test Butonları:</span>
    <div class="quick-btns">
      <button type="button" class="chip-btn" on:click={fillUser}>👤 Kullanıcı (User) Doldur</button>
      <button type="button" class="chip-btn" on:click={fillAdmin}>👑 Admin 1 Doldur</button>
      <button type="button" class="chip-btn" on:click={fillReferee}>⚖️ Hakem 1 Doldur</button>
    </div>
  </div>
</div>

<style>
  .card {
    background: white;
    padding: 28px;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 4px 12px rgba(0, 0, 0, 0.04);
  }

  h3 {
    margin: 0 0 6px;
    font-size: 20px;
    color: #0f172a;
  }

  .desc {
    margin: 0 0 20px;
    font-size: 14px;
    color: #64748b;
  }

  .form-group {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: 16px;
  }

  label {
    font-size: 13px;
    font-weight: 600;
    color: #334155;
  }

  input {
    padding: 10px 14px;
    border-radius: 10px;
    border: 1px solid #cbd5e1;
    font-size: 14px;
    outline: none;
    transition: border-color 0.2s;
  }

  input:focus {
    border-color: #3b82f6;
  }

  .primary-btn {
    width: 100%;
    padding: 12px;
    background: #172033;
    color: white;
    border: none;
    border-radius: 10px;
    font-weight: 600;
    font-size: 15px;
    cursor: pointer;
    transition: opacity 0.2s;
  }

  .primary-btn:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .alert {
    padding: 10px 14px;
    border-radius: 8px;
    font-size: 13px;
    margin-bottom: 16px;
  }

  .alert.error {
    background: #fef2f2;
    color: #dc2626;
    border: 1px solid #fecaca;
  }

  .quick-fill {
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px dashed #e2e8f0;
  }

  .quick-fill span {
    font-size: 12px;
    color: #64748b;
    display: block;
    margin-bottom: 8px;
    font-weight: 600;
  }

  .quick-btns {
    display: flex;
    gap: 8px;
  }

  .chip-btn {
    background: #f1f5f9;
    border: 1px solid #cbd5e1;
    padding: 6px 10px;
    border-radius: 6px;
    font-size: 12px;
    font-weight: 600;
    color: #334155;
    cursor: pointer;
  }

  .chip-btn:hover {
    background: #e2e8f0;
  }
</style>

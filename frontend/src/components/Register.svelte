<script>
  import { registerUser } from '../services/api.js';
  import { setAuth } from '../stores/auth.js';

  let fullName = '';
  let email = '';
  let password = '';
  let loading = false;
  let error = '';

  async function handleRegister() {
    error = '';
    loading = true;

    try {
      const data = await registerUser(fullName, email, password);
      setAuth(data);
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
</script>

<div class="card">
  <div class="card-header">
    <h3>Yeni Katılımcı Kaydı</h3>
    <p class="desc">Veri toplama projesine veri sağlayıcı olarak kaydolun.</p>
  </div>

  {#if error}
    <div class="gov-alert error">{error}</div>
  {/if}

  <form on:submit|preventDefault={handleRegister}>
    <div class="form-group">
      <label for="reg-name">Ad ve Soyad</label>
      <input
        id="reg-name"
        type="text"
        placeholder="Örn: Ahmet Yılmaz"
        bind:value={fullName}
        required
      />
    </div>

    <div class="form-group">
      <label for="reg-email">E-Posta Adresi</label>
      <input
        id="reg-email"
        type="email"
        placeholder="ornek@kurum.org"
        bind:value={email}
        required
      />
    </div>

    <div class="form-group">
      <label for="reg-password">Şifre (En az 6 karakter)</label>
      <input
        id="reg-password"
        type="password"
        placeholder="••••••••"
        bind:value={password}
        minlength="6"
        required
      />
    </div>

    <button type="submit" class="primary-btn" disabled={loading}>
      {loading ? 'Kaydediliyor...' : 'Hesabı Oluştur'}
    </button>
  </form>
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
</style>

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
      // Kayıt başarılı olunca doğrudan oturumu aç
      setAuth(data);
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
</script>

<div class="card">
  <h3>Yeni Hesap Oluştur</h3>
  <p class="desc">İşaret dili veri toplama platformuna katılımcı olarak katılın.</p>

  {#if error}
    <div class="alert error">{error}</div>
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
        placeholder="ahmet@example.com"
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
      {loading ? 'Kayıt Yapılıyor...' : 'Kayıt Ol'}
    </button>
  </form>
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
</style>

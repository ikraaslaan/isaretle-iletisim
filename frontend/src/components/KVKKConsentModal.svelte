<script>
  import { createEventDispatcher } from 'svelte';

  export let open = false;
  export let version = 'v1.0';
  export let showAcceptButton = false;

  const dispatch = createEventDispatcher();

  function handleClose() {
    dispatch('close');
  }

  function handleAccept() {
    dispatch('accept');
  }

  function handleKeydown(e) {
    if (open && e.key === 'Escape') {
      handleClose();
    }
  }
</script>

<svelte:window on:keydown={handleKeydown} />

{#if open}
  <div class="kvkk-backdrop" role="dialog" aria-modal="true" aria-labelledby="kvkk-modal-title">
    <div class="kvkk-modal">
      <div class="kvkk-head">
        <div>
          <span class="kvkk-badge">6698 SAYILI KVKK • SÜRÜM {version.toUpperCase()}</span>
          <h3 id="kvkk-modal-title">KVKK Aydınlatma Metni ve Biyometrik Veri Açık Rıza Beyanı</h3>
        </div>
        <button type="button" class="kvkk-close" on:click={handleClose} aria-label="Kapat">✕</button>
      </div>

      <div class="kvkk-body">
        <section>
          <h4>1. Veri Sorumlusu ve Amaç</h4>
          <p>
            <strong>İşaretle İletişim — Türk İşaret Dili (TİD) Veri ve Doğrulama Portalı</strong> kapsamında yüklediğiniz
            fotoğraf ve kısa işaret dili videoları; Türk İşaret Dili yapay zeka tanıma modellerinin eğitilmesi, akademik
            araştırma yürütülmesi ve erişilebilirlik teknolojilerinin geliştirilmesi amacıyla işlenmektedir.
          </p>
        </section>

        <section>
          <h4>2. İşlenen Kişisel ve Özel Nitelikli Veriler</h4>
          <ul>
            <li><strong>Kimlik ve İletişim:</strong> Ad-soyad, e-posta adresi, hesap rolü ve oturum kayıtları.</li>
            <li><strong>Görsel / Biyometrik Nitelikli Veri:</strong> İşaret dili hareketini içeren kırpılmış el fotoğrafları ile el, kol ve yüz/mimik görüntüsü içerebilen kısa sessiz (audio=false) videolar.</li>
            <li><strong>İşlem Güvenliği ve Rıza Logu:</strong> Onay sürümü, onay tarihi/saati, IP adresi ve tarayıcı bilgisi.</li>
          </ul>
        </section>

        <section>
          <h4>3. Veri Güvenliği ve Saklama Tedbirleri</h4>
          <ul>
            <li>Yüklenen görseller sunucuda yeniden kodlanarak cihaz modeli ve konum (EXIF/GPS) üst verilerinden arındırılır.</li>
            <li>Medya dosyaları herkese açık sunulmaz; yalnızca yetkili uzmanlar, yöneticiler ve ilgili katılımcı tarafından kısa süreli imzalı bağlantılarla görüntülenebilir.</li>
            <li>Videolar ses kaydı olmadan kaydedilir ve yalnızca kalite denetimi (yerel AI ön kontrol + uzman incelemesi) ile veri seti arşivi süreçlerinde kullanılır.</li>
          </ul>
        </section>

        <section>
          <h4>4. KVKK Madde 11 Kapsamındaki Haklarınız</h4>
          <p>
            6698 sayılı Kişisel Verilerin Korunması Kanunu'nun 11. maddesi uyarınca; verilerinizin işlenip işlenmediğini
            öğrenme, işlenme amacını sorgulama, taslak aşamasındaki gönderilerinizi silme, açık rızanızı geri çekme ve
            verilerinizin anonimleştirilmesini veya silinmesini talep etme haklarına sahipsiniz.
          </p>
        </section>

        <div class="consent-box-summary">
          <strong>Açık Rıza Beyanı:</strong> Yukarıdaki Aydınlatma Metni'ni okuduğumu; sisteme yükleyeceğim el/yüz görüntüsü
          içeren fotoğraf ve videoların Türk İşaret Dili akademik araştırma ve yapay zeka veri seti geliştirme amaçlarıyla
          işlenmesine, uzmanlarca doğrulanmasına ve arşivlenmesine özgür irademle <strong>açık rıza verdiğimi</strong> kabul
          ve beyan ederim.
        </div>
      </div>

      <div class="kvkk-foot">
        <button type="button" class="btn-outline" on:click={handleClose}>Kapat</button>
        {#if showAcceptButton}
          <button type="button" class="btn-accept" on:click={handleAccept}>
            Okudum, Açık Rıza Veriyorum
          </button>
        {/if}
      </div>
    </div>
  </div>
{/if}

<style>
  .kvkk-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(15, 23, 42, 0.65);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
    z-index: 2000;
  }

  .kvkk-modal {
    width: 100%;
    max-width: 680px;
    max-height: 88vh;
    background: #ffffff;
    border-radius: 6px;
    border: 1px solid #cbd5e1;
    box-shadow: 0 20px 40px rgba(15, 23, 42, 0.25);
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .kvkk-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 12px;
    padding: 18px 20px;
    background: #0f172a;
    color: #ffffff;
  }

  .kvkk-badge {
    display: inline-block;
    font-size: 10.5px;
    font-weight: 700;
    letter-spacing: 0.06em;
    color: #93c5fd;
    background: #1e293b;
    border: 1px solid #334155;
    padding: 2px 7px;
    border-radius: 3px;
    margin-bottom: 6px;
  }

  .kvkk-head h3 {
    margin: 0;
    font-size: 15px;
    font-weight: 700;
    line-height: 1.35;
  }

  .kvkk-close {
    background: transparent;
    border: 1px solid #334155;
    color: #cbd5e1;
    border-radius: 4px;
    padding: 4px 9px;
    font-size: 13px;
    cursor: pointer;
  }

  .kvkk-close:hover {
    background: #1e293b;
    color: #ffffff;
  }

  .kvkk-body {
    padding: 18px 20px;
    overflow-y: auto;
    font-size: 13px;
    line-height: 1.6;
    color: #334155;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .kvkk-body h4 {
    margin: 0 0 6px;
    font-size: 13.5px;
    font-weight: 700;
    color: #0f172a;
  }

  .kvkk-body p {
    margin: 0;
  }

  .kvkk-body ul {
    margin: 0;
    padding-left: 18px;
    display: flex;
    flex-direction: column;
    gap: 5px;
  }

  .consent-box-summary {
    background: #f8fafc;
    border: 1px solid #cbd5e1;
    border-left: 4px solid #0f172a;
    padding: 12px 14px;
    border-radius: 4px;
    color: #0f172a;
    font-size: 12.5px;
  }

  .kvkk-foot {
    padding: 14px 20px;
    background: #f8fafc;
    border-top: 1px solid #e2e8f0;
    display: flex;
    justify-content: flex-end;
    gap: 10px;
  }

  .btn-outline {
    background: #ffffff;
    border: 1px solid #cbd5e1;
    color: #334155;
    padding: 8px 14px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
  }

  .btn-outline:hover {
    background: #f1f5f9;
  }

  .btn-accept {
    background: #0f172a;
    border: 1px solid #0f172a;
    color: #ffffff;
    padding: 8px 16px;
    border-radius: 4px;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
  }

  .btn-accept:hover {
    background: #1e293b;
  }
</style>

const API_BASE = '/api';

/**
 * Backend API isteklerini yöneten merkezi fonksiyon
 */
async function request(endpoint, options = {}) {
  const token = localStorage.getItem('token');
  const headers = {
    ...(options.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
    ...(options.headers || {}),
  };

  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  const response = await fetch(`${API_BASE}${endpoint}`, {
    ...options,
    headers,
  });

  const data = await response.json().catch(() => null);

  if (!response.ok) {
    const errorMsg = data?.detail || 'Sunucu ile iletişim kurulurken bir hata oluştu.';
    throw new Error(errorMsg);
  }

  return data;
}

// 1. Yeni Kullanıcı Kaydı (Register)
export function registerUser(fullName, email, password) {
  return request('/auth/register', {
    method: 'POST',
    body: JSON.stringify({
      full_name: fullName,
      email,
      password,
    }),
  });
}

// 2. Kullanıcı / Admin Girişi (Login)
export function loginUser(email, password) {
  return request('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ email, password }),
  });
}

// 3. Korumalı Kullanıcı Profili (Me)
export function getMe() {
  return request('/auth/me', {
    method: 'GET',
  });
}

// 4. Yönetici - Yeni Hakem Oluştur (Create Referee)
export function createReferee(fullName, email, password) {
  return request('/admin/referees', {
    method: 'POST',
    body: JSON.stringify({
      full_name: fullName,
      email,
      password,
    }),
  });
}

// 5. Yönetici - Hakemleri Listele (List Referees)
export function listReferees() {
  return request('/admin/referees', {
    method: 'GET',
  });
}

// 6. Yapay Zeka ile Fotoğraf Doğrulama (Ollama)
export function checkPhotoWithAI(signLabel, imageFile) {
  const formData = new FormData();
  formData.append('sign_label', signLabel);
  formData.append('image', imageFile);

  return request('/submissions/ai-check', {
    method: 'POST',
    body: formData,
  });
}

// 7. Fotoğraf ve Etiket Yükleme (Upload Submission)
export function uploadSubmission(signLabel, imageFile, aiResult = null) {
  const formData = new FormData();
  formData.append('sign_label', signLabel);
  formData.append('image', imageFile);
  if (aiResult) {
    formData.append('ai_result', JSON.stringify(aiResult));
  }

  return request('/submissions', {
    method: 'POST',
    body: formData,
  });
}

// 7. Kullanıcının Kendi Yüklemeleri (My Submissions)
export function getMySubmissions() {
  return request('/submissions/my', {
    method: 'GET',
  });
}

// 8. Kullanıcının İstatistikleri (User Stats)
export function getUserStats() {
  return request('/submissions/stats', {
    method: 'GET',
  });
}

// 9. Düşük Skorlu Fotoğrafı Yine de Gönder (Confirm Submission)
export function confirmSubmission(id) {
  return request(`/submissions/${id}/confirm`, {
    method: 'POST',
  });
}

// 10. Fotoğrafı Sil / Tekrar Çek (Delete Submission)
export function deleteSubmission(id) {
  return request(`/submissions/${id}`, {
    method: 'DELETE',
  });
}

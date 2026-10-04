import { writable } from 'svelte/store';

// Başlangıç durumunu LocalStorage'dan al
const initialToken = localStorage.getItem('token') || '';
let initialUser = null;

try {
  const savedUser = localStorage.getItem('user');
  if (savedUser) {
    initialUser = JSON.parse(savedUser);
  }
} catch {
  initialUser = null;
}

export const token = writable(initialToken);
export const user = writable(initialUser);

/**
 * Giriş yapıldığında token ve kullanıcıyı kaydeder
 */
export function setAuth(authData) {
  localStorage.setItem('token', authData.token);
  localStorage.setItem('user', JSON.stringify(authData.user));
  token.set(authData.token);
  user.set(authData.user);
}

/**
 * Oturumu sonlandırır
 */
export function logout() {
  localStorage.removeItem('token');
  localStorage.removeItem('user');
  token.set('');
  user.set(null);
}

/**
 * Profil verisini günceller
 */
export function updateProfile(userData) {
  localStorage.setItem('user', JSON.stringify(userData));
  user.set(userData);
}

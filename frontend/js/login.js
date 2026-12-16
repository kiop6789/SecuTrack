// SecuTrack — page de connexion (JavaScript natif).
'use strict';

const form = document.getElementById('login-form');
const errorBox = document.getElementById('login-error');

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  errorBox.hidden = true;

  const username = form.elements.username.value.trim();
  const password = form.elements.password.value;

  if (!username || !password) {
    errorBox.textContent = 'Identifiant et mot de passe sont obligatoires.';
    errorBox.hidden = false;
    return;
  }

  const button = form.querySelector('button[type="submit"]');
  button.disabled = true;

  try {
    const response = await fetch('/api/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username, password }),
    });

    if (!response.ok) {
      let message = `Erreur HTTP ${response.status}`;
      try {
        const body = await response.json();
        if (body && body.error) message = body.error;
      } catch (_notJSON) {
        // on garde le message générique
      }
      throw new Error(message);
    }

    // Le cookie de session est posé par le serveur (HttpOnly) : le JavaScript
    // n'a jamais le jeton entre les mains.
    window.location.replace('/');
  } catch (err) {
    errorBox.textContent = err.message || 'Connexion impossible.';
    errorBox.hidden = false;
  } finally {
    button.disabled = false;
  }
});

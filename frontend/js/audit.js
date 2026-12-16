// SecuTrack — journal d'audit (Admin et RSSI uniquement, contrôle côté serveur).
'use strict';

const dateFormat = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'medium' });

const els = {
  body: document.getElementById('audit-body'),
  count: document.getElementById('audit-count'),
  alert: document.getElementById('audit-alert'),
  refresh: document.getElementById('audit-refresh'),
};

async function load() {
  try {
    const response = await fetch('/api/audit');

    if (response.status === 401) {
      window.location.replace('/login.html');
      return;
    }
    if (!response.ok) {
      let message = `Erreur HTTP ${response.status}`;
      try {
        const body = await response.json();
        if (body && body.error) message = body.error;
      } catch (_notJSON) {
        // message générique conservé
      }
      throw new Error(message);
    }

    const entries = await response.json();
    render(entries);
    els.alert.hidden = true;
    els.alert.textContent = '';
  } catch (err) {
    els.alert.textContent = err.message;
    els.alert.hidden = false;
  }
}

// Tout est inséré avec textContent : un nom d'utilisateur ou un titre
// d'incident piégé ne peut pas injecter de HTML dans le journal.
function render(entries) {
  els.body.replaceChildren();

  for (const entry of entries) {
    const tr = document.createElement('tr');
    tr.append(cell(dateFormat.format(new Date(entry.at))));
    tr.append(cell(entry.actor));
    tr.append(cell(entry.role));

    const action = cell(entry.action);
    action.className = 'audit-action';
    tr.append(action);

    tr.append(cell(entry.target));
    tr.append(cell(entry.details));

    els.body.append(tr);
  }

  els.count.textContent =
    entries.length === 0
      ? 'Aucune action enregistrée.'
      : `${entries.length} action(s) — les plus récentes en premier`;
}

function cell(value) {
  const td = document.createElement('td');
  td.textContent = String(value ?? '');
  return td;
}

els.refresh.addEventListener('click', load);
load();

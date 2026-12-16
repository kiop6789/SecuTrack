// SecuTrack — logique du frontend (JavaScript natif, aucun framework).
//
// Règle de sécurité appliquée partout : les données venant de l'API sont
// insérées avec textContent / createElement, jamais avec innerHTML.
// Un titre d'incident contenant <script> s'affiche donc comme du texte.

'use strict';

const API = '/api/incidents';

// Listes de référence : chargées depuis GET /api/meta (source unique côté Go,
// models/incident.go). Aucune copie des catégories/priorités/statuts ici.
let CATEGORIES = [];
let PRIORITIES = [];
let STATUSES = [];
let SLA_MINUTES = 0;
let SLA_PRIORITIES = [];
let ASSIGNEES = [];

// Correspondance valeur -> suffixe de classe CSS (une valeur inconnue tombe
// sur le style neutre, sans casser l'affichage).
const PRIORITY_CLASS = { Basse: 'basse', Moyenne: 'moyenne', Haute: 'haute', Critique: 'critique' };
const STATUS_CLASS = { 'Ouvert': 'ouvert', 'En cours': 'encours', 'Résolu': 'resolu' };

const dateFormat = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'short' });

// ---------- Références DOM ----------

const els = {
  tbody: document.getElementById('incidents-body'),
  empty: document.getElementById('empty-state'),
  alert: document.getElementById('alert'),
  listCount: document.getElementById('list-count'),
  form: document.getElementById('form-incident'),
  formDialog: document.getElementById('dialog-form'),
  formTitle: document.getElementById('form-title'),
  formError: document.getElementById('form-error'),
  deleteDialog: document.getElementById('dialog-delete'),
  deleteTarget: document.getElementById('delete-target'),
  confirmDelete: document.getElementById('btn-confirm-delete'),
  btnNew: document.getElementById('btn-new'),
  statNodes: collect('[data-status-count]'),
  priorityNodes: collect('[data-priority-count]'),
  totalNode: document.querySelector('[data-stat="total"]'),
  overdueNode: document.querySelector('[data-stat="overdue"]'),
  mttrNode: document.querySelector('[data-stat="mttr"]'),
  categoryBars: document.getElementById('category-bars'),
  filters: document.getElementById('filters'),
  filterQ: document.getElementById('filter-q'),
  filterStatus: document.getElementById('filter-status'),
  filterPriority: document.getElementById('filter-priority'),
  filterCategory: document.getElementById('filter-category'),
  filterAssignee: document.getElementById('filter-assignee'),
  filterFrom: document.getElementById('filter-from'),
  filterTo: document.getElementById('filter-to'),
  filterReset: document.getElementById('filter-reset'),
  btnExport: document.getElementById('btn-export'),
  currentUser: document.getElementById('current-user'),
  currentRole: document.getElementById('current-role'),
  btnLogout: document.getElementById('btn-logout'),
  btnPassword: document.getElementById('btn-password'),
  passwordDialog: document.getElementById('dialog-password'),
  formPassword: document.getElementById('form-password'),
  passwordError: document.getElementById('password-error'),
  linkAudit: document.getElementById('link-audit'),
  followupDialog: document.getElementById('dialog-followups'),
  followupForm: document.getElementById('form-followup'),
  followupContent: document.getElementById('followup-content'),
  followupError: document.getElementById('followup-error'),
  followupsList: document.getElementById('followups-list'),
  followupsEmpty: document.getElementById('followups-empty'),
  followupsIncident: document.getElementById('followups-incident'),
};

function collect(selector) {
  return new Map(
    [...document.querySelectorAll(selector)].map((node) => [node.dataset.statusCount || node.dataset.priorityCount, node])
  );
}

// ---------- État ----------

let editingId = null;   // null = création, sinon id de l'incident modifié
let deleting = null;    // id de l'incident à supprimer
let allIncidents = [];  // liste complète : alimente les indicateurs du tableau de bord
let hasActiveFilters = false;
let currentUser = null; // { id, username, role } de la session courante
let followupIncidentId = null; // incident dont le suivi est ouvert
let overdueOnly = false; // filtre rapide « SLA dépassés » (paramètre overdue=1)

// ---------- Accès à l'API ----------

class ApiError extends Error {
  constructor(message, details) {
    super(message);
    this.name = 'ApiError';
    this.details = details || null;
  }
}

async function request(url, options = {}) {
  let response;
  try {
    response = await fetch(url, options);
  } catch (_networkError) {
    throw new ApiError('Serveur injoignable. Vérifie que « go run . » tourne dans backend/.');
  }

  if (response.status === 204) return null; // DELETE : pas de corps

  // Session absente ou expirée : retour à la page de connexion.
  if (response.status === 401) {
    window.location.replace('/login.html');
    throw new ApiError('Session expirée.');
  }

  let body = null;
  try {
    body = await response.json();
  } catch (_notJSON) {
    body = null; // réponse non JSON : on retombe sur le statut HTTP
  }

  if (!response.ok) {
    const message = (body && body.error) || `Erreur HTTP ${response.status}`;
    throw new ApiError(message, body && body.details);
  }
  return body;
}

// ---------- Chargement et rendu ----------

async function load() {
  try {
    const all = await request(API);
    const params = buildFilterQuery();
    hasActiveFilters = [...params.keys()].length > 0;
    // Le tableau de bord reste calculé sur TOUS les incidents ; seul le
    // tableau est restreint par les filtres.
    const filtered = hasActiveFilters ? await request(`${API}?${params}`) : all;
    allIncidents = all;
    render(all, filtered);
    hideAlert();
  } catch (err) {
    showAlert(err.message);
  }
}

function render(all, filtered) {
  renderDashboard(all);
  renderList(filtered);
}

function renderDashboard(incidents) {
  els.totalNode.textContent = String(incidents.length);

  for (const [status, node] of els.statNodes) {
    node.textContent = String(countBy(incidents, 'status', status));
  }
  for (const [priority, node] of els.priorityNodes) {
    node.textContent = String(countBy(incidents, 'priority', priority));
  }
  els.overdueNode.textContent = String(incidents.filter(isOverdue).length);
  els.mttrNode.textContent = formatMTTR(incidents);
  renderCategoryBars(incidents);
}

// MTTR = temps moyen de résolution, calculé sur les incidents Résolu dont la
// date de résolution est connue (les anciens incidents sans resolvedAt sont
// ignorés plutôt que comptés comme résolus en 0 minute).
function formatMTTR(incidents) {
  const resolved = incidents.filter((incident) => incident.status === 'Résolu' && incident.resolvedAt);
  if (resolved.length === 0) return '—';

  const totalMs = resolved.reduce(
    (sum, incident) => sum + (new Date(incident.resolvedAt) - new Date(incident.createdAt)),
    0
  );
  const minutes = Math.round(totalMs / resolved.length / 60000);
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return hours > 0 ? `${hours} h ${String(rest).padStart(2, '0')}` : `${minutes} min`;
}

function renderCategoryBars(incidents) {
  els.categoryBars.replaceChildren();
  const counts = CATEGORIES.map((category) => countBy(incidents, 'category', category));
  const max = Math.max(1, ...counts);

  CATEGORIES.forEach((category, index) => {
    const li = document.createElement('li');
    li.className = 'bar-row';

    const label = document.createElement('span');
    label.className = 'bar-label';
    label.textContent = category;

    const track = document.createElement('span');
    track.className = 'bar-track';
    const fill = document.createElement('span');
    fill.className = 'bar-fill';
    // Largeur calculée à partir d'un entier : aucune donnée utilisateur ici.
    fill.style.width = `${Math.round((counts[index] / max) * 100)}%`;
    track.append(fill);

    const value = document.createElement('span');
    value.className = 'bar-value';
    value.textContent = String(counts[index]);

    li.append(label, track, value);
    els.categoryBars.append(li);
  });
}

function countBy(incidents, field, value) {
  return incidents.filter((incident) => incident[field] === value).length;
}

function renderList(incidents) {
  els.tbody.replaceChildren(); // vide le tableau sans innerHTML
  els.empty.hidden = incidents.length > 0;
  els.empty.textContent = hasActiveFilters
    ? 'Aucun incident ne correspond aux filtres.'
    : 'Aucun incident enregistré pour le moment.';

  const suffix = hasActiveFilters ? ' (filtre actif)' : '';
  els.listCount.textContent =
    incidents.length === 0
      ? `Aucun incident${suffix}`
      : `${incidents.length} incident${incidents.length > 1 ? 's' : ''}${suffix} — les plus récents en premier`;

  for (const incident of incidents) {
    els.tbody.append(buildRow(incident));
  }
}

// ---------- Filtres ----------

function buildFilterQuery() {
  const params = new URLSearchParams();
  const q = els.filterQ.value.trim();
  if (q) params.set('q', q);
  if (els.filterStatus.value) params.set('status', els.filterStatus.value);
  if (els.filterPriority.value) params.set('priority', els.filterPriority.value);
  if (els.filterCategory.value) params.set('category', els.filterCategory.value);
  if (els.filterAssignee.value) params.set('assignee', els.filterAssignee.value);
  if (els.filterFrom.value) params.set('from', els.filterFrom.value);
  if (els.filterTo.value) params.set('to', els.filterTo.value);
  if (overdueOnly) params.set('overdue', '1');
  return params;
}

// Téléchargement du .xlsx : le navigateur envoie le cookie de session et
// suit l'en-tête Content-Disposition. Les filtres actifs sont appliqués.
function exportExcel() {
  const params = buildFilterQuery();
  const suffix = params.toString() ? `?${params}` : '';
  window.location.assign(`${API}/export${suffix}`);
}

// ---------- Délai de résolution (compte à rebours) ----------

function deadlineOf(incident) {
  return new Date(new Date(incident.createdAt).getTime() + SLA_MINUTES * 60 * 1000);
}

function isOverdue(incident) {
  if (incident.status === 'Résolu') return false;
  if (!SLA_PRIORITIES.includes(incident.priority)) return false;
  return Date.now() > deadlineOf(incident).getTime();
}

function formatRemaining(ms) {
  if (ms <= 0) return 'Dépassé';
  const total = Math.floor(ms / 1000);
  const pad = (n) => String(n).padStart(2, '0');
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  return h > 0 ? `${pad(h)}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

// Appelée chaque seconde : met à jour les textes sans reconstruire le tableau.
function updateCountdowns() {
  for (const node of document.querySelectorAll('[data-deadline]')) {
    const remaining = new Date(node.dataset.deadline).getTime() - Date.now();
    node.textContent = formatRemaining(remaining);
    node.classList.toggle('overdue', remaining <= 0);
  }
  els.overdueNode.textContent = String(allIncidents.filter(isOverdue).length);
}

// Construit une <tr> uniquement avec des API DOM sûres.
function buildRow(incident) {
  const tr = document.createElement('tr');

  // Colonne 1 : titre + description
  const tdTitle = document.createElement('td');
  const title = document.createElement('strong');
  title.className = 'incident-title';
  title.textContent = incident.title;
  const desc = document.createElement('p');
  desc.className = 'incident-desc';
  desc.textContent = incident.description;
  tdTitle.append(title, desc);

  // Demandeur / technicien assigné (champs façon GLPI), s'ils sont renseignés.
  const metaParts = [];
  if (incident.requester) metaParts.push(`Demandeur : ${incident.requester}`);
  if (incident.assignee) metaParts.push(`Assigné à : ${incident.assignee}`);
  if (incident.resolvedAt) metaParts.push(`Résolu le ${dateFormat.format(new Date(incident.resolvedAt))}`);
  if (metaParts.length > 0) {
    const meta = document.createElement('p');
    meta.className = 'incident-meta';
    meta.textContent = metaParts.join(' · ');
    tdTitle.append(meta);
  }
  tr.append(tdTitle);

  // Colonne 2 : catégorie
  tr.append(cell(incident.category));

  // Colonne 3 : priorité
  tr.append(cell(badge(incident.priority, 'priority', PRIORITY_CLASS)));

  // Colonne 4 : statut
  tr.append(cell(badge(incident.status, 'status', STATUS_CLASS)));

  // Colonne 5 : date de création
  const tdDate = cell(new Date(incident.createdAt), 'col-date');
  tr.append(tdDate);

  // Colonne 6 : délai (compte à rebours pour Haute/Critique non résolus)
  const tdDelay = document.createElement('td');
  tdDelay.className = 'col-delay';
  if (SLA_PRIORITIES.includes(incident.priority) && incident.status !== 'Résolu') {
    const countdown = document.createElement('span');
    countdown.className = 'countdown';
    countdown.dataset.deadline = deadlineOf(incident).toISOString();
    countdown.textContent = formatRemaining(deadlineOf(incident).getTime() - Date.now());
    if (isOverdue(incident)) countdown.classList.add('overdue');
    tdDelay.append(countdown);
  } else {
    tdDelay.textContent = '—';
  }
  tr.append(tdDelay);

  // Colonne 7 : actions (masquées pour un rôle en lecture seule, la DSI)
  const tdActions = document.createElement('td');
  tdActions.className = 'actions';

  // Le suivi est consultable par tous les rôles.
  const btnFollowup = document.createElement('button');
  btnFollowup.type = 'button';
  btnFollowup.className = 'btn btn-ghost';
  btnFollowup.textContent = 'Suivi';
  btnFollowup.addEventListener('click', () => openFollowups(incident));
  tdActions.append(btnFollowup);

  // Clôture rapide : PATCH du statut sans ouvrir le formulaire complet.
  if (canWrite() && incident.status !== 'Résolu') {
    const btnResolve = document.createElement('button');
    btnResolve.type = 'button';
    btnResolve.className = 'btn btn-ghost';
    btnResolve.textContent = 'Marquer résolu';
    btnResolve.addEventListener('click', () => resolveIncident(incident));
    tdActions.append(btnResolve);
  }

  if (canWrite()) {
    const btnEdit = document.createElement('button');
    btnEdit.type = 'button';
    btnEdit.className = 'btn btn-ghost';
    btnEdit.textContent = 'Modifier';
    btnEdit.addEventListener('click', () => openForm(incident));

    const btnDelete = document.createElement('button');
    btnDelete.type = 'button';
    btnDelete.className = 'btn btn-ghost';
    btnDelete.textContent = 'Supprimer';
    btnDelete.addEventListener('click', () => openDelete(incident));

    tdActions.append(btnEdit, btnDelete);
  }
  tr.append(tdActions);

  return tr;
}

function cell(content, className) {
  const td = document.createElement('td');
  if (className) td.className = className;
  if (content instanceof Node) {
    td.append(content);
  } else if (content instanceof Date) {
    td.textContent = dateFormat.format(content);
  } else {
    td.textContent = String(content ?? '');
  }
  return td;
}

function badge(value, prefix, classes) {
  const span = document.createElement('span');
  const known = Object.prototype.hasOwnProperty.call(classes, value);
  span.className = `badge badge-${prefix}-${known ? classes[value] : 'autre'}`;
  span.textContent = value;
  return span;
}

// ---------- Formulaire (création / modification) ----------

function openForm(incident = null) {
  clearFormErrors();
  editingId = incident ? incident.id : null;
  els.formTitle.textContent = incident ? 'Modifier l\'incident' : 'Nouvel incident';

  const f = els.form.elements;
  f.title.value = incident ? incident.title : '';
  f.description.value = incident ? incident.description : '';
  f.category.value = incident ? incident.category : CATEGORIES[0];
  f.priority.value = incident ? incident.priority : PRIORITIES[0];
  f.status.value = incident ? incident.status : STATUSES[0];
  f.requester.value = incident ? incident.requester || '' : '';
  f.assignee.value = incident ? incident.assignee || '' : '';

  els.formDialog.showModal();
  f.title.focus();
}

function closeForm() {
  els.formDialog.close();
  editingId = null;
  clearFormErrors();
}

async function submitForm(event) {
  event.preventDefault();

  clearFormErrors();
  const f = els.form.elements;
  const payload = {
    title: f.title.value,
    description: f.description.value,
    category: f.category.value,
    priority: f.priority.value,
    status: f.status.value,
    requester: f.requester.value,
    assignee: f.assignee.value,
  };

  const submit = els.form.querySelector('button[type="submit"]');
  submit.disabled = true;

  try {
    if (editingId === null) {
      await request(API, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
    } else {
      await request(`${API}/${editingId}`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
    }
    closeForm();
    await load();
  } catch (err) {
    // 400 avec détails : on affiche l'erreur champ par champ.
    if (err instanceof ApiError && err.details) {
      showFieldErrors(err.details);
    } else {
      showFormError(err.message);
    }
  } finally {
    submit.disabled = false;
  }
}

function showFieldErrors(details) {
  let handled = false;
  for (const [field, message] of Object.entries(details)) {
    const node = els.form.querySelector(`[data-error-for="${field}"]`);
    if (node) {
      node.textContent = message;
      handled = true;
    }
  }
  if (!handled) showFormError('Certains champs sont invalides.');
}

function showFormError(message) {
  els.formError.textContent = message;
  els.formError.hidden = false;
}

function clearFormErrors() {
  els.formError.hidden = true;
  els.formError.textContent = '';
  for (const node of els.form.querySelectorAll('.field-error')) {
    node.textContent = '';
  }
}

// ---------- Suppression ----------

function openDelete(incident) {
  deleting = incident.id;
  els.deleteTarget.textContent = incident.title;
  els.deleteDialog.showModal();
}

async function resolveIncident(incident) {
  try {
    await request(`${API}/${incident.id}/status`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ status: 'Résolu' }),
    });
    await load();
  } catch (err) {
    showAlert(err.message);
  }
}

async function confirmDelete() {
  if (deleting === null) return;

  els.confirmDelete.disabled = true;
  try {
    await request(`${API}/${deleting}`, { method: 'DELETE' });
    els.deleteDialog.close();
    await load();
  } catch (err) {
    els.deleteDialog.close();
    showAlert(err.message);
    await load(); // resynchronise l'affichage (l'incident a peut-être déjà disparu)
  } finally {
    deleting = null;
    els.confirmDelete.disabled = false;
  }
}

// ---------- Suivi d'un incident (commentaires horodatés) ----------

async function openFollowups(incident) {
  followupIncidentId = incident.id;
  els.followupsIncident.textContent = incident.title;
  els.followupError.hidden = true;
  els.followupContent.value = '';
  // La DSI consulte le suivi mais ne peut pas écrire (l'API renvoie 403).
  els.followupContent.hidden = !canWrite();
  els.followupForm.querySelector('button[type="submit"]').hidden = !canWrite();
  els.followupDialog.showModal();
  await loadFollowups(incident.id);
}

async function loadFollowups(incidentId) {
  try {
    const followups = await request(`${API}/${incidentId}/followups`);
    renderFollowups(followups);
  } catch (err) {
    showFollowupError(err.message);
  }
}

function renderFollowups(followups) {
  els.followupsList.replaceChildren();
  els.followupsEmpty.hidden = followups.length > 0;

  for (const followup of followups) {
    const li = document.createElement('li');

    const meta = document.createElement('div');
    meta.className = 'followup-meta';
    const author = document.createElement('span');
    author.className = 'followup-author';
    author.textContent = followup.author;
    const date = document.createElement('span');
    date.textContent = dateFormat.format(new Date(followup.createdAt));
    meta.append(author, date);

    const content = document.createElement('div');
    content.className = 'followup-content';
    content.textContent = followup.content;

    li.append(meta, content);
    els.followupsList.append(li);
  }
}

async function submitFollowup(event) {
  event.preventDefault();
  els.followupError.hidden = true;

  const content = els.followupContent.value.trim();
  if (!content) {
    showFollowupError('Le commentaire est vide.');
    return;
  }

  const button = els.followupForm.querySelector('button[type="submit"]');
  button.disabled = true;

  try {
    await request(`${API}/${followupIncidentId}/followups`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ content }),
    });
    els.followupContent.value = '';
    await loadFollowups(followupIncidentId);
  } catch (err) {
    showFollowupError(err.message);
  } finally {
    button.disabled = false;
  }
}

function showFollowupError(message) {
  els.followupError.textContent = message;
  els.followupError.hidden = false;
}

function closeFollowups() {
  els.followupDialog.close();
  followupIncidentId = null;
}

// ---------- Messages ----------

function showAlert(message) {
  els.alert.textContent = message;
  els.alert.hidden = false;
}

function hideAlert() {
  els.alert.hidden = true;
  els.alert.textContent = '';
}

// ---------- Listes déroulantes ----------

function fillSelect(select, values, placeholder) {
  if (placeholder !== undefined) {
    const empty = document.createElement('option');
    empty.value = '';
    empty.textContent = placeholder;
    select.append(empty);
  }
  for (const value of values) {
    const option = document.createElement('option');
    option.value = value;
    option.textContent = value;
    select.append(option);
  }
}

// ---------- Session ----------

function canWrite() {
  return currentUser !== null && ['Admin', 'RSSI'].includes(currentUser.role);
}

async function loadMe() {
  try {
    currentUser = await request('/api/me');
    els.currentUser.textContent = currentUser.username;
    els.currentRole.textContent = currentUser.role;
    els.btnNew.hidden = !canWrite();
    els.linkAudit.hidden = !canWrite();
  } catch (_err) {
    // Un 401 a déjà déclenché la redirection vers /login.html.
  }
}

async function logout() {
  try {
    await request('/api/logout', { method: 'POST' });
  } catch (_err) {
    // On quitte la page même si le serveur n'a pas répondu.
  }
  window.location.replace('/login.html');
}

// ---------- Changement de mot de passe ----------

function openPasswordDialog() {
  els.formPassword.reset();
  clearPasswordErrors();
  els.passwordDialog.showModal();
  els.formPassword.elements.currentPassword.focus();
}

function closePasswordDialog() {
  els.passwordDialog.close();
}

function clearPasswordErrors() {
  els.passwordError.hidden = true;
  els.passwordError.textContent = '';
  for (const node of els.formPassword.querySelectorAll('.field-error')) {
    node.textContent = '';
  }
}

function showPasswordError(message) {
  els.passwordError.textContent = message;
  els.passwordError.hidden = false;
}

async function submitPassword(event) {
  event.preventDefault();
  clearPasswordErrors();

  const current = els.formPassword.elements.currentPassword.value;
  const next = els.formPassword.elements.newPassword.value;
  const confirm = els.formPassword.elements.confirm.value;

  if (!current || !next) {
    showPasswordError('Tous les champs sont obligatoires.');
    return;
  }
  if (next !== confirm) {
    els.formPassword.querySelector('[data-error-for="confirm"]').textContent =
      'Les deux mots de passe ne correspondent pas.';
    return;
  }

  const button = els.formPassword.querySelector('button[type="submit"]');
  button.disabled = true;
  try {
    await request('/api/me/password', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ currentPassword: current, newPassword: next }),
    });
    closePasswordDialog();
    showAlert('Mot de passe modifié. Les autres sessions ouvertes ont été fermées.');
  } catch (err) {
    if (err instanceof ApiError && err.details) {
      for (const [field, message] of Object.entries(err.details)) {
        const node = els.formPassword.querySelector(`[data-error-for="${field}"]`);
        if (node) node.textContent = message;
      }
    } else {
      showPasswordError(err.message);
    }
  } finally {
    button.disabled = false;
  }
}

// ---------- Initialisation ----------

// ---------- Listes de référence et filtres rapides ----------

async function loadMeta() {
  try {
    const meta = await request('/api/meta');
    CATEGORIES = meta.categories || [];
    PRIORITIES = meta.priorities || [];
    STATUSES = meta.statuses || [];
    SLA_MINUTES = meta.slaMinutes || 0;
    SLA_PRIORITIES = meta.slaPriorities || [];
    ASSIGNEES = meta.assignees || [];
    return meta;
  } catch (err) {
    showAlert(err.message);
    return null;
  }
}

// Filtres en un clic : « Mes tickets assignés », « Critiques en cours »,
// « SLA dépassés ». Ils ne font que pré-remplir les filtres existants.
function applyQuickFilter(kind) {
  els.filters.reset();
  overdueOnly = false;

  if (kind === 'mine') {
    if (!currentUser) {
      showAlert('Session en cours de chargement, réessaie dans un instant.');
      return;
    }
    els.filterAssignee.value = currentUser.username;
  } else if (kind === 'critical') {
    els.filterPriority.value = 'Critique';
    els.filterStatus.value = 'En cours';
  } else if (kind === 'overdue') {
    overdueOnly = true;
  }
  load();
}

async function init() {
  const meta = await loadMeta();
  if (!meta) return;

  const f = els.form.elements;
  fillSelect(f.category, CATEGORIES);
  fillSelect(f.priority, PRIORITIES);
  fillSelect(f.status, STATUSES);
  fillSelect(f.assignee, ASSIGNEES, 'Non assigné');

  fillSelect(els.filterStatus, STATUSES);
  fillSelect(els.filterPriority, PRIORITIES);
  fillSelect(els.filterCategory, CATEGORIES);
  fillSelect(els.filterAssignee, ASSIGNEES);

  els.filters.addEventListener('submit', (event) => {
    event.preventDefault();
    load();
  });
  els.filterReset.addEventListener('click', () => {
    els.filters.reset();
    overdueOnly = false;
    load();
  });
  els.btnExport.addEventListener('click', exportExcel);

  for (const button of document.querySelectorAll('[data-quick]')) {
    button.addEventListener('click', () => applyQuickFilter(button.dataset.quick));
  }

  els.btnNew.addEventListener('click', () => openForm());
  els.form.addEventListener('submit', submitForm);
  els.form.querySelector('[data-close-form]').addEventListener('click', closeForm);
  els.formDialog.addEventListener('close', () => {
    editingId = null;
    clearFormErrors();
  });

  els.confirmDelete.addEventListener('click', confirmDelete);
  els.deleteDialog
    .querySelector('[data-close-delete]')
    .addEventListener('click', () => els.deleteDialog.close());
  els.deleteDialog.addEventListener('close', () => { deleting = null; });

  els.btnLogout.addEventListener('click', logout);
  els.btnPassword.addEventListener('click', openPasswordDialog);
  els.formPassword.addEventListener('submit', submitPassword);
  els.formPassword
    .querySelector('[data-close-password]')
    .addEventListener('click', closePasswordDialog);

  els.followupForm.addEventListener('submit', submitFollowup);
  els.followupDialog.querySelector('[data-close-followups]').addEventListener('click', closeFollowups);
  els.followupDialog.addEventListener('close', () => { followupIncidentId = null; });

  loadMe().then(() => load());
  setInterval(updateCountdowns, 1000);
}

init();

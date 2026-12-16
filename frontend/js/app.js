// SecuTrack — logique du frontend (JavaScript natif, aucun framework).
//
// Règle de sécurité appliquée partout : les données venant de l'API sont
// insérées avec textContent / createElement, jamais avec innerHTML.
// Un titre d'incident contenant <script> s'affiche donc comme du texte.

'use strict';

const API = '/api/incidents';

// Les mêmes listes fermées que le backend (models/incident.go).
// Le backend reste la source de vérité : une valeur hors liste y est refusée.
const CATEGORIES = ['Réseau', 'Matériel', 'Compte', 'Application', 'Sécurité', 'Autre'];
const PRIORITIES = ['Basse', 'Moyenne', 'Haute', 'Critique'];
const STATUSES = ['Ouvert', 'En cours', 'Résolu'];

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
};

function collect(selector) {
  return new Map(
    [...document.querySelectorAll(selector)].map((node) => [node.dataset.statusCount || node.dataset.priorityCount, node])
  );
}

// ---------- État ----------

let editingId = null;   // null = création, sinon id de l'incident modifié
let deleting = null;    // id de l'incident à supprimer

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
    const incidents = await request(API);
    render(incidents);
    hideAlert();
  } catch (err) {
    showAlert(err.message);
  }
}

function render(incidents) {
  renderDashboard(incidents);
  renderList(incidents);
}

function renderDashboard(incidents) {
  els.totalNode.textContent = String(incidents.length);

  for (const [status, node] of els.statNodes) {
    node.textContent = String(countBy(incidents, 'status', status));
  }
  for (const [priority, node] of els.priorityNodes) {
    node.textContent = String(countBy(incidents, 'priority', priority));
  }
}

function countBy(incidents, field, value) {
  return incidents.filter((incident) => incident[field] === value).length;
}

function renderList(incidents) {
  els.tbody.replaceChildren(); // vide le tableau sans innerHTML
  els.empty.hidden = incidents.length > 0;
  els.listCount.textContent =
    incidents.length === 0
      ? 'Aucun incident'
      : `${incidents.length} incident${incidents.length > 1 ? 's' : ''} — les plus récents en premier`;

  for (const incident of incidents) {
    els.tbody.append(buildRow(incident));
  }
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

  // Colonne 6 : actions
  const tdActions = document.createElement('td');
  tdActions.className = 'actions';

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

// ---------- Messages ----------

function showAlert(message) {
  els.alert.textContent = message;
  els.alert.hidden = false;
}

function hideAlert() {
  els.alert.hidden = true;
  els.alert.textContent = '';
}

// ---------- Initialisation ----------

function fillSelect(select, values) {
  for (const value of values) {
    const option = document.createElement('option');
    option.value = value;
    option.textContent = value;
    select.append(option);
  }
}

function init() {
  const f = els.form.elements;
  fillSelect(f.category, CATEGORIES);
  fillSelect(f.priority, PRIORITIES);
  fillSelect(f.status, STATUSES);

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

  load();
}

init();

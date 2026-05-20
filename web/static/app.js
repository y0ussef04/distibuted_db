// ===== DistDB Dashboard - Frontend Application =====

const API_BASE = '';  // same origin

// ----- Operation field definitions -----
const OP_FIELDS = {
  create_db: {
    title: 'Create Database',
    fields: [{ id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' }]
  },
  create_table: {
    title: 'Create Table',
    fields: [
      { id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' },
      { id: 'table', label: 'Table Name', type: 'text', placeholder: 'users' },
      { id: 'columns', label: 'Columns (comma-separated)', type: 'text', placeholder: 'id,name,email' }
    ]
  },
  insert: {
    title: 'Insert Record',
    fields: [
      { id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' },
      { id: 'table', label: 'Table Name', type: 'text', placeholder: 'users' },
      { id: 'row', label: 'Row Data (col=val,col2=val2)', type: 'textarea', placeholder: 'name=Alice,email=alice@example.com' }
    ]
  },
  select: {
    title: 'Select Records',
    fields: [
      { id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' },
      { id: 'table', label: 'Table Name', type: 'text', placeholder: 'users' }
    ]
  },
  update: {
    title: 'Update Record',
    fields: [
      { id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' },
      { id: 'table', label: 'Table Name', type: 'text', placeholder: 'users' },
      { id: 'key', label: 'Key (primary key value)', type: 'text', placeholder: '1' },
      { id: 'row', label: 'New Values (col=val,col2=val2)', type: 'textarea', placeholder: 'name=Bob,email=bob@example.com' }
    ]
  },
  delete: {
    title: 'Delete Record',
    fields: [
      { id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' },
      { id: 'table', label: 'Table Name', type: 'text', placeholder: 'users' },
      { id: 'key', label: 'Key (primary key value)', type: 'text', placeholder: '1' }
    ]
  },
  list_dbs: {
    title: 'List Databases',
    fields: []
  },
  list_tables: {
    title: 'List Tables',
    fields: [
      { id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' }
    ]
  },
  search: {
    title: 'Search Records',
    fields: [
      { id: 'db', label: 'Database Name', type: 'text', placeholder: 'mydb' },
      { id: 'table', label: 'Table Name', type: 'text', placeholder: 'users' },
      { id: 'column', label: 'Search Column', type: 'text', placeholder: 'name' },
      { id: 'value', label: 'Search Value', type: 'text', placeholder: 'Alice' }
    ]
  }
};

// ----- State -----
let currentOp = 'select';
let logs = [];

// ----- DOM refs -----
const nodeAddrInput = document.getElementById('node-addr');
const masterAddrInput = document.getElementById('master-addr');
const btnPing = document.getElementById('btn-ping');
const pingResult = document.getElementById('ping-result');
const queryTitle = document.getElementById('query-title');
const formFields = document.getElementById('form-fields');
const queryForm = document.getElementById('query-form');
const btnClear = document.getElementById('btn-clear');
const resultsMessage = document.getElementById('results-message');
const resultsHead = document.getElementById('results-head');
const resultsBody = document.getElementById('results-body');
const resultsTableWrap = document.getElementById('results-table-wrap');
const resultsList = document.getElementById('results-list');
const resultsRaw = document.getElementById('results-raw');
const logsArea = document.getElementById('logs-area');
const btnRefreshLogs = document.getElementById('btn-refresh-logs');
const btnClearLogs = document.getElementById('btn-clear-logs');
const btnCheckNodes = document.getElementById('btn-check-nodes');
const nodesList = document.getElementById('nodes-list');
const opButtons = document.querySelectorAll('.btn-op');

// ----- Initialize -----
function init() {
  setOperation('select');
  opButtons.forEach(btn => {
    btn.addEventListener('click', () => setOperation(btn.dataset.op));
  });
  btnPing.addEventListener('click', pingNode);
  queryForm.addEventListener('submit', executeQuery);
  btnClear.addEventListener('click', clearForm);
  btnRefreshLogs.addEventListener('click', fetchLogs);
  btnClearLogs.addEventListener('click', () => { logs = []; renderLogs(); });
  btnCheckNodes.addEventListener('click', checkNodes);
}

// ----- Set Active Operation -----
function setOperation(op) {
  currentOp = op;
  opButtons.forEach(btn => {
    btn.classList.toggle('active', btn.dataset.op === op);
  });
  const def = OP_FIELDS[op];
  queryTitle.textContent = def.title;
  renderFormFields(def.fields);
  clearResults();
}

// ----- Render Form Fields -----
function renderFormFields(fields) {
  formFields.innerHTML = '';
  if (fields.length === 0) {
    formFields.innerHTML = '<p style="color:var(--text-muted);font-size:13px;">No parameters needed — just click Execute.</p>';
    return;
  }
  fields.forEach(f => {
    const group = document.createElement('div');
    group.className = 'input-group';
    const label = document.createElement('label');
    label.textContent = f.label;
    label.setAttribute('for', 'field-' + f.id);
    group.appendChild(label);

    if (f.type === 'textarea') {
      const ta = document.createElement('textarea');
      ta.id = 'field-' + f.id;
      ta.placeholder = f.placeholder || '';
      ta.rows = 2;
      group.appendChild(ta);
    } else {
      const input = document.createElement('input');
      input.id = 'field-' + f.id;
      input.type = f.type;
      input.placeholder = f.placeholder || '';
      group.appendChild(input);
    }
    formFields.appendChild(group);
  });
}

// ----- Ping Node -----
async function pingNode() {
  const addr = nodeAddrInput.value.trim();
  if (!addr) { showPingStatus('Enter an address', 'offline'); return; }

  btnPing.disabled = true;
  btnPing.textContent = 'Pinging…';

  try {
    const res = await fetch(API_BASE + '/query', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ addr, action: 'ping' })
    });
    const data = await res.json();
    if (data.ok) {
      showPingStatus(`ONLINE — ${data.role || 'unknown'} (id=${data.node_id || '?'}, name=${data.node_name || '?'})`, 'online');
      addLog('info', `Ping ${addr} → ONLINE role=${data.role} id=${data.node_id}`);
    } else {
      showPingStatus(`OFFLINE — ${data.message || 'error'}`, 'offline');
      addLog('error', `Ping ${addr} → OFFLINE: ${data.message}`);
    }
  } catch (err) {
    showPingStatus('OFFLINE — ' + err.message, 'offline');
    addLog('error', `Ping ${addr} → ERROR: ${err.message}`);
  } finally {
    btnPing.disabled = false;
    btnPing.textContent = 'Ping Node';
  }
}

function showPingStatus(text, cls) {
  pingResult.textContent = text;
  pingResult.className = 'status-badge ' + cls;
}

// ----- Execute Query -----
async function executeQuery(e) {
  e.preventDefault();
  const addr = nodeAddrInput.value.trim();
  if (!addr) { showResultsError('Enter a node address first'); return; }

  const def = OP_FIELDS[currentOp];
  const body = { addr, action: currentOp };

  // Collect field values
  def.fields.forEach(f => {
    const el = document.getElementById('field-' + f.id);
    if (!el) return;
    const val = el.value.trim();
    if (f.id === 'columns') {
      body.columns = val ? val.split(',').map(s => s.trim()) : [];
    } else if (f.id === 'row') {
      body.row = parseRowString(val);
    } else {
      body[f.id] = val;
    }
  });

  addLog('info', `→ ${currentOp} @ ${addr} ${JSON.stringify(body)}`);

  try {
    const res = await fetch(API_BASE + '/query', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    });
    const data = await res.json();
    if (data.ok) {
      addLog('success', `← ${currentOp} OK: ${data.message || 'success'}`);
      renderResults(data);
    } else if (shouldRetryInsertToMaster(data)) {
      addLog('warning', `Slave insert blocked: retrying on master`);
      await retryInsertToMaster(body);
    } else {
      addLog('error', `← ${currentOp} FAIL: ${data.message || 'error'}`);
      showResultsError(data.message || 'Operation failed');
    }
  } catch (err) {
    addLog('error', `← ${currentOp} ERROR: ${err.message}`);
    showResultsError('Request failed: ' + err.message);
  }
}

function shouldRetryInsertToMaster(data) {
  return currentOp === 'insert' && data && data.ok === false && typeof data.message === 'string' && data.message.includes('slaves are read-only');
}

async function retryInsertToMaster(body) {
  const masterAddr = masterAddrInput.value.trim();
  if (!masterAddr) {
    addLog('error', 'Master address is required to retry insert.');
    showResultsError('Master address is required to retry insert.');
    return;
  }
  body.addr = masterAddr;
  addLog('info', `Retrying insert on master ${masterAddr}`);
  try {
    const res = await fetch(API_BASE + '/query', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    });
    const data = await res.json();
    if (data.ok) {
      addLog('success', `Master accepted insert request.`);
      renderResults(data);
    } else {
      addLog('error', `Master rejected insert: ${data.message || 'error'}`);
      showResultsError('Master rejected request: ' + (data.message || 'error'));
    }
  } catch (err) {
    addLog('error', 'Master request failed: ' + err.message);
    showResultsError('Master request failed: ' + err.message);
  }
}

// ----- Parse row string (col=val,col2=val2) -----
function parseRowString(s) {
  const row = {};
  if (!s) return row;
  s.split(',').forEach(pair => {
    const kv = pair.trim().split('=');
    if (kv.length === 2 && kv[0].trim()) {
      row[kv[0].trim()] = kv[1].trim();
    }
  });
  return row;
}

// ----- Render Results -----
function renderResults(data) {
  clearResults();

  // Message
  if (data.message) {
    resultsMessage.textContent = data.message;
    resultsMessage.className = 'result-msg success';
  }

  // Key
  if (data.key) {
    resultsMessage.textContent += ' — key: ' + data.key;
  }

  // Rows (table)
  if (data.rows && data.rows.length > 0) {
    renderRowsTable(data.rows);
  }

  // List
  if (data.list && data.list.length > 0) {
    renderList(data.list);
  }

  // Role
  if (data.role) {
    const raw = resultsRaw;
    raw.textContent = 'role: ' + data.role;
    raw.style.display = 'block';
  }
}

function renderRowsTable(rows) {
  // Collect all column names
  const colSet = new Set();
  rows.forEach(r => Object.keys(r).forEach(k => colSet.add(k)));
  const cols = Array.from(colSet).sort();

  // Header
  const headRow = document.createElement('tr');
  cols.forEach(c => {
    const th = document.createElement('th');
    th.textContent = c;
    headRow.appendChild(th);
  });
  resultsHead.innerHTML = '';
  resultsHead.appendChild(headRow);

  // Body
  resultsBody.innerHTML = '';
  rows.forEach(r => {
    const tr = document.createElement('tr');
    cols.forEach(c => {
      const td = document.createElement('td');
      td.textContent = r[c] || '';
      tr.appendChild(td);
    });
    resultsBody.appendChild(tr);
  });

  resultsTableWrap.style.display = 'block';
}

function renderList(list) {
  resultsList.innerHTML = '';
  list.forEach(item => {
    const div = document.createElement('div');
    div.className = 'list-item';
    div.textContent = item;
    resultsList.appendChild(div);
  });
  resultsList.style.display = 'block';
}

function showResultsError(msg) {
  clearResults();
  resultsMessage.textContent = msg;
  resultsMessage.className = 'result-msg error';
}

function clearResults() {
  resultsMessage.textContent = '';
  resultsMessage.className = 'result-msg';
  resultsHead.innerHTML = '';
  resultsBody.innerHTML = '';
  resultsTableWrap.style.display = 'none';
  resultsList.innerHTML = '';
  resultsList.style.display = 'none';
  resultsRaw.textContent = '';
  resultsRaw.style.display = 'none';
}

function clearForm() {
  const def = OP_FIELDS[currentOp];
  def.fields.forEach(f => {
    const el = document.getElementById('field-' + f.id);
    if (el) el.value = '';
  });
  clearResults();
}

// ----- Logs -----
function addLog(level, text) {
  const ts = new Date().toLocaleTimeString();
  logs.push({ level, text, ts });
  renderLogs();
}

function renderLogs() {
  logsArea.innerHTML = '';
  logs.forEach(l => {
    const div = document.createElement('div');
    div.className = 'log-entry log-' + l.level;
    div.textContent = `[${l.ts}] ${l.text}`;
    logsArea.appendChild(div);
  });
  logsArea.scrollTop = logsArea.scrollHeight;
}

async function fetchLogs() {
  try {
    const res = await fetch(API_BASE + '/logs');
    const data = await res.json();
    if (data.logs && data.logs.length > 0) {
      data.logs.forEach(l => {
        const ts = l.ts || new Date().toLocaleTimeString();
        logs.push({ level: l.level || 'info', text: l.text, ts });
      });
      renderLogs();
    }
  } catch (err) {
    addLog('error', 'Failed to fetch logs: ' + err.message);
  }
}

// ----- Check Nodes -----
async function checkNodes() {
  btnCheckNodes.disabled = true;
  btnCheckNodes.textContent = 'Checking…';
  nodesList.innerHTML = '';

  try {
    const res = await fetch(API_BASE + '/nodes');
    const data = await res.json();
    if (data.nodes && data.nodes.length > 0) {
      data.nodes.forEach(n => {
        const card = document.createElement('div');
        card.className = 'node-card';
        const statusCls = n.online ? 'online' : 'offline';
        const statusText = n.online ? 'ONLINE' : 'OFFLINE';
        card.innerHTML = `
          <span class="node-status ${statusCls}">${statusText}</span>
          <div class="node-name">${n.name || 'node-' + n.id}</div>
          <div class="node-addr">${n.addr}</div>
          ${n.online ? '<div class="node-role">role: ' + (n.role || '?') + '</div>' : ''}
        `;
        nodesList.appendChild(card);
      });
      addLog('info', `Cluster check: ${data.nodes.filter(n=>n.online).length}/${data.nodes.length} nodes online`);
    } else {
      nodesList.innerHTML = '<p style="color:var(--text-muted);font-size:12px;">No nodes configured. Start cluster nodes first.</p>';
    }
  } catch (err) {
    nodesList.innerHTML = '<p style="color:var(--error);font-size:12px;">Error: ' + err.message + '</p>';
    addLog('error', 'Node check failed: ' + err.message);
  } finally {
    btnCheckNodes.disabled = false;
    btnCheckNodes.textContent = 'Check All Nodes';
  }
}

// ----- Start -----
init();
// Thin REST client plus shared application state.

const State = {
  boards: [],
  board: null,
  selected: { kind: null, id: null },
};

function headers() {
  return {
    "Content-Type": "application/json",
    "X-User-Role": document.getElementById("role").value,
    "X-User-Name": document.getElementById("userName").value || "anonymous",
  };
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: options.body instanceof FormData ? undefined : headers(),
    ...options,
  });
  if (!res.ok) {
    const detail = await res.json().catch(() => ({}));
    throw new Error(detail.error || `HTTP ${res.status}`);
  }
  if (res.status === 204) return null;
  return res.json();
}

async function loadBoards(selectId) {
  State.boards = await api("/api/boards");
  const sel = document.getElementById(selectId);
  sel.innerHTML = "";
  const empty = document.createElement("option");
  empty.textContent = State.boards.length ? "选择白板…" : "暂无白板";
  sel.appendChild(empty);
  for (const b of State.boards) {
    const opt = document.createElement("option");
    opt.value = b.id;
    opt.textContent = `${b.name}（${b.runCounter} 批次）`;
    sel.appendChild(opt);
  }
}

async function openBoard(id) {
  if (!id) {
    State.board = null;
    render();
    return;
  }
  State.board = await api(`/api/boards/${id}`);
  State.selected = { kind: null, id: null };
  render();
}

async function createBoard() {
  const name = document.getElementById("boardName").value.trim();
  if (!name) return alert("请填写白板名称");
  const board = await api("/api/boards", {
    method: "POST",
    body: JSON.stringify({ name }),
  });
  document.getElementById("boardName").value = "";
  await loadBoards("boardSelect");
  document.getElementById("boardSelect").value = board.id;
  await openBoard(board.id);
}

async function uploadPhoto(file) {
  if (!State.board) return alert("请先选择或新建白板");
  const form = new FormData();
  form.append("image", file, file.name);
  State.board = await api(`/api/boards/${State.board.id}/extract`, {
    method: "POST",
    body: form,
  });
  render();
}

async function patchNode(nodeId, payload) {
  State.board = await api(
    `/api/boards/${State.board.id}/nodes/${encodeURIComponent(nodeId)}`,
    { method: "PATCH", body: JSON.stringify(payload) }
  );
  render();
}

async function patchEdge(edgeId, from, to) {
  State.board = await api(
    `/api/boards/${State.board.id}/edges/${encodeURIComponent(edgeId)}`,
    { method: "PATCH", body: JSON.stringify({ from, to }) }
  );
  render();
}

async function setStatus(kind, id, status) {
  State.board = await api(
    `/api/boards/${State.board.id}/${kind}/${encodeURIComponent(id)}/status`,
    { method: "POST", body: JSON.stringify({ status }) }
  );
  render();
}

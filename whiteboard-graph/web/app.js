// Renders nodes/edges as SVG, supports node dragging and selection.

const SVG_NS = "http://www.w3.org/2000/svg";
const NODE_W = 150;
const NODE_H = 64;

function el(tag, attrs = {}, parent) {
  const node = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
  if (parent) parent.appendChild(node);
  return node;
}

function nodeById(id) {
  return State.board?.nodes.find((n) => n.id === id);
}
function edgeById(id) {
  return State.board?.edges.find((e) => e.id === id);
}

function render() {
  renderWarnings();
  renderEdges();
  renderNodes();
  renderRuns();
  renderAudit();
  renderInspector();
}

function renderWarnings() {
  const bar = document.getElementById("warningBar");
  bar.innerHTML = "";
  const warnings = State.board?.warnings || [];
  if (!warnings.length) {
    bar.innerHTML = '<div class="warning">无循环或悬空连线告警。</div>';
    return;
  }
  for (const w of warnings) {
    const div = document.createElement("div");
    div.className = `warning ${w.severity === "error" ? "error" : ""}`;
    div.textContent = `[${w.code}] ${w.message}`;
    bar.appendChild(div);
  }
}

function anchorPoint(node, target) {
  const dx = target.x - node.position.x;
  const dy = target.y - node.position.y;
  if (Math.abs(dx) * NODE_H > Math.abs(dy) * NODE_W) {
    return { x: node.position.x + Math.sign(dx) * NODE_W / 2, y: node.position.y };
  }
  return { x: node.position.x, y: node.position.y + Math.sign(dy) * NODE_H / 2 };
}

function renderEdges() {
  const layer = document.getElementById("edgeLayer");
  layer.innerHTML = "";
  if (!State.board) return;
  for (const edge of State.board.edges) {
    const from = nodeById(edge.from.nodeId);
    const to = nodeById(edge.to.nodeId);
    if (!from || !to) continue;
    const p1 = anchorPoint(from, to.position);
    const p2 = anchorPoint(to, from.position);
    const g = el("g", { class: `edge ${edge.status} ${edge.undeterminable ? "undeterminable" : ""}` }, layer);
    if (State.selected.kind === "edge" && State.selected.id === edge.id) {
      g.classList.add("selected");
    }
    const marker = edge.status === "confirmed" ? "url(#arrow)" : "url(#arrowPending)";
    el("path", {
      d: `M ${p1.x} ${p1.y} L ${p2.x} ${p2.y}`,
      "marker-end": marker,
    }, g);
    const label = el("text", {
      x: (p1.x + p2.x) / 2,
      y: (p1.y + p2.y) / 2 - 6,
      class: "edge-label",
    }, g);
    label.textContent = edge.undeterminable
      ? `${edge.id} · 方向待确认`
      : `${edge.id} · ${edge.status}`;
    g.addEventListener("click", (ev) => {
      ev.stopPropagation();
      State.selected = { kind: "edge", id: edge.id };
      render();
    });
  }
}

function renderNodes() {
  const layer = document.getElementById("nodeLayer");
  layer.innerHTML = "";
  if (!State.board) return;
  for (const node of State.board.nodes) {
    const g = el("g", {
      class: `node ${node.status} draggable`,
      transform: `translate(${node.position.x - NODE_W / 2}, ${node.position.y - NODE_H / 2})`,
    }, layer);
    if (State.selected.kind === "node" && State.selected.id === node.id) {
      g.classList.add("selected");
    }
    el("rect", { width: NODE_W, height: NODE_H }, g);
    const title = el("text", { x: NODE_W / 2, y: 26 }, g);
    title.textContent = node.label;
    const sub = el("text", { x: NODE_W / 2, y: 46, class: "sub" }, g);
    sub.textContent = `${node.id} · ${node.status}${node.stale ? " · 缺失" : ""}`;
    g.addEventListener("click", (ev) => {
      ev.stopPropagation();
      State.selected = { kind: "node", id: node.id };
      render();
    });
    enableDrag(g, node);
  }
}

function enableDrag(group, node) {
  let start = null;
  group.addEventListener("mousedown", (ev) => {
    start = { mx: ev.clientX, my: ev.clientY, pos: { ...node.position } };
    group.classList.add("dragging");
    ev.preventDefault();
  });
  window.addEventListener("mousemove", (ev) => {
    if (!start) return;
    node.position = {
      x: start.pos.x + (ev.clientX - start.mx),
      y: start.pos.y + (ev.clientY - start.my),
    };
    render();
  });
  window.addEventListener("mouseup", async () => {
    if (!start) return;
    const moved = start.pos.x !== node.position.x || start.pos.y !== node.position.y;
    start = null;
    group.classList.remove("dragging");
    if (moved) {
      try {
        await patchNode(node.id, { op: "move", position: node.position });
      } catch (err) {
        alert(err.message);
        await openBoard(State.board.id);
      }
    }
  });
}

function renderRuns() {
  const box = document.getElementById("runList");
  box.innerHTML = "";
  for (const run of (State.board?.runs || []).slice().reverse()) {
    const div = document.createElement("div");
    div.className = "run-item";
    div.innerHTML = `<b>${run.id}</b> · ${run.version}<br>` +
      `状态 ${run.status} · 新增 ${run.added.length} · 更新 ${run.updated.length} · ` +
      `受保护 ${run.preserved.length}<br>` +
      `图片 ${run.imageName} · ${run.imageBytes}B · ${run.at}`;
    box.appendChild(div);
  }
}

function renderAudit() {
  const box = document.getElementById("auditList");
  box.innerHTML = "";
  for (const entry of (State.board?.audit || []).slice().reverse()) {
    const div = document.createElement("div");
    div.className = "audit-item";
    const detail = document.createElement("details");
    const summary = document.createElement("summary");
    summary.textContent = `${entry.at} ${entry.actor}(${entry.role}) ${entry.action} → ${entry.target}`;
    detail.appendChild(summary);
    const pre = document.createElement("pre");
    pre.textContent = JSON.stringify({ before: entry.before, after: entry.after }, null, 1);
    detail.appendChild(pre);
    div.appendChild(detail);
    box.appendChild(div);
  }
}

document.getElementById("createBtn").addEventListener("click", () => {
  createBoard().catch((e) => alert(e.message));
});
document.getElementById("boardSelect").addEventListener("change", (e) => {
  openBoard(e.target.value).catch((err) => alert(err.message));
});
document.getElementById("photo").addEventListener("change", (e) => {
  const file = e.target.files[0];
  if (file) uploadPhoto(file).catch((err) => alert(err.message));
  e.target.value = "";
});
document.getElementById("canvas").addEventListener("click", () => {
  State.selected = { kind: null, id: null };
  render();
});

loadBoards("boardSelect").catch((err) => alert(err.message));

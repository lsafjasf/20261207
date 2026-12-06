"use strict";

const state = {
  scenarios: [],
  snapshots: [],
  selectedSnapshotId: null,
  view: null,
};

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : null;
  if (!res.ok) {
    throw new Error(data?.error || `${res.status} ${res.statusText}`);
  }
  return data;
}

const $ = (sel) => document.querySelector(sel);

function el(tag, attrs = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs)) {
    if (key === "class") node.className = value;
    else if (key === "text") node.textContent = value;
    else if (key.startsWith("on")) node.addEventListener(key.slice(2), value);
    else node.setAttribute(key, value);
  }
  for (const child of children.flat()) {
    if (child == null) continue;
    node.append(child.nodeType ? child : document.createTextNode(String(child)));
  }
  return node;
}

function pill(status) {
  return el("span", { class: `pill ${status}`, text: status });
}

function fmtTime(value) {
  if (!value) return "—";
  return new Date(value).toISOString().replace(".000Z", "Z");
}

function toLocalInput(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  const pad = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

function showResult(selector, node, isError) {
  const box = $(selector);
  box.innerHTML = "";
  if (typeof node === "string") {
    box.append(el("p", { class: isError ? "err" : "ok", text: node }));
  } else {
    box.append(node);
  }
}

async function loadScenarios() {
  state.scenarios = await api("/api/mockdata");
  const select = $("#mock-select");
  select.innerHTML = "";
  for (const sc of state.scenarios) {
    select.append(el("option", { value: sc.id, text: `${sc.title}（${sc.candidateCount} 个候选）` }));
  }
}

async function loadSnapshots(selectId = null) {
  state.snapshots = await api("/api/snapshots");
  const select = $("#snapshot-select");
  const previous = state.selectedSnapshotId;
  select.innerHTML = "";
  if (state.snapshots.length === 0) {
    select.append(el("option", { value: "", text: "（暂无快照，请先回放 mock 或锁定查询）" }));
    state.selectedSnapshotId = null;
    state.view = null;
    renderSnapshotView();
    renderConflicts();
    renderCandidates();
    renderPreview(null);
    return;
  }
  for (const snap of state.snapshots) {
    select.append(el("option", {
      value: snap.id,
      text: `${snap.id} · v${snap.version} · ${snap.queryId} · ${snap.query.title}`,
    }));
  }
  const nextId = selectId || (previous && state.snapshots.some((s) => s.id === previous) ? previous : state.snapshots[state.snapshots.length - 1].id);
  select.value = nextId;
  state.selectedSnapshotId = nextId;
  await loadView(nextId);
}

async function loadView(snapshotId) {
  if (!snapshotId) return;
  state.view = await api(`/api/snapshots/${snapshotId}`);
  renderSnapshotView();
  renderConflicts();
  renderCandidates();
  renderPreview(state.view.snapshot);
  prefillForm(state.view.snapshot);
}

function renderSnapshotView() {
  const box = $("#snapshot-view");
  box.innerHTML = "";
  if (!state.view) {
    box.append(el("p", { class: "muted", text: "未选择快照" }));
    return;
  }
  const snap = state.view.snapshot;
  const q = snap.query;
  box.append(
    el("div", { class: "grid2" },
      el("div", { class: "kv" }, el("div", {}, el("b", { text: "快照 ID：" }), snap.id),
        el("div", {}, el("b", { text: "版本：" }), `v${snap.version}`),
        el("div", {}, el("b", { text: "来源：" }), snap.source),
        el("div", {}, el("b", { text: "锁定时间：" }), fmtTime(snap.lockedAt))),
      el("div", { class: "kv" }, el("div", {}, el("b", { text: "标题：" }), q.title),
        el("div", {}, el("b", { text: "单位：" }), q.unit),
        el("div", {}, el("b", { text: "时间窗：" }), `${fmtTime(q.timeWindow.start)} ~ ${fmtTime(q.timeWindow.end)}`),
        el("div", {}, el("b", { text: "字段口径：" }), q.fields.map((f) => `${f.field}(${f.agg}/${f.dataType})`).join(", ")))),
    el("div", { class: "kv", style: "margin-top:8px" },
      el("b", { text: "锁定图例（唯一合法来源）：" }),
      q.series.map((s) => `${s.key}=${s.label}[${s.unit}]`).join(" · ")),
    el("pre", { text: JSON.stringify(snap.itemHashes, null, 2) }),
  );
}

function prefillForm(snap) {
  if (!snap) return;
  const form = $("#candidate-form");
  form.title.value = snap.query.title;
  form.unit.value = snap.query.unit;
  form.start.value = toLocalInput(snap.query.timeWindow.start);
  form.end.value = toLocalInput(snap.query.timeWindow.end);
  form.legend.value = JSON.stringify(snap.query.series.map((s) => ({ key: s.key, label: s.label })), null, 2);
}

const ITEM_LABEL = {
  title: "标题",
  unit: "单位",
  legend: "图例",
  timeWindow: "时间窗",
};

function renderConflicts() {
  const box = $("#conflict-list");
  box.innerHTML = "";
  const conflicts = state.view?.conflicts ?? [];
  if (conflicts.length === 0) {
    box.append(el("p", { class: "ok", text: "当前快照没有冲突记录。" }));
    return;
  }
  for (const c of conflicts) {
    const noteInput = el("input", { placeholder: "处理备注（可选）" });
    const item = el("div", { class: "item" },
      el("h3", {}, `${ITEM_LABEL[c.item] || c.item} · ${c.kind} `, pill(c.status)),
      el("div", { class: "kv" },
        el("div", {}, el("b", { text: "锁定口径 expected：" }), JSON.stringify(c.expected)),
        el("div", {}, el("b", { text: "候选实际 actual：" }), JSON.stringify(c.actual)),
        el("div", {}, el("b", { text: "阻断投递：" }), String(c.blocking), " · ",
          el("b", { text: "可人工确认：" }), String(c.confirmable)),
        c.manual ? el("div", {}, el("b", { text: `人工处理（${c.manual.decision}）：` }),
          `${c.manual.caller} @ ${fmtTime(c.manual.at)} ${c.manual.note || ""}`) : null,
      ),
    );
    if (c.confirmable && (c.status === "open" || c.status === "confirmed" || c.status === "disputed")) {
      item.append(el("div", { class: "actions" },
        noteInput,
        el("button", {
          text: "确认接受",
          onclick: () => confirmConflict(c.id, "confirmed", noteInput.value),
        }),
        el("button", {
          text: "标记争议",
          onclick: () => confirmConflict(c.id, "disputed", noteInput.value),
        }),
      ));
    } else if (!c.confirmable) {
      item.append(el("div", { class: "actions" },
        el("span", { class: "err", text: "该图例在查询结果中不存在，系统不会补造，请从候选中移除后重新提交。" })));
    }
    box.append(item);
  }
}

async function confirmConflict(id, decision, note) {
  try {
    await api(`/api/conflicts/${id}/confirm`, {
      method: "POST",
      body: { caller: "browser-user", decision, note },
    });
    await loadView(state.selectedSnapshotId);
  } catch (err) {
    alert(err.message);
  }
}

function renderCandidates() {
  const box = $("#candidate-list");
  box.innerHTML = "";
  const candidates = state.view?.candidates ?? [];
  if (candidates.length === 0) {
    box.append(el("p", { class: "muted", text: "暂无候选版本。" }));
    return;
  }
  for (const cand of [...candidates].reverse()) {
    box.append(el("div", { class: "item" },
      el("h3", {}, `${cand.id} · v${cand.version} · ${cand.source} `, pill(cand.status)),
      el("div", { class: "kv" },
        el("div", {}, el("b", { text: "标题：" }), cand.config.title),
        el("div", {}, el("b", { text: "单位：" }), cand.config.unit),
        el("div", {}, el("b", { text: "时间窗：" }),
          `${fmtTime(cand.config.timeWindow.start)} ~ ${fmtTime(cand.config.timeWindow.end)}`),
        el("div", {}, el("b", { text: "图例：" }),
          cand.config.legend.map((l) => `${l.key}=${l.label}`).join(" · ") || "（空）"),
        cand.delivery ? el("div", { class: "ok" }, `已投递：${cand.delivery.path}`) : null,
      ),
      el("div", { class: "actions" },
        el("button", { text: "版本校验", onclick: () => validateCandidate(cand.id) }),
        el("button", {
          text: "投递 JSON 文件",
          onclick: () => deliverCandidate(cand.id),
        }),
      ),
    ));
  }
}

async function validateCandidate(id) {
  try {
    const report = await api(`/api/candidates/${id}/validate`, { method: "POST" });
    await loadView(state.selectedSnapshotId);
    showResult("#candidate-result",
      report.valid ? `校验通过：${id} 可投递。` :
        `校验未通过：未决阻断 ${report.openBlocking.length}，争议 ${report.disputed.length}，虚构图例 ${report.fabricatedLegends.length}，快照最新=${report.snapshotFresh}`,
      !report.valid);
  } catch (err) {
    alert(err.message);
  }
}

async function deliverCandidate(id) {
  try {
    const delivery = await api(`/api/candidates/${id}/deliver`, {
      method: "POST",
      body: { caller: "browser-user" },
    });
    await loadView(state.selectedSnapshotId);
    showResult("#candidate-result", `已原子写入 JSON：${delivery.path}`);
  } catch (err) {
    alert(err.message);
  }
}

$("#candidate-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!state.selectedSnapshotId) {
    alert("请先选择或锁定一个查询快照");
    return;
  }
  const form = event.currentTarget;
  let legend;
  try {
    legend = JSON.parse(form.legend.value);
  } catch (err) {
    alert(`图例 JSON 解析失败：${err.message}`);
    return;
  }
  const body = {
    caller: "browser-user",
    source: "manual",
    config: {
      title: form.title.value,
      unit: form.unit.value,
      legend,
      timeWindow: {
        start: new Date(form.start.value).toISOString(),
        end: new Date(form.end.value).toISOString(),
      },
    },
  };
  try {
    const data = await api(`/api/snapshots/${state.selectedSnapshotId}/candidates`, {
      method: "POST",
      body,
    });
    await loadView(state.selectedSnapshotId);
    const count = data.conflicts.length;
    showResult("#candidate-result",
      count === 0 ? `候选 ${data.candidate.id} 与锁定快照完全一致，可直接校验投递。`
        : `候选 ${data.candidate.id} 产生 ${count} 项冲突，请在下方逐项处理。`,
      count > 0);
  } catch (err) {
    alert(err.message);
  }
});

$("#snapshot-select").addEventListener("change", async (event) => {
  state.selectedSnapshotId = event.target.value;
  await loadView(state.selectedSnapshotId);
});

$("#btn-refresh").addEventListener("click", async () => {
  if (!state.view) {
    alert("请先选择快照");
    return;
  }
  const snap = state.view.snapshot;
  const raw = prompt("粘贴回刷后的查询结果 JSON（留空则仅修改时间窗演示局部失效）", "");
  let query;
  if (raw) {
    try {
      query = JSON.parse(raw);
    } catch (err) {
      alert(`JSON 解析失败：${err.message}`);
      return;
    }
  } else {
    query = structuredClone(snap.query);
    query.timeWindow.end = new Date(Date.parse(query.timeWindow.end) + 86400000).toISOString();
  }
  try {
    const report = await api("/api/snapshots/refresh", {
      method: "POST",
      body: { queryId: snap.queryId, scenario: snap.scenario, source: snap.source, query },
    });
    await loadSnapshots(report.newSnapshotId);
    showResult("#replay-result",
      `回刷完成：变化维度 [${report.changedItems.join(", ") || "无"}]，失效 ${report.invalidatedConflictIds.length} 项，保留 ${report.preservedConflictIds.length} 项人工标注。`);
  } catch (err) {
    alert(err.message);
  }
});

$("#btn-replay").addEventListener("click", async () => {
  const scenarioId = $("#mock-select").value;
  try {
    const summary = await api(`/api/mockdata/${scenarioId}/replay`, {
      method: "POST",
      body: { caller: "browser-user" },
    });
    await loadSnapshots(summary.snapshots[0].id);
    showResult("#replay-result",
      `回放 ${summary.run.id}：快照 ${summary.snapshotIds.join(", ")}，候选 ${summary.candidateIds.length} 个，冲突 ${summary.conflictIds.length} 项；历史版本全部保留。`);
  } catch (err) {
    alert(err.message);
  }
});

const PALETTE = ["#5aa2ff", "#4cc38a", "#e5a33d", "#ef6a6a", "#b58cff"];

function renderPreview(snap) {
  const box = $("#chart-preview");
  box.innerHTML = "";
  if (!snap || snap.query.series.length === 0) {
    box.append(el("p", { class: "muted", text: "暂无可预览的系列" }));
    return;
  }
  const width = 640;
  const height = 240;
  const pad = 34;
  let max = 0;
  for (const s of snap.query.series) {
    for (const p of s.points) max = Math.max(max, p.value);
  }
  max = max || 1;
  const points = snap.query.series[0].points.length;
  const xAt = (i) => pad + (i * (width - 2 * pad)) / Math.max(1, points - 1);
  const yAt = (v) => height - pad - (v / max) * (height - 2 * pad);

  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
  const line = document.createElementNS("http://www.w3.org/2000/svg", "line");
  line.setAttribute("x1", pad); line.setAttribute("x2", width - pad);
  line.setAttribute("y1", height - pad); line.setAttribute("y2", height - pad);
  line.setAttribute("stroke", "#2c3a55");
  svg.append(line);

  const legendRow = el("div", { style: "margin:8px 4px; display:flex; gap:16px; flex-wrap:wrap" });
  snap.query.series.forEach((series, idx) => {
    const color = PALETTE[idx % PALETTE.length];
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    const d = series.points.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i)},${yAt(p.value)}`).join(" ");
    path.setAttribute("d", d);
    path.setAttribute("fill", "none");
    path.setAttribute("stroke", color);
    path.setAttribute("stroke-width", "2");
    svg.append(path);
    legendRow.append(el("span", {}, el("span", { class: "legend-swatch", style: `background:${color}` }), `${series.label}（${series.unit}）`));
  });
  box.append(
    el("div", { class: "kv" }, el("b", { text: snap.query.title }), ` · 单位 ${snap.query.unit} · ${fmtTime(snap.query.timeWindow.start)} ~ ${fmtTime(snap.query.timeWindow.end)}`),
    svg,
    legendRow,
  );
}

async function init() {
  await loadScenarios();
  await loadSnapshots();
}

init().catch((err) => alert(err.message));

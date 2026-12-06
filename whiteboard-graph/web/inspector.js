// Side panel: step-by-step review controls for the selected object.

function renderInspector() {
  const box = document.getElementById("detail");
  box.innerHTML = "";
  const sel = State.selected;
  if (!sel.kind) {
    box.innerHTML = '<p class="hint">点击节点或连线查看详情。</p>';
    return;
  }
  if (sel.kind === "node") renderNodeInspector(box, nodeById(sel.id));
  if (sel.kind === "edge") renderEdgeInspector(box, edgeById(sel.id));
}

function statusTag(obj) {
  const extra = obj.undeterminable ? '<span class="tag undeterminable">方向待确认</span>' : "";
  return `<span class="tag ${obj.status}">${obj.status}</span>${extra}`;
}

function actionButtons(kind, obj) {
  return `<div class="row">
    <button class="primary" onclick="setStatus('${kind}','${obj.id}','confirmed').catch(e=>alert(e.message))">确认</button>
    <button class="danger" onclick="setStatus('${kind}','${obj.id}','rejected').catch(e=>alert(e.message))">驳回</button>
  </div>`;
}

function renderNodeInspector(box, node) {
  if (!node) return;
  box.innerHTML = `
    <p><b>${node.label}</b> ${statusTag(node)}</p>
    <p class="kv">ID <b>${node.id}</b> · 来源 <b>${node.sourceRef}</b></p>
    <p class="kv">原始坐标 <b>${node.original.x}, ${node.original.y}</b></p>
    <p class="kv">当前坐标 <b>${node.position.x}, ${node.position.y}</b>${node.stale ? " · 本次拍摄缺失" : ""}</p>
    <p class="kv">首见 <b>${node.firstSeenRun}</b> · 最近 <b>${node.lastSeenRun}</b></p>
    <div class="row">
      <input id="newLabel" value="${node.label}" placeholder="修正标签" />
      <button onclick="saveLabel('${node.id}')">保存标签</button>
    </div>
    <p class="kv">mock 标签候选（点击采用）</p>
    <div class="row">
      ${(node.candidates || []).map((c) =>
        `<button class="candidate" onclick="useCandidate('${node.id}', '${c}')">${c}</button>`).join("")}
    </div>
    ${actionButtons("nodes", node)}
    <p class="kv">人工移动记录 ${node.changes.length} 条</p>
  `;
}

async function saveLabel(nodeId) {
  const label = document.getElementById("newLabel").value.trim();
  if (!label) return;
  try {
    await patchNode(nodeId, { op: "relabel", label });
  } catch (err) {
    alert(err.message);
  }
}

async function useCandidate(nodeId, label) {
  try {
    await patchNode(nodeId, { op: "relabel", label });
  } catch (err) {
    alert(err.message);
  }
}

function nodeOptions(selectedId) {
  return State.board.nodes
    .map((n) => `<option value="${n.id}" ${n.id === selectedId ? "selected" : ""}>${n.label} (${n.id})</option>`)
    .join("");
}

function renderEdgeInspector(box, edge) {
  if (!edge) return;
  const diff = edge.diff;
  box.innerHTML = `
    <p><b>${edge.id}</b> ${statusTag(edge)}</p>
    <p class="kv">来源 <b>${edge.sourceRef}</b> · 方向置信
      <b>${edge.directionConfident ? "是" : "否"}</b></p>
    <div class="row">
      <label>起点
        <select id="edgeFrom">${nodeOptions(edge.from.nodeId)}</select>
      </label>
      <label>终点
        <select id="edgeTo">${nodeOptions(edge.to.nodeId)}</select>
      </label>
    </div>
    <div class="row">
      <button class="primary" onclick="saveEdge('${edge.id}')">修正依赖方向</button>
    </div>
    <p class="kv">首见 <b>${edge.firstSeenRun}</b> · 最近 <b>${edge.lastSeenRun}</b>${edge.stale ? " · 本次缺失" : ""}</p>
    ${diff ? `<p class="kv">运行编号 <b>${diff.runId}</b>（${diff.version}）<br>
      处理状态 <b>${edge.status}</b><br>
      差异范围 <b>${diff.index + 1}/${diff.totalInRun}</b> · ${diff.description}</p>` : ""}
    ${actionButtons("edges", edge)}
    <p class="hint">无法判定方向的连线保持待确认，修正后才能确认。</p>
  `;
}

async function saveEdge(edgeId) {
  const from = document.getElementById("edgeFrom").value;
  const to = document.getElementById("edgeTo").value;
  if (from === to) return alert("起点与终点不能相同");
  try {
    await patchEdge(edgeId, from, to);
  } catch (err) {
    alert(err.message);
  }
}

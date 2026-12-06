const state = {
  overview: null,
  recordingId: "",
  recording: null,
  draft: null,
  archives: [],
  tab: "workbench",
  loading: true,
  busy: false,
  validationOpen: false,
  modal: null,
  error: "",
};

const $app = document.querySelector("#app");
const esc = (value = "") => String(value)
  .replaceAll("&", "&amp;")
  .replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;")
  .replaceAll('"', "&quot;")
  .replaceAll("'", "&#039;");

const fmtMS = (ms) => {
  const value = Number(ms) || 0;
  const totalSeconds = Math.max(0, value) / 1000;
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = Math.floor(totalSeconds % 60);
  const millis = Math.round(value % 1000);
  return `${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}.${String(millis).padStart(3, "0")}`;
};

const fmtDate = (iso) => {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat("zh-CN", {
    month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false,
  }).format(date);
};

const statusText = {
  review: "待审批",
  archived: "已归档",
  needs_changes: "待修正",
};

async function request(path, options = {}) {
  const response = await fetch(path, options);
  const text = await response.text();
  let body = {};
  if (text) {
    try { body = JSON.parse(text); } catch { body = { raw: text }; }
  }
  if (!response.ok) {
    const message = body?.error?.message || `本地请求失败（${response.status}）`;
    const error = new Error(message);
    error.status = response.status;
    error.body = body;
    throw error;
  }
  return body;
}

function toast(title, message = "", type = "info") {
  const stack = document.querySelector(".toast-stack") || document.createElement("div");
  stack.className = "toast-stack";
  const icon = type === "success" ? "✓" : type === "error" ? "!" : "i";
  stack.insertAdjacentHTML("beforeend", `
    <div class="toast ${type}">
      <div class="toast-icon">${icon}</div>
      <div class="toast-copy"><strong>${esc(title)}</strong>${message ? `<span>${esc(message)}</span>` : ""}</div>
    </div>`);
  if (!stack.isConnected) document.body.append(stack);
  setTimeout(() => stack.firstElementChild?.remove(), 4200);
}

function findCurrentDraft() {
  if (!state.overview || !state.recordingId) return null;
  return state.overview.drafts.find((draft) => draft.recordingId === state.recordingId) || null;
}

function currentArchivedSummary() {
  if (!state.draft?.archivedId) return null;
  return state.overview?.archives.find((item) => item.id === state.draft.archivedId) || null;
}

async function loadOverview() {
  state.overview = await request("/api/overview");
}

async function selectRecording(id, options = {}) {
  state.recordingId = id;
  state.validationOpen = false;
  try {
    const detail = await request(`/api/recordings/${encodeURIComponent(id)}`);
    state.recording = detail.recording;
    state.draft = detail.draft;
    state.archives = detail.archives || [];
  } catch (error) {
    state.error = error.message;
  }
  if (!options.silent) render();
}

async function boot() {
  try {
    await loadOverview();
    const preferred = state.overview.recordings.find((item) => item.draftStatus !== "archived")
      || state.overview.recordings[0];
    if (preferred) await selectRecording(preferred.id, { silent: true });
    state.loading = false;
  } catch (error) {
    state.loading = false;
    state.error = error.message;
  }
  render();
}

function render() {
  const stats = state.overview?.stats || { recordings: 0, pendingSteps: 0, archives: 0, failures: 0 };
  $app.innerHTML = `
    <div class="app-shell">
      <header class="topbar">
        <div class="brand">
          <div class="brand-mark" aria-hidden="true"><span></span><span></span><span></span><span></span></div>
          <div>
            <h1 class="brand-title">Stepsnap</h1>
            <p class="brand-sub">Screen to manual · local only</p>
          </div>
        </div>
        ${renderNav(stats)}
        <div class="local-chip"><span class="local-dot"></span>本地服务 · 无外部传输</div>
      </header>
      ${state.loading ? renderLoading() : state.error ? renderFatal() : renderPage()}
      <div class="toast-stack"></div>
      ${state.modal ? renderModal() : ""}
    </div>`;
}

function renderNav(stats) {
  const item = (tab, label, count = null) => `
    <button class="nav-button ${state.tab === tab ? "active" : ""}" data-action="switch-tab" data-tab="${tab}">
      ${label}${count !== null ? `<span class="nav-count">${count}</span>` : ""}
    </button>`;
  return `<nav class="main-nav" aria-label="主导航">
    ${item("workbench", "录屏工作台")}
    ${item("history", "历史快照", stats.archives)}
    ${item("failures", "失败记录", stats.failures)}
  </nav>`;
}

function renderLoading() {
  return `<main class="page"><div class="loading"><div class="spinner"></div><p>正在读取本地录屏与审批数据…</p></div></main>`;
}

function renderFatal() {
  return `<main class="page"><div class="fatal"><h2>无法读取本地工作区</h2><p>${esc(state.error)}</p></div></main>`;
}

function renderPage() {
  if (state.tab === "history") return renderHistoryPage();
  if (state.tab === "failures") return renderFailuresPage();
  return renderWorkbench();
}

function renderStats(stats) {
  return `<div class="top-stats">
    <div class="stat-chip"><div class="stat-value">${stats.recordings}</div><div class="stat-label">Recordings</div></div>
    <div class="stat-chip"><div class="stat-value">${stats.pendingSteps}</div><div class="stat-label">待确认步骤</div></div>
    <div class="stat-chip"><div class="stat-value">${stats.archives}</div><div class="stat-label">JSON 快照</div></div>
    <div class="stat-chip"><div class="stat-value">${stats.failures}</div><div class="stat-label">失败记录</div></div>
  </div>`;
}

function renderWorkbench() {
  const rec = state.recording;
  const draft = state.draft;
  return `<main class="page">
    <div class="overview-strip">
      <div><p class="eyebrow">LOCAL REVIEW DESK</p><h2 class="page-title">录屏转写工作台</h2>
      <p class="page-sub">按画面变化识别动作，逐项核对后归档为可下载 JSON。</p></div>
      ${renderStats(state.overview.stats)}
    </div>
    <div class="workbench">
      <aside class="sidebar-card">
        <div class="sidebar-heading"><h2>录屏队列</h2><span>${state.overview.recordings.length} 段</span></div>
        <div class="recording-list">${state.overview.recordings.map(renderRecordingItem).join("")}</div>
        <div class="side-note"><b>识别策略</b><br>连续画面按内容签名分段；窗口位移不改变签名；同语义动作按首次时间合并，保留全部点击时间戳。</div>
      </aside>
      <div class="content-stack">
        ${rec ? renderHero(rec, draft) : renderNoRecording()}
        ${rec ? renderTimeline(rec, draft) : ""}
        ${draft ? renderApproval(draft) : rec ? renderNoDraft(rec) : ""}
      </div>
    </div>
  </main>`;
}

function renderRecordingItem(rec) {
  const active = rec.id === state.recordingId;
  const status = rec.draftStatus || "review";
  return `<button class="recording-item ${active ? "active" : ""}" data-action="select-recording" data-id="${esc(rec.id)}">
    <div class="recording-top">
      <div class="recording-icon">${rec.frameCount}</div>
      <div>
        <p class="recording-name">${esc(rec.name)}</p>
        <p class="recording-meta">${fmtMS(rec.durationMs)} · ${rec.clickCount} 次点击</p>
      </div>
    </div>
    <div class="recording-bottom">
      <span class="badge ${status}">${statusText[status] || esc(status)}</span>
      <span class="badge neutral">${rec.stepCount || 0} 步</span>
      ${rec.archivedVersion ? `<span class="badge archived">v${rec.archivedVersion} JSON</span>` : ""}
    </div>
  </button>`;
}

function renderHero(rec, draft) {
  return `<section class="recording-hero">
    <div class="hero-top">
      <div class="hero-icon">REC</div>
      <div class="hero-copy">
        <h1>${esc(rec.name)}</h1>
        <p>${esc(rec.description)}</p>
        <div class="hero-meta">
          <span class="hero-pill">${esc(rec.source)}</span>
          <span class="hero-pill">${esc(rec.windowTitle)}</span>
          <span class="hero-pill">${rec.frames.length} 帧 · ${rec.pointer.length} 轨迹事件</span>
          <span class="hero-pill">录屏 ${fmtMS(rec.durationMs)}</span>
        </div>
      </div>
      <div class="hero-actions">
        <button class="button dark" data-action="reanalyze">重新识别</button>
        ${state.archives.length ? `<button class="button dark" data-action="switch-tab" data-tab="history">历史快照</button>` : ""}
      </div>
    </div>
  </section>`;
}

function renderTimeline(rec, draft) {
  const duration = Math.max(1, rec.durationMs);
  const segments = (draft?.steps || []).map((step) => {
    const left = Math.max(0, Math.min(100, step.startMs / duration * 100));
    const width = Math.max(1.5, Math.min(100 - left, (step.endMs - step.startMs) / duration * 100));
    return `<div class="timeline-segment ${step.reviewed ? "" : "active"}" style="left:${left}%;width:${width}%">
      <span>${esc(step.title)}</span></div>`;
  }).join("");
  const clicks = rec.pointer.filter((event) => event.kind === "click").map((event) => `
    <div class="timeline-click" style="left:${Math.max(0, Math.min(100, event.timestampMs / duration * 100))}%" title="${esc(event.targetLabel)} @ ${fmtMS(event.timestampMs)}"></div>`).join("");
  const marks = [0, 0.25, 0.5, 0.75, 1].map((value) => `<span>${fmtMS(duration * value)}</span>`).join("");
  return `<section class="panel timeline-panel">
    <div class="panel-head"><h3 class="panel-title">画面变化时间线</h3><span class="panel-hint">${rec.frames.length} 帧 / ${rec.pointer.length} 轨迹样本</span></div>
    <div class="timeline">${segments}${clicks}<div class="timeline-axis">${marks}</div></div>
    <div class="timeline-caption">
      <span><i class="legend-bar"></i>识别出的动作阶段</span>
      <span><i class="legend-dot"></i>鼠标点击</span>
      <span>窗口重排已按画面内容归一化，不新增阶段</span>
    </div>
  </section>`;
}

function renderNoRecording() {
  return `<section class="panel empty-state"><div class="empty-icon">REC</div><h3>选择一段本地录屏</h3><p>从左侧队列选择录屏，查看按画面变化识别出的操作阶段。</p></section>`;
}

function renderNoDraft(rec) {
  return `<section class="panel empty-state"><div class="empty-icon">→</div><h3>尚未生成步骤说明</h3><p>对这段录屏运行本地识别，自动提取画面阶段、鼠标轨迹和 mock OCR 文本。</p><button class="button primary" data-action="reanalyze">开始识别</button></section>`;
}

function renderApproval(draft) {
  const archived = draft.status === "archived";
  const pending = draft.steps.filter((step) => !step.reviewed).length;
  const summary = currentArchivedSummary();
  return `<section class="panel approval-panel">
    <div class="approval-head">
      <div class="approval-head-copy">
        <h2>分步审批</h2>
        <p>${draft.steps.length} 个步骤 · ${archived ? "已通过逐项确认" : pending ? pending + " 个待确认" : "全部已确认"}</p>
      </div>
      <span class="version-pill">说明版本 <b>v${draft.version}</b></span>
      <span class="badge ${draft.status}">${statusText[draft.status] || esc(draft.status)}</span>
      <div class="approval-actions">
        ${archived ? "" : `<button class="button" data-action="review-all">全部确认</button>
        <button class="button" data-action="validate">${draft.validation ? "重新校验" : "运行校验"}</button>`}
        ${archived ? `<a class="button success" href="/api/archives/${esc(draft.archivedId)}/download">下载归档 JSON</a>`
          : `<button class="button primary" data-action="archive">校验并归档</button>`}
      </div>
    </div>
    ${archived ? renderArchiveBanner(summary) : ""}
    ${draft.validation ? renderValidation(draft.validation) : ""}
    <div class="steps-wrap">${draft.steps.map((step, index) => renderStep(step, index, archived)).join("")}</div>
  </section>`;
}

function renderArchiveBanner(summary) {
  if (!summary) {
    return `<div class="archive-banner"><div class="archive-banner-icon">✓</div><div class="archive-banner-copy">
      <h3>说明已完成归档</h3><p>归档 JSON 文件已写入本地 archives 目录。</p></div></div>`;
  }
  return `<div class="archive-banner">
    <div class="archive-banner-icon">✓</div>
    <div class="archive-banner-copy">
      <h3>已归档 · 说明版本 v${summary.version}</h3>
      <p>${esc(summary.file)} · ${summary.stepCount} 步 · ${summary.maskedShots} 张遮挡截图 · ${summary.mergedSteps} 个合并步骤</p>
    </div>
    <a class="button success" href="/api/archives/${esc(summary.id)}/download">下载 JSON</a>
    <button class="button" data-action="view-archive" data-id="${esc(summary.id)}">查看快照</button>
  </div>`;
}

function renderValidation(validation) {
  const failures = validation.checks.filter((check) => check.status === "fail").length;
  const warnings = validation.checks.filter((check) => check.status === "warn").length;
  return `<div class="validation-box">
    <button class="validation-summary" data-action="toggle-validation">
      <span class="validation-icon ${validation.ok ? "pass" : "fail"}">${validation.ok ? "✓" : "!"}</span>
      <span class="validation-copy">
        <strong>${validation.ok ? "校验全部通过" : "校验未通过"}</strong>
        <span>说明 v${validation.version} · ${failures} 项失败 · ${warnings} 项提示 · ${fmtDate(validation.checkedAt)}</span>
      </span>
      <span class="button ghost small">${state.validationOpen ? "收起" : "查看校验项"}</span>
    </button>
    ${state.validationOpen ? `<div class="check-list">${validation.checks.map(renderCheck).join("")}</div>` : ""}
  </div>`;
}

function renderCheck(check) {
  const icon = check.status === "pass" ? "✓" : check.status === "fail" ? "×" : "!";
  return `<div class="check-item">
    <span class="check-status ${check.status}">${icon}</span>
    <div class="check-copy"><strong>${esc(check.label)}</strong><span>${esc(check.detail)}</span></div>
  </div>`;
}

function renderStep(step, index, archived) {
  const merged = step.mergedCount > 1;
  const disabledAttr = archived ? "disabled" : "";
  const actionTimes = (step.actionTimesMs || []).map(fmtMS).join(" / ");
  return `<article class="step-card ${step.reviewed ? "reviewed" : ""}" data-step-id="${esc(step.id)}">
    <div class="shot-block">
      <img class="step-shot" src="/media/${esc(step.screenshot.assetId)}" alt="步骤 ${index + 1} 截图" data-action="open-image" data-id="${esc(step.screenshot.assetId)}" data-title="${esc(step.title)}">
      <div class="shot-top">
        <span class="step-number">STEP ${String(index + 1).padStart(2, "0")}</span>
        ${step.screenshot.masked ? `<span class="shot-badge">敏感区域已遮挡</span>` : ""}
      </div>
      <div class="shot-footer">
        <button class="button" data-action="open-image" data-id="${esc(step.screenshot.assetId)}" data-title="${esc(step.title)}">查看原图</button>
        ${archived ? "" : `<label class="button" for="shot-${esc(step.id)}">替换截图</label>
        <input class="shot-file" id="shot-${esc(step.id)}" type="file" accept="image/png,image/jpeg,image/gif" data-action="replace-screenshot" data-step-id="${esc(step.id)}">`}
        <span class="shot-meta">${step.screenshot.width}×${step.screenshot.height}${step.screenshot.replaced ? " · 已替换" : ""}</span>
      </div>
    </div>
    <div class="step-editor">
      <div class="step-editor-top">
        <input class="step-title-input" name="title" value="${esc(step.title)}" aria-label="步骤标题" maxlength="80" ${disabledAttr}>
        <span class="badge ${step.reviewed ? "archived" : "review"} review-state">${step.reviewed ? "已确认" : "待确认"}</span>
      </div>
      <textarea class="step-desc-input" name="description" aria-label="步骤说明" maxlength="1000" ${disabledAttr}>${esc(step.description)}</textarea>
      <div class="step-data">
        <label class="data-cell"><span class="data-label">开始时间 MS</span><input class="time-input" name="startMs" type="number" min="0" value="${step.startMs}" ${disabledAttr}></label>
        <label class="data-cell"><span class="data-label">结束时间 MS</span><input class="time-input" name="endMs" type="number" min="0" value="${step.endMs}" ${disabledAttr}></label>
        <div class="data-cell"><span class="data-label">点击时间</span><span class="data-value" title="${esc(actionTimes)}">${esc(actionTimes || "画面变化")}</span></div>
      </div>
      ${merged ? `<div class="merge-note"><b>已合并 ${step.mergedCount} 次重复操作</b><span>保留时间戳 ${esc(actionTimes)}，未生成重复步骤。</span></div>` : ""}
      <details class="ocr-box">
        <summary>本地 mock OCR · ${esc(step.ocrText.slice(0, 44))}${step.ocrText.length > 44 ? "…" : ""}</summary>
        <p class="ocr-text">${esc(step.ocrText)}</p>
        <p class="evidence-line">画面帧 ${esc((step.sourceFrameIds || []).join(", "))} · 鼠标证据 ${esc((step.pointerEvidence || []).map((item) => `(${item.x},${item.y})@${fmtMS(item.timestampMs)}`).join("，") || "无交互")}</p>
      </details>
      <div class="step-actions">
        <span class="save-hint">${archived ? "只读历史快照" : "修改后需重新确认本步"}</span>
        ${archived ? "" : `
          <button class="button small" data-action="save-step">保存修改</button>
          <button class="button small ${step.reviewed ? "" : "success"}" data-action="review-step" data-reviewed="${step.reviewed ? "false" : "true"}">${step.reviewed ? "撤销确认" : "确认本步"}</button>
          <button class="button small danger" data-action="delete-step">删除</button>`}
      </div>
    </div>
  </article>`;
}

function renderHistoryPage() {
  const archives = state.overview.archives;
  return `<main class="page tab-page">
    <div class="section-head">
      <div class="section-head-copy"><p class="eyebrow">IMMUTABLE SNAPSHOTS</p><h1>历史快照</h1>
      <p>每次归档生成独立 JSON，版本只增不改；可核对步骤时间戳、合并记录与遮挡截图。</p></div>
      <div class="section-actions"><button class="button" data-action="reload">刷新本地索引</button></div>
    </div>
    ${archives.length ? `<div class="history-grid">${archives.map(renderHistoryCard).join("")}</div>` : `
      <section class="panel empty-state"><div class="empty-icon">JSON</div><h3>暂无历史快照</h3>
      <p>在录屏工作台完成逐项确认和校验后，归档 JSON 会出现在这里。</p></section>`}
  </main>`;
}

function renderHistoryCard(item) {
  return `<article class="history-card">
    <div class="history-card-top">
      <div class="history-icon">✓</div>
      <div><h3>${esc(item.recordingName)}</h3><p class="history-time">${fmtDate(item.archivedAt)} · ${esc(item.id)}</p></div>
      <span class="version-pill"><b>v${item.version}</b></span>
    </div>
    <div class="history-stats">
      <div class="history-stat"><b>${item.stepCount}</b><span>步骤</span></div>
      <div class="history-stat"><b>${item.mergedSteps}</b><span>合并</span></div>
      <div class="history-stat"><b>${item.maskedShots}</b><span>遮挡截图</span></div>
    </div>
    <div class="history-file">archives/${esc(item.file)}</div>
    <div class="history-actions">
      <button class="button small primary" data-action="view-archive" data-id="${esc(item.id)}">查看快照</button>
      <a class="button small" href="/api/archives/${esc(item.id)}/download">下载 JSON</a>
    </div>
  </article>`;
}

function renderFailuresPage() {
  const failures = state.overview.failures;
  return `<main class="page tab-page">
    <div class="section-head">
      <div class="section-head-copy"><p class="eyebrow">LOCAL AUDIT LOG</p><h1>失败记录</h1>
      <p>校验或归档失败均保留本地审计记录，不覆盖历史快照，也不删除原始截图与步骤。</p></div>
      <div class="section-actions"><button class="button" data-action="reload">刷新失败记录</button></div>
    </div>
    ${failures.length ? `<div class="failure-list">${failures.map(renderFailure).join("")}</div>` : `
      <section class="panel empty-state"><div class="empty-icon">✓</div><h3>没有失败记录</h3>
      <p>当前工作区未出现校验或归档失败。</p></section>`}
  </main>`;
}

function renderFailure(item) {
  const recording = state.overview.recordings.find((rec) => rec.id === item.recordingId);
  return `<article class="failure-card">
    <div class="failure-stage">${esc(item.stage)}<br>${esc(item.code)}</div>
    <div class="failure-copy">
      <h3>${esc(item.message)}</h3>
      <p>${recording ? esc(recording.name) : esc(item.recordingId)}${item.draftId ? ` · ${esc(item.draftId)}` : ""}</p>
      ${item.details?.length ? `<ul class="failure-details">${item.details.map((detail) => `<li>${esc(detail)}</li>`).join("")}</ul>` : ""}
    </div>
    <div class="failure-time">${fmtDate(item.createdAt)}</div>
  </article>`;
}

function renderModal() {
  const modal = state.modal;
  if (modal.type === "image") {
    return `<div class="modal-backdrop" data-action="modal-backdrop">
      <div class="modal"><div class="modal-head"><div><h2 class="modal-title">${esc(modal.title)}</h2>
      <p class="modal-sub">本地步骤截图 · 敏感区域已按审批区域遮挡</p></div>
      <button class="button modal-close" data-action="close-modal">关闭</button></div>
      <div class="modal-body"><img class="modal-image" src="/media/${esc(modal.assetId)}" alt="${esc(modal.title)}"></div></div></div>`;
  }
  if (modal.type === "archive") {
    const archive = modal.data.archive;
    const summary = modal.data.summary;
    return `<div class="modal-backdrop" data-action="modal-backdrop">
      <div class="modal">
        <div class="modal-head">
          <div><h2 class="modal-title">${esc(summary.recordingName)} · v${summary.version}</h2>
          <p class="modal-sub">${esc(summary.file)} · 归档于 ${fmtDate(summary.archivedAt)}</p></div>
          <a class="button primary" href="/api/archives/${esc(summary.id)}/download">下载 JSON</a>
          <button class="button modal-close" data-action="close-modal">关闭</button>
        </div>
        <div class="modal-body">
          <div class="archive-preview-grid">${archive.steps.map(renderArchivePreview).join("")}</div>
          <div class="archive-json-note">
            schemaVersion ${archive.schemaVersion} · ${archive.steps.length} 个步骤 · 说明版本 v${archive.instructionVersion}<br>
            ${archive.validation.checks.map((check) => `${check.status === "pass" ? "✓" : check.status === "fail" ? "×" : "!"} ${esc(check.label)}：${esc(check.detail)}`).join("<br>")}
          </div>
        </div>
      </div>
    </div>`;
  }
  return "";
}

function renderArchivePreview(step) {
  return `<article class="archive-preview">
    <img src="/media/${esc(step.screenshot.assetId)}" alt="${esc(step.title)}">
    <div class="archive-preview-copy"><strong>${step.position}. ${esc(step.title)}</strong>
    <span>${fmtMS(step.startMs)} → ${fmtMS(step.endMs)}${step.mergedCount > 1 ? ` · 合并 ${step.mergedCount} 次` : ""}${step.screenshot.masked ? " · 已遮挡" : ""}</span></div>
  </article>`;
}

async function refreshAll(silent = true) {
  await loadOverview();
  if (state.recordingId) {
    await selectRecording(state.recordingId, { silent });
  }
}

async function withBusy(task) {
  if (state.busy) return;
  state.busy = true;
  try {
    await task();
  } finally {
    state.busy = false;
  }
}

document.addEventListener("click", async (event) => {
  const target = event.target.closest("[data-action]");
  if (!target) return;
  const action = target.dataset.action;
  if (action === "modal-backdrop") {
    if (event.target === target) {
      state.modal = null;
      render();
    }
    return;
  }
  if (state.busy && !["switch-tab", "select-recording", "modal-backdrop"].includes(action)) return;

  if (action === "switch-tab") {
    state.tab = target.dataset.tab;
    state.modal = null;
    render();
    window.scrollTo({ top: 0, behavior: "smooth" });
    return;
  }
  if (action === "select-recording") {
    event.preventDefault();
    state.tab = "workbench";
    await selectRecording(target.dataset.id);
    return;
  }
  if (action === "close-modal" || action === "modal-backdrop") {
    state.modal = null;
    render();
    return;
  }
  if (action === "toggle-validation") {
    state.validationOpen = !state.validationOpen;
    render();
    return;
  }
  if (action === "open-image") {
    state.modal = { type: "image", assetId: target.dataset.id, title: target.dataset.title };
    render();
    return;
  }
  if (action === "view-archive") {
    await withBusy(async () => {
      try {
        const data = await request(`/api/archives/${encodeURIComponent(target.dataset.id)}`);
        state.modal = { type: "archive", data };
        render();
      } catch (error) {
        toast("无法读取历史快照", error.message, "error");
      }
    });
    return;
  }
  if (action === "reload") {
    await withBusy(async () => {
      state.loading = true;
      render();
      try {
        await loadOverview();
        if (state.recordingId) await selectRecording(state.recordingId, { silent: true });
        state.loading = false;
        render();
        toast("本地索引已刷新", "", "success");
      } catch (error) {
        state.loading = false;
        state.error = error.message;
        render();
      }
    });
    return;
  }

  if (!state.draft) {
    if (action === "reanalyze") {
      await reanalyze();
    }
    return;
  }
  const draftId = state.draft.id;
  if (action === "reanalyze") {
    await reanalyze();
  } else if (action === "review-all") {
    await withBusy(async () => {
      try {
        const response = await request(`/api/drafts/${encodeURIComponent(draftId)}/review-all`, { method: "POST" });
        state.draft = response.draft;
        await loadOverview();
        render();
        toast("全部步骤已确认", "现在可以运行校验或直接归档", "success");
      } catch (error) {
        toast("确认失败", error.message, "error");
      }
    });
  } else if (action === "validate") {
    await withBusy(async () => {
      try {
        const response = await request(`/api/drafts/${encodeURIComponent(draftId)}/validate`, { method: "POST" });
        state.draft = response.draft;
        state.validationOpen = true;
        await loadOverview();
        render();
        toast(response.ok ? "校验全部通过" : "校验未通过", response.ok ? "可归档为本地 JSON" : "展开校验项查看修正建议", response.ok ? "success" : "error");
      } catch (error) {
        toast("校验请求失败", error.message, "error");
      }
    });
  } else if (action === "archive") {
    await withBusy(async () => {
      try {
        const response = await request(`/api/drafts/${encodeURIComponent(draftId)}/archive`, { method: "POST" });
        await loadOverview();
        await selectRecording(state.recordingId, { silent: true });
        state.modal = { type: "archive", data: response };
        render();
        toast("说明已归档", `${response.summary.file} 已写入本地 archives 目录`, "success");
      } catch (error) {
        if (error.body?.validation) {
          state.draft.validation = error.body.validation;
          state.draft.status = "needs_changes";
          state.validationOpen = true;
        }
        await loadOverview();
        render();
        toast("归档被拒绝", error.message, "error");
      }
    });
  } else if (action === "save-step") {
    const card = target.closest(".step-card");
    if (!card) return;
    await withBusy(async () => {
      const title = card.querySelector('[name="title"]').value;
      const description = card.querySelector('[name="description"]').value;
      const startMs = Number(card.querySelector('[name="startMs"]').value);
      const endMs = Number(card.querySelector('[name="endMs"]').value);
      try {
        const response = await request(`/api/drafts/${encodeURIComponent(draftId)}/steps/${encodeURIComponent(card.dataset.stepId)}`, {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ title, description, startMs, endMs }),
        });
        state.draft = response.draft;
        await loadOverview();
        render();
        toast("本步修改已保存", `说明版本更新为 v${response.draft.version}，请重新确认本步`, "success");
      } catch (error) {
        toast("保存失败", error.message, "error");
      }
    });
  } else if (action === "review-step") {
    const card = target.closest(".step-card");
    if (!card) return;
    const reviewed = target.dataset.reviewed === "true";
    await withBusy(async () => {
      try {
        const response = await request(`/api/drafts/${encodeURIComponent(draftId)}/steps/${encodeURIComponent(card.dataset.stepId)}/review`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ reviewed }),
        });
        state.draft = response.draft;
        await loadOverview();
        render();
        toast(reviewed ? "本步已确认" : "已撤销确认", reviewed ? "继续确认剩余步骤" : "", reviewed ? "success" : "info");
      } catch (error) {
        toast("确认失败", error.message, "error");
      }
    });
  } else if (action === "delete-step") {
    const card = target.closest(".step-card");
    if (!card) return;
    if (!window.confirm("删除这个步骤？截图文件会保留在本地，但不会出现在归档 JSON 中。")) return;
    await withBusy(async () => {
      try {
        const response = await request(`/api/drafts/${encodeURIComponent(draftId)}/steps/${encodeURIComponent(card.dataset.stepId)}`, { method: "DELETE" });
        state.draft = response.draft;
        await loadOverview();
        render();
        toast("步骤已删除", "其余步骤顺序已重排，请重新确认", "success");
      } catch (error) {
        toast("删除失败", error.message, "error");
      }
    });
  }
});

document.addEventListener("change", async (event) => {
  const input = event.target.closest('[data-action="replace-screenshot"]');
  if (!input || !input.files?.[0] || !state.draft) return;
  const file = input.files[0];
  if (file.size > 12 * 1024 * 1024) {
    toast("截图过大", "请选择不超过 12 MB 的 PNG、JPEG 或 GIF", "error");
    input.value = "";
    return;
  }
  await withBusy(async () => {
    const form = new FormData();
    form.append("screenshot", file);
    try {
      const response = await request(`/api/drafts/${encodeURIComponent(state.draft.id)}/steps/${encodeURIComponent(input.dataset.stepId)}/screenshot`, {
        method: "POST",
        body: form,
      });
      state.draft = response.draft;
      await loadOverview();
      render();
      toast("截图已替换", "已在新截图上重新应用敏感区域遮挡", "success");
    } catch (error) {
      input.value = "";
      toast("截图替换失败", error.message, "error");
    }
  });
});

document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && state.modal) {
    state.modal = null;
    render();
  }
});

async function reanalyze() {
  if (!state.recording) return;
  const hasDraft = state.draft && state.draft.status !== "archived";
  if (hasDraft && !window.confirm("重新识别会替换当前未归档草稿。已归档快照不会被修改，是否继续？")) return;
  await withBusy(async () => {
    try {
      const response = await request(`/api/recordings/${encodeURIComponent(state.recording.id)}/analyze`, { method: "POST" });
      state.draft = response.draft;
      state.recording = response.recording;
      state.validationOpen = false;
      await loadOverview();
      render();
      toast("本地识别完成", `生成 ${response.draft.steps.length} 个步骤，版本 v${response.draft.version}`, "success");
    } catch (error) {
      toast("识别失败", error.message, "error");
    }
  });
}

boot();

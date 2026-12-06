package httpapi

import (
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"rendercheck/internal/mockui"
	"rendercheck/internal/rendercheck"
)

type resultView struct {
	Result     rendercheck.Result
	Device     rendercheck.Device
	Component  rendercheck.Component
	Screenshot string
}

type dashboardData struct {
	State     rendercheck.State
	Anomalies []resultView
	Pending   []rendercheck.Run
	Snapshots []rendercheck.SnapshotSummary
}

var dashboardPage = template.Must(template.New("dashboard").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Render configuration check</title>
<style>
:root{--ink:#1d252b;--paper:#f6f2e9;--accent:#b2492c;--ok:#2d7a64;--line:#d4ccbf}
*{box-sizing:border-box}body{margin:0;background:var(--paper);color:var(--ink);font:15px/1.55 ui-sans-serif,system-ui,sans-serif}
.wrap{max-width:1180px;margin:auto;padding:36px 22px 70px}header{display:flex;justify-content:space-between;gap:18px;align-items:end;border-bottom:2px solid var(--ink);padding-bottom:18px}
h1{font-size:clamp(28px,5vw,58px);line-height:.95;margin:0;letter-spacing:-.04em}h2{font-size:20px;margin:34px 0 12px}.muted{color:#716a5f}
nav a{color:var(--accent);margin-left:14px}.stats{display:grid;grid-template-columns:repeat(4,1fr);gap:12px;margin:24px 0}
.stat{padding:16px;border:1px solid var(--line);background:#fffdf8}.stat b{display:block;font-size:28px}.devices{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:12px}
.device{padding:16px;border:1px solid var(--line);background:#fffdf8}.pill{font-size:11px;text-transform:uppercase;padding:2px 7px;border-radius:20px;color:white}.on{background:var(--ok)}.off{background:var(--accent)}
.issue{display:grid;grid-template-columns:220px 1fr;gap:18px;padding:16px;margin-bottom:12px;border:1px solid var(--line);background:#fffdf8}.issue img{width:100%;border:1px solid #bbb;background:#eee}
.diffs{width:100%;border-collapse:collapse}.diffs th,.diffs td{text-align:left;border-bottom:1px solid #e6dfd3;padding:6px 8px;font-size:13px}.diffs th{width:32%}
.run{padding:10px 14px;border-left:5px solid var(--accent);background:#fffdf8;margin:6px 0;display:flex;gap:18px;flex-wrap:wrap}.run b{font-family:ui-monospace,monospace}
.snapshots a{font-family:ui-monospace,monospace;color:var(--accent)}table{width:100%;border-collapse:collapse}td,th{padding:8px;border-bottom:1px solid var(--line);text-align:left;font-size:13px}
button{cursor:pointer;background:var(--ink);color:white;border:0;padding:7px 11px;border-radius:3px}details{margin-top:10px}code{font:12px ui-monospace,monospace}.empty{padding:16px;border:1px dashed var(--line)}
@media(max-width:700px){.stats{grid-template-columns:repeat(2,1fr)}.issue{grid-template-columns:1fr}header{display:block}nav{margin-top:16px}nav a{margin:0 14px 0 0}}
</style></head><body><main class="wrap">
<header><div><div class="muted">LOCAL RENDER MOCK · GO STANDARD LIBRARY</div><h1>Render check</h1></div>
<nav><a href="/mock/desktop">Desktop sample</a><a href="/mock/mobile">Mobile sample</a><a href="/api/v1/state">JSON state</a></nav></header>
<section class="stats">
<div class="stat"><b>{{len .State.Results}}</b>results</div>
<div class="stat"><b>{{len .Anomalies}}</b>anomalies</div>
<div class="stat"><b>{{len .Pending}}</b>pending merge</div>
<div class="stat"><b>{{len .Snapshots}}</b>JSON snapshots</div>
</section>
<h2>Devices</h2><section class="devices">{{range .State.Devices}}
<div class="device"><div class="muted">{{.Platform}}</div><b>{{.Name}}</b>
<div>{{.Config.Viewport.Width}}×{{.Config.Viewport.Height}} · {{.Config.Font.Family}} {{.Config.Font.Size}}px</div>
<div><span class="pill {{if .Online}}on{{else}}off{{end}}">{{if .Online}}online{{else}}offline{{end}}</span> <code>{{.ID}}</code></div>
<details><summary>features</summary><code>{{printf "%v" .Config.Features}}</code></details></div>{{end}}</section>
<h2>Rendering differences</h2>{{if .Anomalies}}{{range .Anomalies}}
<article class="issue"><a href="{{.Screenshot}}"><img src="{{.Screenshot}}" alt="issue screenshot"></a>
<div><strong>{{.Component.Name}}</strong> on {{.Device.Name}} · run {{.Result.RunNumber}} · {{.Result.Status}}
<table class="diffs"><tr><th>field</th><th>expected</th><th>actual</th></tr>{{range .Result.Differences}}
<tr><td>{{.Field}}</td><td>{{.Expected}}</td><td>{{.Actual}}</td></tr>{{end}}</table>
<div class="muted">caller: {{.Result.Caller}} · revision {{.Result.Revision}}</div>
{{if .Result.SnapshotIDs}}<div class="snapshots">snapshots: {{range .Result.SnapshotIDs}}<a href="/api/v1/snapshots/{{.}}">{{.}}</a> {{end}}</div>{{end}}
{{if .Result.Confirmed}}<div>人工确认: {{.Result.Confirmed.Decision}} by {{.Result.Confirmed.Caller}}</div>
{{else}}<button data-confirm="/api/v1/results/{{.Result.ID}}/confirm">人工确认</button>{{end}}
</div></article>{{end}}{{else}}<div class="empty">还没有异常结果。向一个离线设备提交 run 后，再调用 sync 即可产生快照。</div>{{end}}
<h2>Pending merge queue</h2>{{if .Pending}}{{range .Pending}}<div class="run"><b>#{{.Number}}</b><span>{{.ID}}</span><span>{{.DeviceID}}</span><span>{{.Status}}</span><span>caller: {{.Caller}}</span></div>{{end}}{{else}}<div class="empty">没有待合并运行。</div>{{end}}
<h2>Snapshot archive</h2>{{if .Snapshots}}<table><tr><th>snapshot</th><th>run</th><th>component</th><th>device</th><th>caller</th><th>image</th></tr>
{{range .Snapshots}}<tr><td><a href="/api/v1/snapshots/{{.ID}}">{{.ID}}</a></td><td>#{{.RunNumber}}</td><td>{{.ComponentID}}</td><td>{{.DeviceID}}</td><td>{{.Caller}}</td><td><a href="{{.IssueScreenshot}}">PNG</a></td></tr>{{end}}</table>
{{else}}<div class="empty">异常快照会以单个 JSON 文件保存在 data/snapshots。</div>{{end}}
</main><script>
document.querySelectorAll('[data-confirm]').forEach(function(button){
  button.addEventListener('click',async function(){
    if(!confirm('确认后该结果将锁定，后续新设备数据不会覆盖它。继续？'))return;
    button.disabled=true;
    const caller=prompt('确认人（caller）','dashboard-operator');
    if(!caller){button.disabled=false;return;}
    const response=await fetch(button.dataset.confirm,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({caller:caller,decision:'confirmed'})});
    if(response.ok){location.reload()}else{button.disabled=false;alert(await response.text());}
  });
});
</script></body></html>`))

func (s *Server) dashboard(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/" {
		http.NotFound(writer, request)
		return
	}
	state := s.engine.State()
	items, err := s.engine.Snapshots()
	if err != nil {
		s.writeError(writer, err)
		return
	}
	data := dashboardData{State: state, Snapshots: items}
	devices := map[string]rendercheck.Device{}
	for _, device := range state.Devices {
		devices[device.ID] = device
	}
	components := map[string]rendercheck.Component{}
	for _, component := range state.Components {
		components[component.ID] = component
	}
	for _, result := range state.Results {
		if result.Status == rendercheck.ResultAnomaly {
			data.Anomalies = append(data.Anomalies, resultView{
				Result:     result,
				Device:     devices[result.DeviceID],
				Component:  components[result.ComponentID],
				Screenshot: mockui.ScreenshotURL(result.DeviceID, result.ComponentID),
			})
		}
	}
	for _, run := range state.Runs {
		if run.Status == rendercheck.RunPendingMerge {
			data.Pending = append(data.Pending, run)
		}
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := dashboardPage.Execute(writer, data); err != nil {
		s.logger.Printf("render dashboard: %v", err)
	}
}

func (s *Server) mockIndex(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(writer, `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>Local render mock</title>
<body style="font:16px/1.6 system-ui;background:#f6f2e9;color:#1d252b;max-width:780px;margin:50px auto;padding:0 24px">
<h1>Local render mock</h1><p>桌面与移动端样本，配置与快照中的截图均来自这里。</p>
<p><a href="/mock/desktop">Desktop Chrome · 1440×900</a></p><p><a href="/mock/mobile">Mobile Safari · 390×844</a></p>
<p><a href="/">Dashboard</a> · <a href="/api/v1/state">API state</a></p></body></html>`)
}

func (s *Server) mockDevice(writer http.ResponseWriter, request *http.Request) {
	state := s.engine.State()
	platform := "desktop"
	if request.URL.Path == "/mock/mobile" {
		platform = "mobile"
	}
	device := rendercheck.Device{}
	found := false
	if id := request.URL.Query().Get("device"); id != "" {
		for _, candidate := range state.Devices {
			if candidate.ID == id {
				device, found = candidate, true
				break
			}
		}
	}
	if !found {
		for _, candidate := range state.Devices {
			if candidate.Platform == platform {
				device, found = candidate, true
				break
			}
		}
	}
	if !found {
		http.NotFound(writer, request)
		return
	}
	page, err := mockui.DevicePage(device, request.URL.Query().Get("component"), request.URL.Query().Get("run"))
	if err != nil {
		s.writeError(writer, err)
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(page)
}

func (s *Server) screenshot(writer http.ResponseWriter, request *http.Request) {
	state := s.engine.State()
	deviceID := request.PathValue("device")
	componentID := strings.TrimSuffix(request.PathValue("component"), ".png")
	for _, device := range state.Devices {
		if device.ID == deviceID {
			for _, component := range state.Components {
				if component.ID == componentID {
					raw, err := mockui.ScreenshotPNG(device, component.ID)
					if err != nil {
						s.writeError(writer, err)
						return
					}
					writer.Header().Set("Content-Type", "image/png")
					writer.Header().Set("Cache-Control", "public, max-age=3600")
					writer.WriteHeader(http.StatusOK)
					_, _ = writer.Write(raw)
					return
				}
			}
		}
	}
	http.NotFound(writer, request)
}

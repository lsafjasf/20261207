package mockui

import (
	"fmt"
	"html/template"
	"net/url"

	"rendercheck/internal/rendercheck"
)

var devicePage = template.Must(template.New("device").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Device.Name}} · Local render mock</title>
<style>
:root { color-scheme: light; }
body { margin: 0; background: #e9e6de; color: #1d252b; font-family: {{.Device.Config.Font.Family}}, sans-serif; }
.shell { max-width: 1120px; margin: 0 auto; padding: 32px 20px 56px; }
.meta { display: flex; gap: 16px; flex-wrap: wrap; margin-bottom: 18px; font-size: 14px; }
.meta a { color: #9b3f25; }
.stage { width: min({{.StageWidth}}px, 94vw); margin: 0 auto; background: #f7f5f0; border: 10px solid #1d252b; border-radius: {{.Radius}}; box-shadow: 0 24px 70px #1d252b33; overflow: hidden; }
.top { padding: 26px 24px; background: #192026; color: #f7f5f0; }
.top b { font-size: {{.Device.Config.Font.Size}}px; }
.hero { margin: 18px; padding: 32px; border-radius: 8px; background: #e85e3a; color: white; font-size: max(15px, {{.Device.Config.Font.Size}}px); }
.hero.off { background: #b8afa2; text-decoration: line-through; opacity: .8; }
.grid { margin: 18px; display: grid; gap: 10px; grid-template-columns: repeat({{.Columns}}, 1fr); }
.card { min-height: 118px; padding: 14px; border-radius: 7px; background: #dfe8e2; border: 1px solid #2e7d6c; }
.grid .card:last-child { display: {{if .Dense}}block{{else}}none{{end}}; }
.footer { margin: 18px; padding: 18px; border-radius: 7px; background: #444860; color: #f7f5f0; }
.issue { outline: 5px solid #be1e2d; outline-offset: 4px; }
.footer a { color: #f3c9bd; display: {{if .Legal}}inline{{else}}none{{end}}; }
.config { width: min({{.StageWidth}}px, 94vw); margin: 24px auto 0; padding: 18px; border: 1px solid #c7c0b2; background: #faf8f3; font: 13px/1.5 ui-monospace, monospace; white-space: pre-wrap; }
.note { width: min({{.StageWidth}}px, 94vw); margin: 12px auto 0; font-size: 14px; color: #5c564c; }
</style>
</head>
<body><main class="shell">
<div class="meta">
<span>{{.Device.Name}} · {{.Device.Config.Viewport.Width}}×{{.Device.Config.Viewport.Height}} @{{.Device.Config.Viewport.DevicePixelRatio}}x</span>
<a href="/mock/desktop">Desktop sample</a><a href="/mock/mobile">Mobile sample</a><a href="/">Dashboard</a>
</div>
<section class="stage">
<div class="top"><b>{{.Device.Name}}</b><div>Local rendering sample</div></div>
<div class="hero {{if not .Promo}}off{{end}} {{if eq .Component "hero-banner"}}issue{{end}}">Seasonal launch hero</div>
<div class="grid {{if eq .Component "product-grid"}}issue{{end}}">
<div class="card">Product A</div><div class="card">Product B</div>
<div class="card">Product C</div><div class="card">Product D</div>
<div class="card">Product E</div><div class="card">Product F</div>
</div>
<div class="footer {{if eq .Component "footer"}}issue{{end}}">Footer · <a href="#">Legal</a></div>
</section>
<div class="config">viewport={{.Device.Config.Viewport.Width}}x{{.Device.Config.Viewport.Height}} dpr={{.Device.Config.Viewport.DevicePixelRatio}}
font={{.Device.Config.Font.Family}} {{.Device.Config.Font.Size}}px/{{.Device.Config.Font.LineHeight}}px
features={{.FeaturesJSON}}</div>
<p class="note">Mock source: {{.Device.ID}} · run {{.Run}} · screenshot for <code>{{.Component}}</code></p>
</main></body></html>`))

type devicePageData struct {
	Device       rendercheck.Device
	Component    string
	Run          string
	StageWidth   int
	Radius       string
	Columns      int
	Promo        bool
	Dense        bool
	Legal        bool
	FeaturesJSON string
}

func DevicePage(device rendercheck.Device, component, run string) ([]byte, error) {
	if component == "" {
		component = "hero-banner"
	}
	if run == "" {
		run = "sample"
	}
	stageWidth := device.Config.Viewport.Width
	if stageWidth > 960 || stageWidth <= 0 {
		stageWidth = 960
	}
	columns := 3
	radius := "18px"
	if device.Platform == "mobile" {
		columns = 2
		radius = "32px"
	}
	var output []byte
	buffer := &bytesBuffer{}
	if err := devicePage.Execute(buffer, devicePageData{
		Device:       device,
		Component:    component,
		Run:          run,
		StageWidth:   stageWidth,
		Radius:       radius,
		Columns:      columns,
		Promo:        device.Config.Features["promo_banner"],
		Dense:        device.Config.Features["dense_grid"],
		Legal:        device.Config.Features["legal_links"],
		FeaturesJSON: fmt.Sprintf("%v", device.Config.Features),
	}); err != nil {
		return nil, err
	}
	output = buffer.Bytes()
	return output, nil
}

func ScreenshotURL(deviceID, componentID string) string {
	values := url.Values{}
	values.Set("sample", "1")
	return fmt.Sprintf("/mock/screenshots/%s/%s.png?%s",
		url.PathEscape(deviceID), url.PathEscape(componentID), values.Encode())
}

type bytesBuffer struct {
	data []byte
}

func (b *bytesBuffer) Write(value []byte) (int, error) {
	b.data = append(b.data, value...)
	return len(value), nil
}

func (b *bytesBuffer) Bytes() []byte { return b.data }

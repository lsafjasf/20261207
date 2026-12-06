package main

import (
	"fmt"
	"strings"
	"time"
)

const (
	sceneDashboard = "dashboard"
	sceneApprovals = "approvals"
	scenePayment   = "payment-form"
	sceneConfirm   = "confirm-dialog"
	sceneSuccess   = "success"
	sceneProfile   = "profile"
	sceneSecurity  = "security"
	scenePhoneForm = "phone-form"
	sceneVerify    = "verify-code"
)

func mockRecordings() []*Recording {
	captured := time.Now().UTC().Add(-3 * time.Hour).Format(time.RFC3339)
	older := time.Now().UTC().Add(-26 * time.Hour).Format(time.RFC3339)

	payloadFrames := []Frame{
		mockFrame("f-01", 0, sceneDashboard, "工作台", 0, 0),
		mockFrame("f-02", 800, sceneDashboard, "工作台", 0, 0),
		mockFrame("f-03", 1000, sceneApprovals, "待我审批", 0, 0),
		mockFrame("f-04", 1700, sceneApprovals, "待我审批", 0, 0),
		mockFrame("f-05", 1850, sceneApprovals, "待我审批", 36, 28),
		mockFrame("f-06", 2000, scenePayment, "供应商付款审批", 0, 0),
		mockFrame("f-07", 2700, scenePayment, "供应商付款审批", 0, 0),
		mockFrame("f-08", 2900, scenePayment, "供应商付款审批", 0, 0),
		mockFrame("f-09", 3100, sceneConfirm, "确认提交审批", 0, 0),
		mockFrame("f-10", 3700, sceneConfirm, "确认提交审批", 0, 0),
		mockFrame("f-11", 3900, sceneConfirm, "确认提交审批", -52, 46),
		mockFrame("f-12", 4300, sceneConfirm, "确认提交审批", -52, 46),
		mockFrame("f-13", 5000, sceneSuccess, "提交成功", 0, 0),
		mockFrame("f-14", 5900, sceneSuccess, "提交成功", 0, 0),
	}
	payloadPointer := []PointerEvent{
		{TimestampMS: 620, X: 240, Y: 310, Kind: "move", WindowID: "win-approval"},
		{TimestampMS: 1560, X: 760, Y: 128, Kind: "move", WindowID: "win-approval"},
		{TimestampMS: 1694, X: 810, Y: 87, Kind: "click", WindowID: "win-approval", TargetLabel: "新建审批"},
		{TimestampMS: 2650, X: 686, Y: 238, Kind: "move", WindowID: "win-payment"},
		{TimestampMS: 2894, X: 801, Y: 533, Kind: "click", WindowID: "win-payment", TargetLabel: "提交"},
		{TimestampMS: 3660, X: 618, Y: 416, Kind: "move", WindowID: "win-confirm"},
		{TimestampMS: 3694, X: 625, Y: 421, Kind: "click", WindowID: "win-confirm", TargetLabel: "确认提交"},
		{TimestampMS: 4288, X: 625, Y: 421, Kind: "click", WindowID: "win-confirm", TargetLabel: "确认提交"},
		{TimestampMS: 5680, X: 478, Y: 342, Kind: "move", WindowID: "win-success"},
	}

	profileFrames := []Frame{
		mockFrame("p-01", 0, sceneProfile, "账号资料", 0, 0),
		mockFrame("p-02", 900, sceneSecurity, "账号安全", 0, 0),
		mockFrame("p-03", 1600, sceneSecurity, "账号安全", 0, 0),
		mockFrame("p-04", 2100, scenePhoneForm, "修改绑定手机号", 0, 0),
		mockFrame("p-05", 2700, scenePhoneForm, "修改绑定手机号", 0, 0),
		mockFrame("p-06", 3100, sceneVerify, "验证新手机号", 0, 0),
		mockFrame("p-07", 3600, sceneVerify, "验证新手机号", 0, 0),
		mockFrame("p-08", 4300, sceneSuccess, "资料已更新", 0, 0),
		mockFrame("p-09", 5000, sceneSuccess, "资料已更新", 0, 0),
	}
	profilePointer := []PointerEvent{
		{TimestampMS: 1490, X: 719, Y: 184, Kind: "move", WindowID: "win-profile"},
		{TimestampMS: 1594, X: 726, Y: 192, Kind: "click", WindowID: "win-profile", TargetLabel: "修改手机号"},
		{TimestampMS: 2688, X: 803, Y: 346, Kind: "click", WindowID: "win-phone", TargetLabel: "获取验证码"},
		{TimestampMS: 3594, X: 760, Y: 428, Kind: "click", WindowID: "win-verify", TargetLabel: "保存修改"},
	}

	return []*Recording{
		{
			ID:          "rec-payment",
			Name:        "供应商付款审批录屏",
			Description: "从工作台进入待审批列表，填写付款信息并确认提交。包含一次窗口移动和重复点击。",
			Source:      "本地 mock 录屏 / 1440p / 6.0s",
			CapturedAt:  captured,
			DurationMS:  6000,
			WindowTitle: "企业审批中心 — 待我审批",
			Frames:      payloadFrames,
			Pointer:     payloadPointer,
		},
		{
			ID:          "rec-profile",
			Name:        "账号手机号变更录屏",
			Description: "进入账号安全页，修改绑定手机号并完成验证。手机号与邮箱区域自动遮挡。",
			Source:      "本地 mock 录屏 / 1080p / 5.2s",
			CapturedAt:  older,
			DurationMS:  5200,
			WindowTitle: "账号中心 — 安全设置",
			Frames:      profileFrames,
			Pointer:     profilePointer,
		},
	}
}

func mockFrame(id string, at int64, scene, heading string, offsetX, offsetY int) Frame {
	f := Frame{
		ID:          id,
		TimestampMS: at,
		WindowID:    "win-" + strings.ReplaceAll(scene, "_", "-"),
		WindowX:     offsetX,
		WindowY:     offsetY,
		Width:       960,
		Height:      600,
		SceneKey:    scene,
		Heading:     heading,
	}
	switch scene {
	case sceneDashboard:
		f.Lines = []string{"待办审批 8", "本周已完成 32", "平均处理时长 1.8 小时"}
		f.OCRText = "工作台；待办审批 8；本周已完成 32；平均处理时长 1.8 小时"
		f.ActionTitle = "打开工作台"
		f.ActionDetail = "录屏开始，停留在企业审批中心工作台。"
	case sceneApprovals:
		f.Lines = []string{"待我审批  ·  8 条", "PO-20261207-041  上海青禾供应链", "PO-20261207-039  杭州云栖办公", "PO-20261207-035  苏州拓维设备"}
		f.OCRText = "待我审批；待我审批 8 条；PO-20261207-041 上海青禾供应链；新建审批"
		f.ActionTitle = "进入“待我审批”列表"
		f.ActionDetail = "工作台切换至待我审批列表，列表中包含三笔待处理采购单。"
		f.Hotspot = &Region{X: 758, Y: 62, W: 132, H: 48, Label: "新建审批"}
	case scenePayment:
		f.Lines = []string{"供应商  上海青禾供应链有限公司", "付款金额  ¥ 48,600.00", "收款账号  6222 0100 7788 9012", "联系邮箱  finance@qinghe.local", "事由  12 月办公耗材采购"}
		f.OCRText = "供应商付款审批；供应商 上海青禾供应链有限公司；付款金额 48600；收款账号 6222 0100 7788 9012；联系邮箱 finance@qinghe.local；提交"
		f.ActionTitle = "填写供应商付款信息"
		f.ActionDetail = "核对供应商、金额和事由；收款账号与联系邮箱属于敏感字段。"
		f.Hotspot = &Region{X: 754, Y: 506, W: 132, H: 52, Label: "提交"}
		f.SensitiveRegions = []Region{
			{X: 546, Y: 252, W: 280, H: 38, Label: "收款账号", Sensitive: true},
			{X: 546, Y: 313, W: 280, H: 38, Label: "联系邮箱", Sensitive: true},
		}
	case sceneConfirm:
		f.Lines = []string{"提交后将进入财务复核", "付款金额  ¥ 48,600.00", "审批流  直属主管 → 财务复核"}
		f.OCRText = "确认提交审批；提交后将进入财务复核；付款金额 48600；审批流 直属主管 财务复核；取消；确认提交"
		f.ActionTitle = "确认提交"
		f.ActionDetail = "确认付款金额和审批流。录屏中因界面延迟重复点击了一次，需合并为单个步骤。"
		f.Hotspot = &Region{X: 571, Y: 393, W: 133, H: 52, Label: "确认提交"}
		f.SensitiveRegions = []Region{
			{X: 371, Y: 280, W: 260, H: 34, Label: "付款金额", Sensitive: false},
		}
	case sceneSuccess:
		f.Lines = []string{"审批单已进入财务复核队列", "单号 PO-20261207-041"}
		f.OCRText = "提交成功；审批单已进入财务复核队列；单号 PO-20261207-041"
		f.ActionTitle = "提交成功"
		f.ActionDetail = "页面出现成功提示，审批单已进入财务复核队列。"
	case sceneProfile:
		f.Lines = []string{"头像  林晓", "昵称  lin.xiao", "手机号  138****6621", "邮箱  l.xiao@example.local"}
		f.OCRText = "账号资料；昵称 lin.xiao；手机号 138****6621；邮箱 l.xiao@example.local"
		f.ActionTitle = "查看账号资料"
		f.ActionDetail = "进入账号资料页，敏感信息应在截图遮挡后展示。"
		f.SensitiveRegions = []Region{
			{X: 493, Y: 242, W: 238, H: 36, Label: "手机号", Sensitive: true},
			{X: 493, Y: 292, W: 238, H: 36, Label: "邮箱", Sensitive: true},
		}
	case sceneSecurity:
		f.Lines = []string{"登录保护  已开启", "绑定手机  138****6621", "修改手机号需短信验证"}
		f.OCRText = "账号安全；绑定手机 138****6621；修改手机号；修改手机号需短信验证"
		f.ActionTitle = "打开账号安全设置"
		f.ActionDetail = "查看登录保护和已绑定手机号。"
		f.Hotspot = &Region{X: 694, Y: 166, W: 122, H: 48, Label: "修改手机号"}
	case scenePhoneForm:
		f.Lines = []string{"原手机号  138****6621", "新手机号  +86 139 0000 7728", "验证码  _____"}
		f.OCRText = "修改绑定手机号；原手机号 138****6621；新手机号 +86 139 0000 7728；验证码；获取验证码"
		f.ActionTitle = "填写新手机号"
		f.ActionDetail = "输入新手机号并请求短信验证码。"
		f.Hotspot = &Region{X: 764, Y: 320, W: 118, H: 50, Label: "获取验证码"}
		f.SensitiveRegions = []Region{
			{X: 468, Y: 202, W: 300, H: 36, Label: "原手机号", Sensitive: true},
			{X: 468, Y: 263, W: 300, H: 36, Label: "新手机号", Sensitive: true},
		}
	case sceneVerify:
		f.Lines = []string{"验证码已发送至 +86 139 **** 7728", "请输入 6 位验证码", "验证码  8 4 2 1 0 6"}
		f.OCRText = "验证新手机号；验证码已发送至 139****7728；验证码 842106；保存修改"
		f.ActionTitle = "完成短信验证"
		f.ActionDetail = "输入短信验证码并保存新手机号。"
		f.Hotspot = &Region{X: 702, Y: 404, W: 118, H: 48, Label: "保存修改"}
		f.SensitiveRegions = []Region{
			{X: 365, Y: 196, W: 322, H: 36, Label: "手机号", Sensitive: true},
		}
	}
	return f
}

func mockRecognize(frame Frame) string {
	if frame.OCRText != "" {
		return frame.OCRText
	}
	return fmt.Sprintf("%s；%s", frame.Heading, strings.Join(frame.Lines, "；"))
}

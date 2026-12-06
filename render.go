package main

import (
	"fmt"
	"html"
	"strings"
)

func renderScreenshotSVG(frame Frame, masks []Region) []byte {
	if frame.Width <= 0 {
		frame.Width = 960
	}
	if frame.Height <= 0 {
		frame.Height = 600
	}
	var body strings.Builder
	switch frame.SceneKey {
	case sceneDashboard:
		body.WriteString(dashboardSVG(frame))
	case sceneApprovals:
		body.WriteString(approvalsSVG(frame))
	case scenePayment:
		body.WriteString(paymentSVG(frame))
	case sceneConfirm:
		body.WriteString(confirmSVG(frame))
	case sceneSuccess:
		body.WriteString(successSVG(frame))
	case sceneProfile:
		body.WriteString(profileSVG(frame))
	case sceneSecurity:
		body.WriteString(securitySVG(frame))
	case scenePhoneForm:
		body.WriteString(phoneFormSVG(frame))
	case sceneVerify:
		body.WriteString(verifySVG(frame))
	default:
		body.WriteString(fallbackSVG(frame))
	}

	if frame.Hotspot != nil {
		body.WriteString(targetSVG(*frame.Hotspot))
	}
	for _, mask := range masks {
		body.WriteString(maskSVG(mask))
	}

	s := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img">
<defs>
  <linearGradient id="soft" x1="0" y1="0" x2="1" y2="1"><stop stop-color="#f8fafc"/><stop offset="1" stop-color="#eef2f7"/></linearGradient>
  <pattern id="hatch" width="12" height="12" patternUnits="userSpaceOnUse" patternTransform="rotate(35)"><rect width="12" height="12" fill="#111827"/><rect width="5" height="12" fill="#263244"/></pattern>
  <filter id="shadow"><feDropShadow dx="0" dy="8" stdDeviation="12" flood-color="#0f172a" flood-opacity=".16"/></filter>
</defs>
<rect width="100%%" height="100%%" fill="url(#soft)"/>
<rect width="100%%" height="52" fill="#0f172a"/>
<circle cx="22" cy="26" r="6" fill="#fb7185"/><circle cx="42" cy="26" r="6" fill="#fbbf24"/><circle cx="62" cy="26" r="6" fill="#34d399"/>
<text x="86" y="31" fill="#94a3b8" font-family="Inter,Arial,sans-serif" font-size="13" font-weight="600">审批中心 · 本地演示</text>
<text x="936" y="31" text-anchor="end" fill="#64748b" font-family="Inter,Arial,sans-serif" font-size="12">LOCAL MOCK</text>
%s
</svg>`, frame.Width, frame.Height, frame.Width, frame.Height, body.String())
	return []byte(s)
}

func dashboardSVG(frame Frame) string {
	return sidebarSVG() + `
<text x="232" y="112" fill="#0f172a" font-family="Arial,sans-serif" font-size="32" font-weight="700">早上好，林晓</text>
<text x="232" y="145" fill="#64748b" font-family="Arial,sans-serif" font-size="15">这是今天的审批工作概览</text>
` + metricCard(228, 184, "待办审批", "8", "#fff7ed", "#f97316") +
		metricCard(433, 184, "本周已完成", "32", "#ecfdf5", "#10b981") +
		metricCard(638, 184, "平均时长", "1.8h", "#eff6ff", "#3b82f6") + `
<rect x="228" y="310" width="694" height="216" rx="16" fill="#ffffff"/>
<text x="252" y="343" fill="#0f172a" font-family="Arial,sans-serif" font-size="16" font-weight="700">最近审批动态</text>
<line x1="252" y1="374" x2="898" y2="374" stroke="#e2e8f0"/>
<circle cx="272" cy="405" r="7" fill="#f97316"/><text x="294" y="411" fill="#334155" font-family="Arial,sans-serif" font-size="14">PO-20261207-041 等待你的审批</text><text x="876" y="411" text-anchor="end" fill="#94a3b8" font-family="Arial,sans-serif" font-size="12">2 分钟前</text>
<circle cx="272" cy="451" r="7" fill="#10b981"/><text x="294" y="457" fill="#334155" font-family="Arial,sans-serif" font-size="14">PO-20261207-039 已完成财务复核</text><text x="876" y="457" text-anchor="end" fill="#94a3b8" font-family="Arial,sans-serif" font-size="12">28 分钟前</text>
<circle cx="272" cy="497" r="7" fill="#3b82f6"/><text x="294" y="503" fill="#334155" font-family="Arial,sans-serif" font-size="14">新增 3 条采购申请</text><text x="876" y="503" text-anchor="end" fill="#94a3b8" font-family="Arial,sans-serif" font-size="12">1 小时前</text>`
}

func sidebarSVG() string {
	return `<rect x="0" y="52" width="196" height="548" fill="#111c2e"/>
<text x="28" y="96" fill="#f8fafc" font-family="Arial,sans-serif" font-size="16" font-weight="700">企业审批中心</text>
<rect x="16" y="124" width="164" height="46" rx="9" fill="#1f2e45"/>
<text x="38" y="152" fill="#dbeafe" font-family="Arial,sans-serif" font-size="14">我的工作台</text>
<text x="38" y="204" fill="#94a3b8" font-family="Arial,sans-serif" font-size="14">待我审批</text>
<text x="38" y="248" fill="#94a3b8" font-family="Arial,sans-serif" font-size="14">我发起的</text>
<text x="38" y="292" fill="#94a3b8" font-family="Arial,sans-serif" font-size="14">已处理</text>`
}

func metricCard(x, y int, label, value, bg, accent string) string {
	return fmt.Sprintf(`<rect x="%d" y="%d" width="190" height="96" rx="14" fill="%s"/>
<rect x="%d" y="%d" width="5" height="70" rx="3" fill="%s"/>
<text x="%d" y="%d" fill="#64748b" font-family="Arial,sans-serif" font-size="13">%s</text>
<text x="%d" y="%d" fill="#0f172a" font-family="Arial,sans-serif" font-size="29" font-weight="700">%s</text>`,
		x, y, bg, x+13, y+13, accent, x+14, y+42, html.EscapeString(label), x+14, y+78, html.EscapeString(value))
}

func approvalsSVG(frame Frame) string {
	return sidebarSVG() + `
<text x="232" y="112" fill="#0f172a" font-family="Arial,sans-serif" font-size="30" font-weight="700">待我审批</text>
<text x="232" y="141" fill="#64748b" font-family="Arial,sans-serif" font-size="14">共 8 条待处理申请 · 按提交时间排序</text>
<rect x="758" y="62" width="132" height="48" rx="10" fill="#2563eb"/>
<text x="824" y="92" text-anchor="middle" fill="#ffffff" font-family="Arial,sans-serif" font-size="14" font-weight="700">+ 新建审批</text>
<rect x="228" y="174" width="686" height="352" rx="14" fill="#ffffff"/>
<rect x="228" y="174" width="686" height="48" rx="14" fill="#f1f5f9"/>
<text x="254" y="204" fill="#475569" font-family="Arial,sans-serif" font-size="12" font-weight="700">申请单号 / 供应商</text>
<text x="602" y="204" fill="#475569" font-family="Arial,sans-serif" font-size="12" font-weight="700">金额</text>
<text x="786" y="204" fill="#475569" font-family="Arial,sans-serif" font-size="12" font-weight="700">状态</text>` +
		approvalRow(238, "PO-20261207-041", "上海青禾供应链", "¥ 48,600", "待审批", "#fff7ed", "#f97316") +
		approvalRow(318, "PO-20261207-039", "杭州云栖办公", "¥ 12,380", "财务复核", "#eff6ff", "#3b82f6") +
		approvalRow(398, "PO-20261207-035", "苏州拓维设备", "¥ 76,200", "待审批", "#fff7ed", "#f97316")
}

func approvalRow(y int, order, vendor, amount, status, bg, accent string) string {
	return fmt.Sprintf(`<line x1="244" y1="%d" x2="898" y2="%d" stroke="#eef2f7"/>
<text x="254" y="%d" fill="#334155" font-family="Arial,sans-serif" font-size="13" font-weight="700">%s</text>
<text x="254" y="%d" fill="#64748b" font-family="Arial,sans-serif" font-size="12">%s</text>
<text x="602" y="%d" fill="#0f172a" font-family="Arial,sans-serif" font-size="14">%s</text>
<rect x="774" y="%d" width="72" height="26" rx="13" fill="%s"/>
<text x="810" y="%d" text-anchor="middle" fill="%s" font-family="Arial,sans-serif" font-size="11" font-weight="700">%s</text>`,
		y-14, y-14, y+12, html.EscapeString(order), y+34, html.EscapeString(vendor),
		y+16, html.EscapeString(amount), y, bg, y+18, accent, html.EscapeString(status))
}

func paymentSVG(frame Frame) string {
	return `<rect x="0" y="52" width="960" height="548" fill="#f7f9fc"/>
<text x="46" y="102" fill="#64748b" font-family="Arial,sans-serif" font-size="13">待我审批  /  新建付款审批</text>
<text x="46" y="150" fill="#0f172a" font-family="Arial,sans-serif" font-size="28" font-weight="700">供应商付款审批</text>
<text x="46" y="177" fill="#64748b" font-family="Arial,sans-serif" font-size="13">请核对付款对象与金额，提交后进入财务复核</text>
<rect x="46" y="202" width="868" height="368" rx="16" fill="#ffffff" filter="url(#shadow)"/>
<text x="76" y="238" fill="#0f172a" font-family="Arial,sans-serif" font-size="16" font-weight="700">付款信息</text>
<line x1="76" y1="255" x2="884" y2="255" stroke="#e2e8f0"/>
<text x="76" y="282" fill="#64748b" font-family="Arial,sans-serif" font-size="12">供应商</text><rect x="210" y="260" width="634" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/><text x="228" y="285" fill="#334155" font-family="Arial,sans-serif" font-size="14">上海青禾供应链有限公司</text>
<text x="76" y="334" fill="#64748b" font-family="Arial,sans-serif" font-size="12">付款金额</text><rect x="210" y="312" width="634" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/><text x="228" y="337" fill="#0f172a" font-family="Arial,sans-serif" font-size="14" font-weight="700">¥ 48,600.00</text>
<text x="76" y="386" fill="#64748b" font-family="Arial,sans-serif" font-size="12">收款账号</text><rect x="210" y="364" width="634" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/>
<text x="76" y="438" fill="#64748b" font-family="Arial,sans-serif" font-size="12">联系邮箱</text><rect x="210" y="416" width="634" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/>
<text x="76" y="490" fill="#64748b" font-family="Arial,sans-serif" font-size="12">付款事由</text><rect x="210" y="468" width="634" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/><text x="228" y="493" fill="#334155" font-family="Arial,sans-serif" font-size="14">12 月办公耗材采购</text>
<rect x="628" y="526" width="112" height="38" rx="9" fill="#f1f5f9"/><text x="684" y="550" text-anchor="middle" fill="#475569" font-family="Arial,sans-serif" font-size="13">取消</text>
<rect x="754" y="526" width="132" height="38" rx="9" fill="#2563eb"/><text x="820" y="550" text-anchor="middle" fill="#ffffff" font-family="Arial,sans-serif" font-size="13" font-weight="700">提交审批</text>`
}

func confirmSVG(frame Frame) string {
	return `<rect x="0" y="52" width="960" height="548" fill="#0f172a" opacity=".56"/>
<rect x="238" y="128" width="484" height="344" rx="18" fill="#ffffff" filter="url(#shadow)"/>
<circle cx="480" cy="183" r="28" fill="#fff7ed"/><text x="480" y="193" text-anchor="middle" fill="#f97316" font-family="Arial,sans-serif" font-size="28" font-weight="700">!</text>
<text x="480" y="242" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="22" font-weight="700">确认提交审批？</text>
<text x="480" y="272" text-anchor="middle" fill="#64748b" font-family="Arial,sans-serif" font-size="13">提交后将进入财务复核，当前审批不可撤回</text>
<rect x="286" y="298" width="388" height="76" rx="10" fill="#f8fafc" stroke="#e2e8f0"/>
<text x="306" y="326" fill="#64748b" font-family="Arial,sans-serif" font-size="12">付款金额</text><text x="654" y="326" text-anchor="end" fill="#0f172a" font-family="Arial,sans-serif" font-size="14" font-weight="700">¥ 48,600.00</text>
<text x="306" y="356" fill="#64748b" font-family="Arial,sans-serif" font-size="12">审批流</text><text x="654" y="356" text-anchor="end" fill="#334155" font-family="Arial,sans-serif" font-size="13">直属主管 → 财务复核</text>
<rect x="446" y="393" width="118" height="52" rx="9" fill="#f1f5f9"/><text x="505" y="425" text-anchor="middle" fill="#475569" font-family="Arial,sans-serif" font-size="13">取消</text>
<rect x="572" y="393" width="132" height="52" rx="9" fill="#2563eb"/><text x="638" y="425" text-anchor="middle" fill="#ffffff" font-family="Arial,sans-serif" font-size="13" font-weight="700">确认提交</text>`
}

func successSVG(frame Frame) string {
	return `<rect x="0" y="52" width="960" height="548" fill="url(#soft)"/>
<circle cx="480" cy="238" r="54" fill="#dcfce7"/>
<circle cx="480" cy="238" r="38" fill="#10b981"/>
<path d="M461 238 l13 13 l26 -28" fill="none" stroke="#ffffff" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"/>
<text x="480" y="329" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="28" font-weight="700">提交成功</text>
<text x="480" y="361" text-anchor="middle" fill="#64748b" font-family="Arial,sans-serif" font-size="14">审批单已进入财务复核队列</text>
<rect x="344" y="396" width="272" height="44" rx="10" fill="#ffffff" stroke="#e2e8f0"/><text x="480" y="424" text-anchor="middle" fill="#475569" font-family="Arial,sans-serif" font-size="13">单号 PO-20261207-041</text>`
}

func profileSVG(frame Frame) string {
	return `<text x="58" y="112" fill="#0f172a" font-family="Arial,sans-serif" font-size="30" font-weight="700">账号资料</text>
<text x="58" y="142" fill="#64748b" font-family="Arial,sans-serif" font-size="14">管理公开资料与账号安全信息</text>
<rect x="58" y="174" width="844" height="370" rx="16" fill="#ffffff" filter="url(#shadow)"/>
<circle cx="116" cy="232" r="34" fill="#dbeafe"/><text x="116" y="240" text-anchor="middle" fill="#2563eb" font-family="Arial,sans-serif" font-size="20" font-weight="700">林</text>
<text x="166" y="228" fill="#0f172a" font-family="Arial,sans-serif" font-size="18" font-weight="700">林晓</text><text x="166" y="250" fill="#64748b" font-family="Arial,sans-serif" font-size="13">lin.xiao@example.local</text>
<line x1="82" y1="288" x2="878" y2="288" stroke="#e2e8f0"/>
<text x="82" y="329" fill="#64748b" font-family="Arial,sans-serif" font-size="13">昵称</text><rect x="343" y="304" width="470" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/><text x="361" y="329" fill="#334155" font-family="Arial,sans-serif" font-size="14">lin.xiao</text>
<text x="82" y="379" fill="#64748b" font-family="Arial,sans-serif" font-size="13">手机号</text><rect x="343" y="354" width="470" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/>
<text x="82" y="429" fill="#64748b" font-family="Arial,sans-serif" font-size="13">邮箱</text><rect x="343" y="404" width="470" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/>
<rect x="663" y="470" width="130" height="42" rx="9" fill="#2563eb"/><text x="728" y="497" text-anchor="middle" fill="#ffffff" font-family="Arial,sans-serif" font-size="13" font-weight="700">账号安全设置</text>`
}

func securitySVG(frame Frame) string {
	return `<text x="58" y="112" fill="#0f172a" font-family="Arial,sans-serif" font-size="30" font-weight="700">账号安全</text>
<text x="58" y="142" fill="#64748b" font-family="Arial,sans-serif" font-size="14">保护登录方式与联系方式</text>
<rect x="58" y="174" width="844" height="236" rx="16" fill="#ffffff" filter="url(#shadow)"/>
<circle cx="106" cy="218" r="18" fill="#dcfce7"/><text x="106" y="224" text-anchor="middle" fill="#10b981" font-family="Arial,sans-serif" font-size="18">✓</text>
<text x="140" y="216" fill="#0f172a" font-family="Arial,sans-serif" font-size="16" font-weight="700">登录保护</text><text x="140" y="239" fill="#64748b" font-family="Arial,sans-serif" font-size="12">短信验证已开启</text>
<line x1="82" y1="270" x2="878" y2="270" stroke="#e2e8f0"/>
<text x="82" y="312" fill="#0f172a" font-family="Arial,sans-serif" font-size="16" font-weight="700">绑定手机</text><text x="82" y="337" fill="#64748b" font-family="Arial,sans-serif" font-size="12">用于接收审批与安全验证</text><text x="560" y="326" fill="#334155" font-family="Arial,sans-serif" font-size="14">138****6621</text>
<rect x="694" y="166" width="122" height="48" rx="9" fill="#eff6ff"/><text x="755" y="195" text-anchor="middle" fill="#2563eb" font-family="Arial,sans-serif" font-size="12" font-weight="700">修改手机号</text>`
}

func phoneFormSVG(frame Frame) string {
	return `<text x="58" y="112" fill="#0f172a" font-family="Arial,sans-serif" font-size="30" font-weight="700">修改绑定手机号</text>
<text x="58" y="142" fill="#64748b" font-family="Arial,sans-serif" font-size="14">验证新手机号后立即生效</text>
<rect x="58" y="174" width="844" height="356" rx="16" fill="#ffffff" filter="url(#shadow)"/>
<text x="84" y="222" fill="#64748b" font-family="Arial,sans-serif" font-size="13">原手机号</text><rect x="302" y="198" width="556" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/>
<text x="84" y="286" fill="#64748b" font-family="Arial,sans-serif" font-size="13">新手机号</text><rect x="302" y="262" width="556" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/>
<text x="84" y="350" fill="#64748b" font-family="Arial,sans-serif" font-size="13">短信验证码</text><rect x="302" y="326" width="420" height="38" rx="8" fill="#f8fafc" stroke="#e2e8f0"/><rect x="764" y="326" width="118" height="38" rx="8" fill="#eff6ff"/><text x="823" y="350" text-anchor="middle" fill="#2563eb" font-family="Arial,sans-serif" font-size="12" font-weight="700">获取验证码</text>
<rect x="764" y="466" width="132" height="42" rx="9" fill="#2563eb"/><text x="830" y="493" text-anchor="middle" fill="#ffffff" font-family="Arial,sans-serif" font-size="13" font-weight="700">下一步</text>
<rect x="622" y="466" width="126" height="42" rx="9" fill="#f1f5f9"/><text x="685" y="493" text-anchor="middle" fill="#475569" font-family="Arial,sans-serif" font-size="13">取消</text>`
}

func verifySVG(frame Frame) string {
	return `<text x="58" y="112" fill="#0f172a" font-family="Arial,sans-serif" font-size="30" font-weight="700">验证新手机号</text>
<text x="58" y="142" fill="#64748b" font-family="Arial,sans-serif" font-size="14">验证码已发送，请在 10 分钟内输入</text>
<rect x="58" y="174" width="844" height="332" rx="16" fill="#ffffff" filter="url(#shadow)"/>
<text x="84" y="221" fill="#0f172a" font-family="Arial,sans-serif" font-size="17" font-weight="700">输入 6 位短信验证码</text>
<text x="84" y="250" fill="#64748b" font-family="Arial,sans-serif" font-size="13">接收号码</text><rect x="184" y="227" width="322" height="36" rx="8" fill="#f8fafc" stroke="#e2e8f0"/>
<text x="84" y="302" fill="#64748b" font-family="Arial,sans-serif" font-size="13">验证码</text>
<rect x="184" y="278" width="58" height="50" rx="8" fill="#f8fafc" stroke="#cbd5e1"/><text x="213" y="311" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="20" font-weight="700">8</text>
<rect x="254" y="278" width="58" height="50" rx="8" fill="#f8fafc" stroke="#cbd5e1"/><text x="283" y="311" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="20" font-weight="700">4</text>
<rect x="324" y="278" width="58" height="50" rx="8" fill="#f8fafc" stroke="#cbd5e1"/><text x="353" y="311" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="20" font-weight="700">2</text>
<rect x="394" y="278" width="58" height="50" rx="8" fill="#f8fafc" stroke="#cbd5e1"/><text x="423" y="311" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="20" font-weight="700">1</text>
<rect x="464" y="278" width="58" height="50" rx="8" fill="#f8fafc" stroke="#cbd5e1"/><text x="493" y="311" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="20" font-weight="700">0</text>
<rect x="534" y="278" width="58" height="50" rx="8" fill="#f8fafc" stroke="#cbd5e1"/><text x="563" y="311" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="20" font-weight="700">6</text>
<text x="84" y="374" fill="#2563eb" font-family="Arial,sans-serif" font-size="12">重新发送（58s）</text>
<rect x="702" y="404" width="118" height="48" rx="9" fill="#2563eb"/><text x="761" y="433" text-anchor="middle" fill="#ffffff" font-family="Arial,sans-serif" font-size="13" font-weight="700">保存修改</text>`
}

func fallbackSVG(frame Frame) string {
	return fmt.Sprintf(`<text x="480" y="280" text-anchor="middle" fill="#0f172a" font-family="Arial,sans-serif" font-size="30" font-weight="700">%s</text><text x="480" y="320" text-anchor="middle" fill="#64748b" font-family="Arial,sans-serif" font-size="14">%s</text>`,
		html.EscapeString(frame.Heading), html.EscapeString(strings.Join(frame.Lines, " · ")))
}

func targetSVG(region Region) string {
	x, y, w, h := region.X, region.Y, region.W, region.H
	return fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d" rx="9" fill="none" stroke="#f97316" stroke-width="2.5" stroke-dasharray="7 5"/>
<circle cx="%d" cy="%d" r="7" fill="#f97316" opacity=".92"/><path d="M%d %d l0 22 l6 -6 l5 10 l7 -4 l-5 -10 l8 -1 z" fill="#ffffff" stroke="#f97316" stroke-width="2"/>`,
		x-4, y-4, w+8, h+8, x+w-15, y+h-10, x+w-10, y+h-8)
}

func maskSVG(region Region) string {
	x, y, w, h := region.X, region.Y, region.W, region.H
	label := region.Label
	if label == "" {
		label = "敏感信息"
	}
	return fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d" rx="6" fill="url(#hatch)" stroke="#334155"/>
<text x="%d" y="%d" fill="#f8fafc" font-family="Arial,sans-serif" font-size="12" font-weight="700">🔒 %s · 已遮挡</text>`,
		x, y, w, h, x+w/2, y+h/2+4, html.EscapeString(label))
}

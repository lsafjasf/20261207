package hints

import "visualhintwatch/internal/review"

// SeedHints 录入演练页面的六条初始视觉说明，状态均为 active。
func SeedHints(store *Store, baselineVersion string) {
	hints := []review.HintState{
		{
			ID:                "hint-topbar-nav",
			PageID:            store.pageID,
			RegionID:          "topbar",
			RegionName:        "顶部导航栏",
			Title:             "顶部导航与当前页入口",
			Description:       "顶部白色导航栏左侧是蓝色圆角 Logo 与「CONSOLE」字标，右侧依次为 HOME、PROJECTS、DOCS 三个导航项，HOME 下方有蓝色下划线，最右侧是灰色圆形头像。",
			ExpectedColor:     "#2563EB 蓝色品牌色",
			ExpectedStructure: "导航项水平等距排列，头像位于最右",
			Status:            review.StatusActive,
			VersionBound:      baselineVersion,
		},
		{
			ID:                "hint-status-badge",
			PageID:            store.pageID,
			RegionID:          "status-badge",
			RegionName:        "服务状态徽标",
			Title:             "服务状态胶囊徽标",
			Description:       "Hero 右上角是绿色（#16A34A）圆角胶囊徽标，内有白色「STATUS」字样，表示服务运行正常。",
			ExpectedColor:     "#16A34A 绿色填充",
			ExpectedStructure: "胶囊固定在 Hero 右上角，圆角 16px",
			Status:            review.StatusActive,
			VersionBound:      baselineVersion,
		},
		{
			ID:                "hint-hero-title",
			PageID:            store.pageID,
			RegionID:          "hero-title",
			RegionName:        "Hero 标题与副标题",
			Title:             "Hero 主标题与说明文字",
			Description:       "Hero 区主标题为大号深色等宽风格英文「VISUAL HINT WATCH」，标题下方是一条较长的灰色副标题条和一条较短的浅灰说明条，左对齐于页面内容边距。",
			ExpectedColor:     "#1E293B 深色标题",
			ExpectedStructure: "标题与两条说明条左对齐，纵向间距紧凑",
			Status:            review.StatusActive,
			VersionBound:      baselineVersion,
		},
		{
			ID:                "hint-cta-primary",
			PageID:            store.pageID,
			RegionID:          "cta-primary",
			RegionName:        "主操作按钮",
			Title:             "主行动按钮 GET STARTED",
			Description:       "主操作按钮是蓝色（#2563EB）实心圆角按钮，位于 Hero 文案左下方，按钮内为白色「GET STARTED」文字，圆角约 10px，尺寸约 200×52。",
			ExpectedColor:     "#2563EB 蓝色填充",
			ExpectedStructure: "按钮位于 Hero 下方左侧，尺寸约 200×52",
			Status:            review.StatusActive,
			VersionBound:      baselineVersion,
		},
		{
			ID:                "hint-feature-card",
			PageID:            store.pageID,
			RegionID:          "feature-card",
			RegionName:        "特性卡片",
			Title:             "第一张特性卡片的图标与标题",
			Description:       "左侧第一张白色圆角特性卡片中，左上角是浅蓝底（#DBEAFE）圆角图标块，内含蓝色小方块；图标右侧是深色标题条，下方有三条灰色正文条和一个浅蓝小按钮。",
			ExpectedColor:     "#DBEAFE 浅蓝图标底 / #2563EB 蓝色图标",
			ExpectedStructure: "图标与标题在卡片左上组成一行，正文条左对齐",
			Status:            review.StatusActive,
			VersionBound:      baselineVersion,
		},
		{
			ID:                "hint-footer",
			PageID:            store.pageID,
			RegionID:          "footer",
			RegionName:        "页脚版权",
			Title:             "页脚版权信息",
			Description:       "页面底部有一条浅灰分隔线，线下方左侧是灰色版权文字「© 2026 VISUAL HINT WATCH」。",
			ExpectedColor:     "#64748B 灰色文字",
			ExpectedStructure: "分隔线通栏，版权文字距左 48px",
			Status:            review.StatusActive,
			VersionBound:      baselineVersion,
		},
	}
	for _, h := range hints {
		store.Seed(h)
	}
}

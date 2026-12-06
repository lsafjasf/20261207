package engine

import (
	"fmt"
	"time"

	"github.com/lsafjasf/20261207/internal/graph"
	"github.com/lsafjasf/20261207/internal/model"
	"github.com/lsafjasf/20261207/internal/store"
)

// SeedResult summarises the seeded mock scenario.
type SeedResult struct {
	At          time.Time `json:"at"`
	Nodes       int       `json:"nodes"`
	Edges       int       `json:"edges"`
	Objects     []string  `json:"objects"`
	SentEventID string    `json:"sent_event_id"`
	Locks       []string  `json:"locks"`
	DataDir     string    `json:"data_dir"`
}

// nextSeqID allocates an id from the state sequence while an Update lock is
// already held by the current goroutine.
func nextSeqID(st *store.State, prefix string) string {
	st.Seq++
	return fmt.Sprintf("%s-%04d", prefix, st.Seq)
}

// SeedMockScenario rebuilds the local old-preference scenario from scratch:
// the reference graph, rendered v1 summaries/recommendations/caches, one
// already-sent digest with append-only history, and two resource leases
// (one long-lived active lock, one short lease that can expire).
func (e *Engine) SeedMockScenario() (*SeedResult, error) {
	if err := e.store.Reset(); err != nil {
		return nil, fmt.Errorf("reset store: %w", err)
	}
	e.mock.Reset()

	result := &SeedResult{DataDir: e.store.Dir()}
	err := e.store.Update(func(st *store.State) error {
		now := e.currentTime()
		result.At = now

		g := graph.New()
		nodes := []graph.Node{
			{ID: RootPreferenceID, Kind: "preference", Label: "用户偏好 feed.topic", Builder: "pref"},
			{ID: NodeSummaryWeekly, Kind: "summary", Label: "每周偏好摘要（缓存源）", Builder: "summary.weekly"},
			{ID: NodeRecArticles, Kind: "recommendation", Label: "文章推荐", Builder: "rec.articles"},
			{ID: NodeRecVideos, Kind: "recommendation", Label: "视频推荐", Builder: "rec.videos"},
			{ID: NodeCacheSummary, Kind: "cache", Label: "摘要缓存条目", Builder: "cache.mirror"},
			{ID: NodeCacheArticles, Kind: "cache", Label: "文章推荐缓存条目", Builder: "cache.mirror"},
			{ID: NodeCacheVideos, Kind: "cache", Label: "视频推荐缓存条目", Builder: "cache.mirror"},
			{ID: NodeDigestW48, Kind: "digest", Label: "2026-W48 个性化摘要包（已发送）"},
			{ID: NodeDeliveryW48, Kind: "delivery", Label: "2026-W48 投递回执"},
		}
		for _, n := range nodes {
			g.AddNode(n)
		}
		edges := [][2]string{
			{NodeSummaryWeekly, RootPreferenceID},
			{NodeRecArticles, NodeSummaryWeekly},
			{NodeRecArticles, RootPreferenceID},
			{NodeRecVideos, RootPreferenceID},
			{NodeCacheSummary, NodeSummaryWeekly},
			{NodeCacheArticles, NodeRecArticles},
			{NodeCacheVideos, NodeRecVideos},
			{NodeDigestW48, NodeCacheSummary},
			{NodeDigestW48, NodeCacheArticles},
			{NodeDigestW48, NodeCacheVideos},
			{NodeDeliveryW48, NodeDigestW48},
		}
		edgeTypes := []string{
			"derives_from", "references", "derives_from", "derives_from",
			"caches", "caches", "caches", "references", "references",
			"references", "delivers",
		}
		for i, ep := range edges {
			if err := g.AddEdge(ep[0], ep[1], edgeTypes[i]); err != nil {
				return err
			}
		}
		st.Graph = g
		result.Nodes = len(g.Nodes)
		result.Edges = len(g.Edges)

		pref := &model.Preference{
			UserID: UserID, Key: PreferenceKey, Value: OldTopic,
			Version: 1, UpdatedAt: now,
		}
		st.Preferences[PreferenceKey] = pref

		summaryContent, err := e.mock.BuildSummary(OldTopic, 1)
		if err != nil {
			return err
		}
		articlesContent, err := e.mock.BuildArticles(OldTopic, 1)
		if err != nil {
			return err
		}
		videosContent, err := e.mock.BuildVideos(OldTopic, 1)
		if err != nil {
			return err
		}

		put := func(id, kind, label, content string, version int, status string) {
			st.Objects[id] = &model.Object{
				ID: id, Kind: kind, Label: label, Content: content,
				ContentVersion: version, InputVersion: 1, Status: status, UpdatedAt: now,
			}
			result.Objects = append(result.Objects, id)
		}
		put(RootPreferenceID, "preference", "用户偏好 feed.topic", RenderPreference(OldTopic, 1), 1, "active")
		put(NodeSummaryWeekly, "summary", "每周偏好摘要", summaryContent, 1, "locked")
		put(NodeRecArticles, "recommendation", "文章推荐", articlesContent, 1, "active")
		put(NodeRecVideos, "recommendation", "视频推荐", videosContent, 1, "active")
		put(NodeCacheSummary, "cache", "摘要缓存条目", summaryContent, 1, "active")
		put(NodeCacheArticles, "cache", "文章推荐缓存条目", articlesContent, 1, "locked")
		put(NodeCacheVideos, "cache", "视频推荐缓存条目", videosContent, 1, "active")

		digestContent := fmt.Sprintf(
			"【第 2026-W48 周个性化摘要包 · 已发送固化】\n偏好：%s=%s（偏好版本 v1）\n\n===== 摘要缓存 =====\n%s\n===== 文章推荐缓存 =====\n%s\n===== 视频推荐缓存 =====\n%s",
			PreferenceKey, OldTopic, summaryContent, articlesContent, videosContent)
		put(NodeDigestW48, "digest", "2026-W48 摘要包", digestContent, 1, "sent")
		deliveryContent := fmt.Sprintf(
			"【投递回执】%s 已于 %s 向用户 %s 投递第 2026-W48 周摘要包 %s；包内引用 3 个缓存对象，发送结果已写入历史，后续偏好纠正不再改写本记录。",
			NodeDeliveryW48, now.Format(time.RFC3339), UserID, NodeDigestW48)
		put(NodeDeliveryW48, "delivery", "2026-W48 投递回执", deliveryContent, 1, "sent")

		bundled := map[string]any{}
		for _, id := range []string{NodeCacheSummary, NodeCacheArticles, NodeCacheVideos} {
			o := st.Objects[id]
			bundled[id] = map[string]any{
				"content_version": o.ContentVersion,
				"fingerprint":     fingerprint(id, o.Content),
				"preview":         preview(o.Content, 80),
			}
		}
		sentEvt := appendHistory(st, now, "sent_result", NodeDeliveryW48,
			"第 2026-W48 周摘要包已发送（基于旧偏好 golang v1）",
			map[string]any{
				"delivery_id":        NodeDeliveryW48,
				"digest_id":          NodeDigestW48,
				"user_id":            UserID,
				"week":               "2026-W48",
				"preference_key":     PreferenceKey,
				"preference_value":   OldTopic,
				"preference_version": 1,
				"bundled":            bundled,
			})
		result.SentEventID = sentEvt.ID

		l1 := model.Lock{
			ID: LockSummaryWeekly, ObjectID: NodeSummaryWeekly, Owner: "review-bot",
			Reason: "周摘要人工复核资源租约（4 小时）", AcquiredAt: now,
			ExpiresAt: now.Add(4 * time.Hour), Status: model.LockStatusActive,
			LockedContent:        st.Objects[NodeSummaryWeekly].Content,
			LockedContentVersion: 1,
		}
		l2 := model.Lock{
			ID: LockCacheArticles, ObjectID: NodeCacheArticles, Owner: "ops-migration",
			Reason: "缓存迁移资源租约（30 分钟）", AcquiredAt: now,
			ExpiresAt: now.Add(30 * time.Minute), Status: model.LockStatusActive,
			LockedContent:        st.Objects[NodeCacheArticles].Content,
			LockedContentVersion: 1,
		}
		st.Locks = []model.Lock{l1, l2}
		result.Locks = []string{l1.ID, l2.ID}
		appendHistory(st, now, "lock_acquired", NodeSummaryWeekly,
			fmt.Sprintf("资源租约 %s 由 %s 获取，锁定旧摘要值", l1.ID, l1.Owner),
			map[string]any{"lock_id": l1.ID, "expires_at": l1.ExpiresAt})
		appendHistory(st, now, "lock_acquired", NodeCacheArticles,
			fmt.Sprintf("资源租约 %s 由 %s 获取", l2.ID, l2.Owner),
			map[string]any{"lock_id": l2.ID, "expires_at": l2.ExpiresAt})
		appendHistory(st, now, "scenario_seeded", RootPreferenceID,
			"本地 mock 场景已就绪：旧偏好 golang v1，9 个图节点、11 条引用边", nil)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

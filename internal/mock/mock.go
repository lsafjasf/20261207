// Package mock provides a fully local, deterministic simulation of the
// preference data source and the summary/recommendation recomputation
// pipelines. It models the old preference profile and the corrected new
// profile, plus injectable upstream failures used to exercise the
// pending-recompute list.
package mock

import (
	"fmt"
	"sync"
)

const (
	UserID        = "u-1001"
	PreferenceKey = "feed.topic"
	OldTopic      = "golang"
	NewTopic      = "rust"
)

// TopicProfile holds the mock editorial data for one preference value.
type TopicProfile struct {
	Display    string
	Highlights []string
	Articles   []string
	Videos     []string
}

var profiles = map[string]TopicProfile{
	OldTopic: {
		Display:    "Go 语言",
		Highlights: []string{"泛型与类型参数实践", "net/http 路由与中间件", "context 取消与超时传播"},
		Articles: []string{
			"Go 1.24 新特性速览：range over int 与标准库增强",
			"用 net/http 构建可测试的服务",
			"sync 与 atomic 的正确用法",
		},
		Videos: []string{
			"Go 并发模式实战：channel 与 worker pool",
			"标准库 html/template 渲染入门",
		},
	},
	NewTopic: {
		Display:    "Rust 语言",
		Highlights: []string{"所有权与借用检查", "Trait 与泛型设计", "async 运行时与 Pin"},
		Articles: []string{
			"Rust 所有权模型图解：move 与 borrow",
			"用 Trait 抽象替代继承",
			"tokio 与标准库 async 运行时对比",
		},
		Videos: []string{
			"Rust 借用检查器实战排错",
			"从零写一个 Rust CLI 工具",
		},
	},
}

// Source is the local mock upstream. All methods are safe for concurrent use.
type Source struct {
	mu       sync.Mutex
	faults   map[string]bool
	faultMsg map[string]string
}

// New creates a mock source with no injected faults.
func New() *Source {
	return &Source{faults: map[string]bool{}, faultMsg: map[string]string{}}
}

// Reset clears all injected faults.
func (s *Source) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = map[string]bool{}
	s.faultMsg = map[string]string{}
}

// SetFault toggles a simulated upstream failure for a graph object.
func (s *Source) SetFault(objectID string, on bool, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on {
		s.faults[objectID] = true
		if message != "" {
			s.faultMsg[objectID] = message
		} else {
			s.faultMsg[objectID] = fmt.Sprintf("mock upstream 503 for %s", objectID)
		}
	} else {
		delete(s.faults, objectID)
		delete(s.faultMsg, objectID)
	}
}

func (s *Source) faultError(objectID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faults[objectID] {
		return fmt.Errorf("%s", s.faultMsg[objectID])
	}
	return nil
}

func profile(topic string) TopicProfile {
	if p, ok := profiles[topic]; ok {
		return p
	}
	return TopicProfile{
		Display:    topic,
		Highlights: []string{fmt.Sprintf("未知主题 %s 的默认要点", topic)},
		Articles:   []string{fmt.Sprintf("%s 主题的默认文章一", topic)},
		Videos:     []string{fmt.Sprintf("%s 主题的默认视频一", topic)},
	}
}

// BuildSummary renders the weekly summary artifact for a preference version.
func (s *Source) BuildSummary(topic string, prefVersion int) (string, error) {
	if err := s.faultError("summary:u-1001:weekly"); err != nil {
		return "", err
	}
	p := profile(topic)
	out := fmt.Sprintf("【每周偏好摘要】用户 %s · 主题：%s=%s（%s）· 偏好版本 v%d\n", UserID, PreferenceKey, topic, p.Display, prefVersion)
	out += "本周要点：\n"
	for i, h := range p.Highlights {
		out += fmt.Sprintf("  %d. %s\n", i+1, h)
	}
	out += fmt.Sprintf("摘要正文：本周围绕 %s 方向整理 12 条资料，优先展示与「%s」相关的更新。", p.Display, topic)
	return out, nil
}

// BuildArticles renders the article recommendation list.
func (s *Source) BuildArticles(topic string, prefVersion int) (string, error) {
	if err := s.faultError("rec:u-1001:articles"); err != nil {
		return "", err
	}
	p := profile(topic)
	out := fmt.Sprintf("【文章推荐】%s=%s（%s）· 偏好版本 v%d\n", PreferenceKey, topic, p.Display, prefVersion)
	for i, title := range p.Articles {
		out += fmt.Sprintf("%d. %s\n", i+1, title)
	}
	return out, nil
}

// BuildVideos renders the video recommendation list. This pipeline is the
// default fault-injection target so exception items reach the pending list.
func (s *Source) BuildVideos(topic string, prefVersion int) (string, error) {
	if err := s.faultError("rec:u-1001:videos"); err != nil {
		return "", err
	}
	p := profile(topic)
	out := fmt.Sprintf("【视频推荐】%s=%s（%s）· 偏好版本 v%d\n", PreferenceKey, topic, p.Display, prefVersion)
	for i, title := range p.Videos {
		out += fmt.Sprintf("%d. %s\n", i+1, title)
	}
	return out, nil
}

// OldPreferenceValue / NewPreferenceValue expose the mock correction pair.
func OldPreferenceValue() string { return OldTopic }
func NewPreferenceValue() string { return NewTopic }

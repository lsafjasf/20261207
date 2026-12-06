package memory

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// ErrNoValidFact 表示指定 key 在目标时刻没有有效版本。
var ErrNoValidFact = errors.New("no valid fact for key")

// Service 维护长期记忆事实的生效期、失效期与替代关系。
type Service struct {
	mu        sync.Mutex
	clock     Clock
	store     *Store
	facts     []*Fact
	answers   []*Answer
	failures  []VerifyFailure
	conflicts []Conflict
	seq       int
}

func NewService(clock Clock, store *Store) (*Service, error) {
	s := &Service{clock: clock, store: store}
	if store != nil {
		facts, answers, failures, conflicts, err := store.Load()
		if err != nil {
			return nil, err
		}
		s.facts, s.answers, s.failures, s.conflicts = facts, answers, failures, conflicts
	}
	scan := func(id string) {
		var n int
		_, err := fmt.Sscanf(id, "fact-%d", &n)
		if err != nil {
			_, err = fmt.Sscanf(id, "answer-%d", &n)
		}
		if err == nil && n > s.seq {
			s.seq = n
		}
	}
	for _, f := range s.facts {
		scan(f.ID)
	}
	for _, a := range s.answers {
		scan(a.ID)
	}
	return s, nil
}

func (s *Service) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%d", prefix, s.seq)
}

func (s *Service) persistLocked() error {
	if s.store == nil {
		return nil
	}
	return s.store.Save(s.facts, s.answers, s.failures, s.conflicts)
}

// AddFact 写入新事实。若同 key 存在当前有效事实，则建立替代关系：
// 旧事实的失效期被截断到新事实生效期（旧值保留），引用旧事实的
// 历史回答被标记过期，但其快照不变。返回新事实与产生的冲突记录。
func (s *Service) AddFact(key, value string, validFrom time.Time, validTo *time.Time) (*Fact, []Conflict, error) {
	if key == "" {
		return nil, nil, errors.New("key is required")
	}
	if validTo != nil && !validTo.After(validFrom) {
		return nil, nil, errors.New("valid_to must be after valid_from")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock.Now()
	f := &Fact{
		ID:        s.nextID("fact"),
		Key:       key,
		Value:     value,
		ValidFrom: validFrom,
		ValidTo:   validTo,
		CreatedAt: now,
	}

	var conflicts []Conflict
	if old := s.currentLocked(key, now); old != nil {
		f.Version = old.Version + 1
		f.Supersedes = old.ID
		old.SupersededBy = f.ID
		if old.ValidTo == nil || old.ValidTo.After(validFrom) {
			cut := validFrom
			old.ValidTo = &cut
		}
		// 回溯性事实：生效期早于当前时间，属于时间冲突，记录后照常生效。
		if validFrom.Before(now) {
			conflicts = append(conflicts, Conflict{
				Kind:      "retroactive",
				NewFactID: f.ID,
				OldFactID: old.ID,
				Key:       key,
				Detail:    fmt.Sprintf("valid_from %s is before now %s; old fact %s truncated", validFrom.Format(time.RFC3339), now.Format(time.RFC3339), old.ID),
				At:        now,
			})
		}
		s.expireAnswersLocked(old.ID, f.ID)
	} else {
		f.Version = s.maxVersionLocked(key) + 1
	}

	s.facts = append(s.facts, f)
	s.conflicts = append(s.conflicts, conflicts...)
	if err := s.persistLocked(); err != nil {
		return nil, nil, err
	}
	return f, conflicts, nil
}

func (s *Service) maxVersionLocked(key string) int {
	max := 0
	for _, f := range s.facts {
		if f.Key == key && f.Version > max {
			max = f.Version
		}
	}
	return max
}

// currentLocked 返回 key 在时刻 t 的有效版本：处于生效期内、
// 且未被更晚生效的替代版本覆盖（取 ValidFrom 最大者）。
func (s *Service) currentLocked(key string, t time.Time) *Fact {
	var best *Fact
	for _, f := range s.facts {
		if f.Key != key || !f.ValidAt(t) {
			continue
		}
		if best == nil || f.ValidFrom.After(best.ValidFrom) {
			best = f
		}
	}
	return best
}

// BatchGet 按批次返回各 key 在当前时刻的有效版本。
// 过期（已失效或被替代）的事实不会出现在结果中。
func (s *Service) BatchGet(keys []string) map[string]*Fact {
	return s.BatchGetAt(keys, s.clock.Now())
}

// BatchGetAt 按批次返回各 key 在指定时刻的有效版本。
func (s *Service) BatchGetAt(keys []string, t time.Time) map[string]*Fact {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]*Fact, len(keys))
	for _, k := range keys {
		if f := s.currentLocked(k, t); f != nil {
			cp := *f
			out[k] = &cp
		}
	}
	return out
}

// Facts 返回全部事实（含已失效版本，按 key 与版本排序）。
func (s *Service) Facts() []*Fact {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Fact, len(s.facts))
	copy(out, s.facts)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Key != out[j].Key {
			return out[i].Key < out[j].Key
		}
		return out[i].Version < out[j].Version
	})
	return out
}

// Conflicts 返回已记录的时间冲突。
func (s *Service) Conflicts() []Conflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Conflict, len(s.conflicts))
	copy(out, s.conflicts)
	return out
}

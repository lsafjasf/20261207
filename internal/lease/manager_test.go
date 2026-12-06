package lease

import (
	"testing"
	"time"

	"speakerdesk/domain"
)

func TestLeaseAcquireValidateExpire(t *testing.T) {
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	clock := base
	m := New(func() time.Time { return clock })

	l, err := m.Acquire("utterance:u1", "alice", 5*time.Second)
	if err != nil {
		t.Fatalf("获取租约失败: %v", err)
	}
	if l.Status != domain.LeaseActive || !l.ExpiresAt.Equal(base.Add(5*time.Second)) {
		t.Fatalf("租约字段异常: %+v", l)
	}

	if _, err := m.Acquire("utterance:u1", "bob", 5*time.Second); err != ErrResourceHeld {
		t.Fatalf("不同持有者应冲突，实际 %v", err)
	}

	// 同持有者重入应续租而不是报错。
	l2, err := m.Acquire("utterance:u1", "alice", 10*time.Second)
	if err != nil || l2.ID != l.ID || !l2.ExpiresAt.Equal(base.Add(10*time.Second)) {
		t.Fatalf("同持有者续租异常: %+v err=%v", l2, err)
	}

	if _, err := m.Validate(l.ID, "bob"); err != ErrResourceHeld {
		t.Fatalf("持有者不匹配应拒绝，实际 %v", err)
	}
	if _, err := m.Validate(l.ID, "alice"); err != nil {
		t.Fatalf("有效租约校验失败: %v", err)
	}

	clock = base.Add(11 * time.Second)
	if got := m.ExpireDue(); len(got) != 1 || got[0].Status != domain.LeaseExpired {
		t.Fatalf("应过期 1 条租约: %+v", got)
	}
	if _, err := m.Validate(l.ID, "alice"); err != ErrNotActive {
		t.Fatalf("过期后校验应失败，实际 %v", err)
	}

	// 过期后资源可被他人获取。
	if _, err := m.Acquire("utterance:u1", "bob", 5*time.Second); err != nil {
		t.Fatalf("过期后应可重新获取: %v", err)
	}
}

func TestLeaseRelease(t *testing.T) {
	m := New(time.Now)
	l, _ := m.Acquire("r", "alice", time.Minute)
	if _, err := m.Release(l.ID, "alice"); err != nil {
		t.Fatalf("释放失败: %v", err)
	}
	if m.leases["r"].Status != domain.LeaseReleased {
		t.Fatal("状态应为 released")
	}
	if _, err := m.Acquire("r", "bob", time.Minute); err != nil {
		t.Fatalf("释放后应可被他人获取: %v", err)
	}
}

// Package mock is a local, in-memory message source. It can rewind and replay
// the same messages (duplicate delivery) while advancing a producer run
// number, so the service can prove idempotency across restarts.
package mock

import (
	"errors"

	"taskmemory/internal/memory"
)

// ErrExhausted signals that no more messages remain in the current run.
var ErrExhausted = errors.New("mock source exhausted")

// Source replays a fixed script of messages.
type Source struct {
	script []memory.Message
	pos    int
	run    int
}

// New builds a source seeded with a script. The first delivery run is run 1.
func New(script []memory.Message) *Source {
	cp := make([]memory.Message, len(script))
	copy(cp, script)
	return &Source{script: cp, pos: 0, run: 1}
}

// Next returns the next message for the current run. Replayed messages keep
// their original MsgID so they are recognized as duplicates.
func (s *Source) Next() (memory.Message, error) {
	if s.pos >= len(s.script) {
		return memory.Message{}, ErrExhausted
	}
	msg := s.script[s.pos]
	msg.Run = s.run
	s.pos++
	return msg, nil
}

// Rewind starts a new run: position resets to zero and the run number grows.
func (s *Source) Rewind() int {
	s.pos = 0
	s.run++
	return s.run
}

// Run reports the current producer run number.
func (s *Source) Run() int { return s.run }

// Remaining reports how many messages are left in the current run.
func (s *Source) Remaining() int {
	if s.pos >= len(s.script) {
		return 0
	}
	return len(s.script) - s.pos
}

// DefaultScript is a deterministic script mixing facts, noise, and subtasks.
func DefaultScript() []memory.Message {
	return []memory.Message{
		{MsgID: "m1", TaskID: "task-A", SubID: "sub-1", Kind: memory.KindFact, Source: "mock://sub-1", Content: "customer id 42 prefers email"},
		{MsgID: "m2", TaskID: "task-A", SubID: "sub-2", Kind: memory.KindFact, Source: "mock://sub-2", Content: "entitlement tier is gold"},
		{MsgID: "m3", TaskID: "task-A", SubID: "sub-3", Kind: memory.KindNoise, Source: "mock://sub-3", Content: "heartbeat ping"},
		{MsgID: "m4", TaskID: "task-A", SubID: "sub-4", Kind: memory.KindFact, Source: "mock://sub-4", Content: "open ticket count is 3"},
		{MsgID: "m5", TaskID: "task-A", SubID: "sub-5", Kind: memory.KindFact, Source: "mock://sub-5", Content: "renewal window closes in 30 days"},
		{MsgID: "m6", TaskID: "task-A", SubID: "sub-6", Kind: memory.KindFact, Source: "mock://sub-6", Content: "primary region is cn-shanghai"},
		{MsgID: "m7", TaskID: "task-B", SubID: "sub-7", Kind: memory.KindFact, Source: "mock://sub-7", Content: "batch job 9 finished at 10:00"},
	}
}

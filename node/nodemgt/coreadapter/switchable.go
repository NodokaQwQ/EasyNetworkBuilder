package coreadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Switchable provides a stable identity to Runtime so expiry/accounting cannot
// race with replacement of a backend. Desired specs remain unprojected here.
type Switchable struct {
	mu          sync.Mutex
	core        Core
	ins         []InboundSpec
	users       []UserSpec
	outs        []OutboundSpec
	routes      []RouteSpec
	stack       string
	carry       map[string]int64
	carrySeeded bool
	path        string
	lastError   string
}

func NewSwitchable(c Core, path string) (*Switchable, error) {
	s := &Switchable{core: c, path: path, carry: map[string]int64{}}
	if raw, err := os.ReadFile(path); err == nil {
		if err = json.Unmarshal(raw, &s.carry); err != nil {
			return nil, err
		}
		if s.carry == nil {
			s.carry = map[string]int64{}
		}
		for id, b := range s.carry {
			if b <= 0 {
				delete(s.carry, id)
			}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return s, nil
}
func (s *Switchable) Name() string    { s.mu.Lock(); defer s.mu.Unlock(); return s.core.Name() }
func (s *Switchable) Version() string { s.mu.Lock(); defer s.mu.Unlock(); return s.core.Version() }
func (s *Switchable) Linked() bool    { s.mu.Lock(); defer s.mu.Unlock(); return s.core.Linked() }
func (s *Switchable) LiveInbounds() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.core.LiveInbounds()
}
func (s *Switchable) SetForwarding(o []OutboundSpec, r []RouteSpec) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.outs = append([]OutboundSpec(nil), o...)
	s.routes = append([]RouteSpec(nil), r...)
	if v, ok := s.core.(interface {
		SetForwarding([]OutboundSpec, []RouteSpec)
	}); ok {
		v.SetForwarding(o, r)
	}
}
func (s *Switchable) SetDialStack(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stack = v
	if c, ok := s.core.(interface{ SetDialStack(string) }); ok {
		c.SetDialStack(v)
	}
}
func (s *Switchable) stageLocked(u []UserSpec) {
	s.users = append([]UserSpec(nil), u...)
	if c, ok := s.core.(interface{ StageUsers([]UserSpec) }); ok {
		c.StageUsers(u)
	}
	s.seedCarryLocked()
}
func (s *Switchable) StageUsers(u []UserSpec) { s.mu.Lock(); defer s.mu.Unlock(); s.stageLocked(u) }
func (s *Switchable) ApplyUsers(u []UserSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users = append([]UserSpec(nil), u...)
	err := s.core.ApplyUsers(u)
	s.seedCarryLocked()
	s.rememberError(err)
	return err
}
func (s *Switchable) Start(ctx context.Context, in []InboundSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ins = append([]InboundSpec(nil), in...)
	err := s.core.Start(ctx, in)
	s.rememberError(err)
	return err
}
func (s *Switchable) Stop() error { s.mu.Lock(); defer s.mu.Unlock(); return s.core.Stop() }
func (s *Switchable) ClearUserIPs(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.core.ClearUserIPs(id)
}
func (s *Switchable) CloseUserSessions(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users = markDenied(s.users, id)
	err := s.core.CloseUserSessions(id)
	s.rememberError(err)
	return err
}
func (s *Switchable) Presence() []Presence {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.core.Presence()
}
func (s *Switchable) TakeSnapshots() []Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Snapshot{}
	for _, row := range s.core.TakeSnapshots() {
		if row.Bytes > 0 {
			out = append(out, row)
		}
	}
	if !s.carrySeeded {
		for id, b := range s.carry {
			if b > 0 {
				out = append(out, Snapshot{UserID: id, Bytes: b})
			}
		}
	}
	return out
}
func (s *Switchable) AcknowledgeUsage() {}
func (s *Switchable) AcknowledgeUsageItem(id string, n int64) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n <= 0 {
		return 0
	}
	carryTake := n
	if carryTake > s.carry[id] {
		carryTake = s.carry[id]
	}
	if carryTake > 0 {
		old := s.carry[id]
		if old == carryTake {
			delete(s.carry, id)
		} else {
			s.carry[id] = old - carryTake
		}
		if err := s.persistCarry(); err != nil {
			s.carry[id] = old
			return 0
		}
		if s.carrySeeded {
			if c, ok := s.core.(interface{ AcknowledgeUsageItem(string, int64) int64 }); ok {
				acked := c.AcknowledgeUsageItem(id, carryTake)
				if acked < 0 {
					acked = 0
				}
				if acked > carryTake {
					acked = carryTake
				}
				if acked < carryTake {
					if s.carry[id] == 0 {
						s.carry[id] = carryTake - acked
					} else {
						s.carry[id] += carryTake - acked
					}
					_ = s.persistCarry()
					return acked
				}
				carryTake = acked
			}
		}
	}
	if c, ok := s.core.(interface{ AcknowledgeUsageItem(string, int64) int64 }); ok && n > carryTake {
		carryTake += c.AcknowledgeUsageItem(id, n-carryTake)
	}
	if len(s.carry) == 0 {
		s.carrySeeded = false
	}
	return carryTake
}

func (s *Switchable) seedCarryLocked() {
	if s.carrySeeded || len(s.carry) == 0 {
		return
	}
	if seeder, ok := s.core.(unackedUsageSeeder); ok {
		seeder.SeedUnackedUsage(s.carry)
		s.carrySeeded = true
	}
}
func (s *Switchable) persistCarry() error {
	if fi, err := os.Stat(s.path); err == nil && fi.IsDir() {
		return fmt.Errorf("usage journal is a directory: %s", s.path)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	raw, err := json.Marshal(s.carry)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".usage-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}

func (s *Switchable) Switch(next Core, persist func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if next.Name() != s.core.Name() {
		return fmt.Errorf("core identity mismatch")
	}
	if c, ok := next.(*External); ok {
		if err := c.Preflight(s.ins, s.users, s.outs, s.routes, s.stack); err != nil {
			return err
		}
	}
	// Check the carry journal location before stopping the old core. The final
	// snapshot is written after Stop, but a failed preflight must leave the old
	// backend usable.
	if err := s.checkCarryPath(); err != nil {
		return fmt.Errorf("prepare usage checkpoint: %w", err)
	}
	if err := persist(); err != nil {
		return err
	}
	// Once desired backend is committed never silently revive the old binary.
	old := s.core
	seededCarry := s.carrySeeded
	oldCarry := make(map[string]int64, len(s.carry))
	for id, bytes := range s.carry {
		oldCarry[id] = bytes
	}
	_ = old.Stop()
	oldUsage := map[string]int64{}
	for _, row := range old.TakeSnapshots() {
		if row.Bytes > 0 {
			oldUsage[row.UserID] += row.Bytes
		}
	}
	for id, bytes := range oldUsage {
		// A seeded carry is already represented by the old core's
		// snapshot. Only retain usage observed after that seed.
		if seededCarry {
			bytes -= oldCarry[id]
		}
		if bytes > 0 {
			s.carry[id] += bytes
		}
	}
	s.core = next
	s.carrySeeded = false
	if c, ok := next.(interface {
		SetForwarding([]OutboundSpec, []RouteSpec)
	}); ok {
		c.SetForwarding(s.outs, s.routes)
	}
	if c, ok := next.(interface{ SetDialStack(string) }); ok {
		c.SetDialStack(s.stack)
	}
	if c, ok := next.(interface{ StageUsers([]UserSpec) }); ok {
		c.StageUsers(s.users)
	} else if err := next.ApplyUsers(s.users); err != nil {
		s.rememberError(err)
		return err
	}
	s.seedCarryLocked()
	if err := s.persistCarry(); err != nil {
		err = fmt.Errorf("old core stopped: could not checkpoint usage")
		s.rememberError(err)
		return err
	}
	err := next.Start(context.Background(), s.ins)
	s.rememberError(err)
	return err
}

func (s *Switchable) checkCarryPath() error {
	if fi, err := os.Stat(s.path); err == nil && fi.IsDir() {
		return fmt.Errorf("usage journal is a directory: %s", s.path)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".usage-check-")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write([]byte("{}")); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (s *Switchable) rememberError(err error) {
	s.lastError = ""
	if err != nil {
		s.lastError = err.Error()
	}
}
func (s *Switchable) Healthy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastError != "" {
		return false
	}
	if e, ok := s.core.(*External); ok {
		_, err := e.Warnings()
		return err == ""
	}
	return true
}

func (s *Switchable) BackendStatus() (string, []string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.core.(*External); ok {
		w, e := c.Warnings()
		return "upstream", w, e
	}
	return "embedded", []string{}, s.lastError
}

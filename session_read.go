package main

import (
	"context"
	"os"
	"strings"
	"time"
)

// Shared locks cover the whole read, so revoke and account changes cannot
// interleave with an in-flight request. Only retry lock acquisition, never a
// failed command. Keep unrelated configuration locks non-blocking.
func lockDir(dir string) (func(), error) { return tryLockDir(dir, false) }

func (a app) sessionLock(shared bool) (func(), error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	deadline := time.Now().Add(2 * time.Second)
	for delay := 10 * time.Millisecond; ; delay = min(delay*2, 100*time.Millisecond) {
		if ctx.Err() != nil {
			return nil, problem("cancelled")
		}
		unlock, err := tryLockDir(a.dir, shared)
		if err != problem("device_busy") || !time.Now().Before(deadline) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, problem("cancelled")
		case <-time.After(delay):
		}
	}
}

// Device and access credentials for one pairing share a stable grant ID.
func (s session) grantID() string {
	value := s.Access
	if s.Device != "" {
		value = s.Device
	}
	id, _, _ := strings.Cut(value, ".")
	return id
}

// Poll at most once per allowed interval. Never sleep in a chat tool.
// Explicit terminal --wait also uses this transition for every poll.
func (a app) pollPair(s *session) error {
	if time.Now().Unix() >= s.Expires {
		return problem("expired_token")
	}
	if time.Now().Unix() < s.Next {
		return nil
	}
	switch err := a.exchange(s); err {
	case problem("slow_down"):
		s.Interval = min(s.Interval+5, 300)
	case problem("authorization_pending"):
	default:
		return err
	}
	s.Next = time.Now().Unix() + s.Interval + 1
	return a.save(*s)
}

func (s session) handoff() result {
	return result{
		"state": "authorization_pending", "next_action": "show_authorization",
		"verification_uri_complete": s.URI + "#code=" + s.Code,
		"verification_uri":          s.URI, "user_code": s.Code,
		"expires_at": s.Expires, "retry_at": s.Next,
		"hint": "立即展示授权链接、备用地址、配对码和期限，结束本轮。用户确认后直接继续只读查询，不要循环等待。",
	}
}

// Re-read under the exclusive lock. Another process may have exchanged
// credentials between locks. Never issue a request for a replacement grant.
func (a app) prepareRead(prev session, expired bool) (result, error) {
	unlock, err := tryLockDir(a.dir, false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	s, err := a.load()
	if err != nil {
		return nil, err
	}
	if s.grantID() != prev.grantID() {
		return nil, problem("device_changed")
	}
	if s.Expires <= time.Now().Unix() {
		err = problem("expired_token")
	} else if s.Device != "" {
		err = a.pollPair(&s)
		if err == nil && s.Device != "" {
			return s.handoff(), problem("authorization_pending")
		}
	} else if s.Until <= time.Now().Unix()+15 || (expired && s.Access == prev.Access) {
		err = a.exchange(&s)
	}
	if err == invalid || err == problem("expired_token") || err == problem("access_denied") {
		if e := a.clearSession(); e != nil {
			return nil, e
		}
	}
	return nil, err
}

func (a app) runRead(action string, input result, extra bool) (result, error) {
	var grant, rejected string
	var deadline time.Time
	prepared := false
	for {
		unlock, err := a.sessionLock(true)
		if err != nil {
			return nil, err
		}
		s, err := a.load()
		if err != nil {
			unlock()
			return nil, err
		}
		if s.Expires == 0 {
			unlock()
			return nil, problem("login_required")
		}
		if grant != "" && grant != s.grantID() || a.expectedDevice != "" && a.expectedDevice != s.grantID() {
			unlock()
			return nil, problem("device_changed")
		}
		grant = s.grantID()
		now := time.Now().Unix()
		if s.Device != "" && now < s.Expires && now < s.Next {
			unlock()
			return s.handoff(), problem("authorization_pending")
		}
		if s.Device == "" && s.Expires > now && s.Until > now+15 && s.Access != rejected {
			reader := a
			reader.sharedRead = true
			var data result
			if extra {
				data, err = reader.execute(action, input, &s)
			} else {
				data, err = reader.query(action, s)
			}
			unlock()
			if err != problem("access_expired") || rejected != "" {
				return data, err
			}
			rejected = s.Access
		} else {
			unlock()
		}
		if prepared {
			return nil, problem("access_expired")
		}
		// An upgrade can race a completed refresh. After contention, take
		// another shared snapshot rather than queuing behind active readers
		// for an exclusive lock we may no longer need.
		data, err := a.prepareRead(s, rejected != "")
		if err == problem("device_busy") {
			if deadline.IsZero() {
				deadline = time.Now().Add(2 * time.Second)
			}
			if time.Now().After(deadline) {
				return nil, err
			}
			time.Sleep(15 * time.Millisecond)
			continue
		}
		if err != nil {
			return data, err
		}
		prepared = true
		rejected = ""
	}
}

func (a app) clearSession() error {
	if err := os.Remove(a.path()); err != nil {
		return storage
	}
	return nil
}

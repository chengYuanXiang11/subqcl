package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (a app) startPairing() (session, error) {
	var s session
	if err := a.request("code", "", url.Values{}, &s); err != nil {
		return session{}, err
	}
	if s.URI != a.site+"/devices" || !token.MatchString(s.Device) || !codePattern.MatchString(s.Code) || s.TTL <= 0 || s.TTL > 600 || s.Interval < 1 || s.Interval > 60 || s.Access != "" || s.Refresh != "" {
		return session{}, protocol
	}
	now := time.Now().Unix()
	s.Expires = now + s.TTL
	s.Next = now + s.Interval + 1
	return s, nil
}

func (a app) slot(id int64) app {
	a.sessionFile = "account-" + strconv.FormatInt(id, 10) + ".json"
	return a
}

// Both active and parked sessions use the site's existing private store and lock.
// The server must confirm the identity again before activating a parked grant.
func (a app) manageAccounts(args []string) (result, error) {
	op := "switch"
	tail := args[1:]
	if args[0] == "accounts" {
		if len(tail) == 0 {
			return nil, problem("invalid_arguments")
		}
		op, tail = tail[0], tail[1:]
	}
	var id int64
	switch {
	case op == "list" && len(tail) == 0:
	case op == "switch" && len(tail) == 1 && tail[0] == "--new":
	case (op == "switch" || op == "revoke") && len(tail) == 2 && tail[0] == "--account-id":
		var err error
		id, err = strconv.ParseInt(tail[1], 10, 64)
		if err != nil || id <= 0 {
			return nil, problem("invalid_arguments")
		}
	default:
		return nil, problem("invalid_arguments")
	}
	if os.MkdirAll(a.dir, 0700) != nil {
		return nil, storage
	}
	info, err := os.Lstat(a.dir)
	if err != nil || !info.IsDir() || !private(info) {
		return nil, storage
	}
	unlock, err := a.sessionLock(false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	active, err := a.load()
	if err != nil {
		return nil, err
	}
	if op == "list" {
		entries, err := os.ReadDir(a.dir)
		if err != nil {
			return nil, storage
		}
		saved := []result{}
		for _, entry := range entries {
			n, e := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(entry.Name(), "account-"), ".json"), 10, 64)
			if e != nil || n <= 0 || entry.Name() != a.slot(n).sessionFile {
				continue
			}
			archived, e := a.slot(n).load()
			if e != nil {
				return nil, e
			}
			saved = append(saved, result{"account_id": n, "expires_at": archived.Expires, "expired": archived.Expires <= time.Now().Unix()})
		}
		out := result{"site": a.site, "saved": saved, "active": active.Access != "" && active.Expires > time.Now().Unix()}
		if installation, e := a.installationID(false); e == nil && installation != "" {
			out["installation_id"] = installation
		}
		if active.Access != "" && active.Expires > time.Now().Unix() {
			if status, e := a.query("status", active); e == nil {
				out["active_account_id"] = status["account_id"]
			} else {
				out["active_verified"] = false
			}
		}
		return out, nil
	}
	dest := a.slot(id)
	if op == "revoke" {
		archived, e := dest.load()
		if e != nil {
			return nil, e
		}
		if archived.Refresh == "" {
			return result{"state": "not_saved"}, nil
		}
		if e = a.revoke(archived.Refresh); e != nil && e != invalid {
			return nil, e
		}
		if e = dest.clearSession(); e != nil {
			return nil, e
		}
		return result{"state": "revoked", "account_id": id}, nil
	}
	if active.Device != "" && active.Expires > time.Now().Unix() {
		if id == 0 {
			return active.handoff(), nil
		}
		return nil, problem("device_busy")
	}
	installation, err := a.installationID(true)
	if err != nil {
		return nil, err
	}
	var current int64
	if active.Access != "" && active.Expires > time.Now().Unix() {
		status, e := a.query("status", active)
		if e != nil && e != invalid && e != problem("expired_token") {
			return nil, e
		}
		if e == nil {
			current, _ = status["account_id"].(int64)
			if current <= 0 {
				return nil, protocol
			}
			if id == current {
				return status, nil
			}
			if _, e = os.Lstat(a.slot(current).path()); !errors.Is(e, os.ErrNotExist) {
				return nil, problem("account_slot_occupied")
			}
		}
	}
	var next session
	var out result
	if id > 0 {
		next, err = dest.load()
		if err != nil {
			return nil, err
		}
		if next.Access == "" || next.Expires <= time.Now().Unix() {
			return nil, problem("account_not_saved")
		}
		out, err = dest.query("status", next)
		if err != nil {
			return nil, err
		}
		if out["account_id"] != id {
			return nil, problem("device_changed")
		}
	} else {
		next, err = a.startPairing()
		if err != nil {
			return nil, err
		}
		out = next.handoff()
	}
	// Rename the current file, including any token rotation by query above.
	if current > 0 {
		if os.Rename(a.path(), a.slot(current).path()) != nil {
			if next.Device != "" {
				_ = a.revoke(next.Device)
			}
			return nil, storage
		}
	}
	if id > 0 {
		err = os.Rename(dest.path(), a.path())
	} else {
		err = a.save(next)
	}
	if err != nil {
		if next.Device != "" {
			_ = a.revoke(next.Device)
		}
		if current > 0 && os.Rename(a.slot(current).path(), a.path()) != nil {
			return nil, problem("recovery_required")
		}
		return nil, storage
	}
	out["previous_saved"] = current > 0
	out["installation_id"] = installation
	out["site"] = a.site
	return out, nil
}

// Random and site-local. This identifies an installation for the user only.
// It is never an account identifier, a grant, or a value sent to the server.
func (a app) installationID(create bool) (string, error) {
	path := filepath.Join(a.dir, "installation-id")
	b, st, e := readConfig(path)
	if e != nil {
		return "", e
	}
	if st == nil {
		if !create {
			return "", nil
		}
		var v [16]byte
		if _, e = rand.Read(v[:]); e != nil {
			return "", storage
		}
		b = []byte(hex.EncodeToString(v[:]))
		if e = commitConfig(path, nil, nil, b); e != nil {
			return "", e
		}
	}
	if !idPattern.Match(b) {
		return "", storage
	}
	return string(b), nil
}

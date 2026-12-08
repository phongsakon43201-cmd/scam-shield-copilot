package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

const (
	WaitlistIPLimit      = 5
	WaitlistContactLimit = 3
)

var (
	ErrInvalidWaitlistContact = errors.New("invalid waitlist contact")
	ErrWaitlistRateLimited    = errors.New("waitlist rate limit exceeded")
	thaiMobileLocal           = regexp.MustCompile(`^0[689][0-9]{8}$`)
	thaiMobileE164            = regexp.MustCompile(`^\+66[689][0-9]{8}$`)
	lineIDPattern             = regexp.MustCompile(`^[a-zA-Z0-9._-]{2,64}$`)
)

type WaitlistJoinResult struct {
	Status    string `json:"status" example:"joined"`
	Duplicate bool   `json:"duplicate" example:"false"`
}

type waitlistWindow struct {
	started time.Time
	count   int
}

// WaitlistService validates, normalizes, rate-limits and persists public waitlist contacts.
type WaitlistService struct {
	mu          sync.Mutex
	repo        repository.WaitlistRepository
	nowFn       func() time.Time
	ipWindows   map[string]waitlistWindow
	contactWins map[string]waitlistWindow
	lastCleanup time.Time
}

func NewWaitlistService(repo repository.WaitlistRepository, nowFn func() time.Time) *WaitlistService {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &WaitlistService{
		repo:        repo,
		nowFn:       nowFn,
		ipWindows:   make(map[string]waitlistWindow),
		contactWins: make(map[string]waitlistWindow),
	}
}

func (s *WaitlistService) Join(ctx context.Context, rawType, rawValue, note, ip string) (*WaitlistJoinResult, error) {
	kind := domain.WaitlistContactKind(strings.ToLower(strings.TrimSpace(rawType)))
	value, err := normalizeWaitlistContact(kind, rawValue)
	if err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 1000 {
		return nil, ErrInvalidWaitlistContact
	}
	if s.repo == nil {
		return nil, errors.New("waitlist repository is not configured")
	}

	now := s.nowFn().UTC()
	if !s.allowSubmission(now, strings.TrimSpace(ip), string(kind)+"\x00"+string(value)) {
		return nil, ErrWaitlistRateLimited
	}
	inserted, err := s.repo.CreateOnce(ctx, domain.WaitlistEntry{
		ContactType:  kind,
		ContactValue: value,
		Note:         note,
		CreatedAt:    now,
	})
	if err != nil {
		return nil, fmt.Errorf("save waitlist contact: %w", err)
	}
	return &WaitlistJoinResult{Status: "joined", Duplicate: !inserted}, nil
}

func normalizeWaitlistContact(kind domain.WaitlistContactKind, value string) (domain.WaitlistContactValue, error) {
	value = strings.TrimSpace(value)
	switch kind {
	case domain.WaitlistContactPhone:
		if thaiMobileLocal.MatchString(value) {
			return domain.WaitlistContactValue("+66" + value[1:]), nil
		}
		if thaiMobileE164.MatchString(value) {
			return domain.WaitlistContactValue(value), nil
		}
	case domain.WaitlistContactLine:
		if lineIDPattern.MatchString(value) {
			return domain.WaitlistContactValue(value), nil
		}
	case domain.WaitlistContactEmail:
		parsed, err := mail.ParseAddress(value)
		if err == nil && parsed.Address == value && strings.Contains(value, "@") {
			return domain.WaitlistContactValue(strings.ToLower(value)), nil
		}
	}
	return "", ErrInvalidWaitlistContact
}

func (s *WaitlistService) allowSubmission(now time.Time, ip, contact string) bool {
	if ip == "" {
		ip = "unknown"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastCleanup.IsZero() || now.Sub(s.lastCleanup) >= time.Minute {
		for key, window := range s.ipWindows {
			if !withinWaitlistWindow(now, window, time.Minute) {
				delete(s.ipWindows, key)
			}
		}
		for key, window := range s.contactWins {
			if !withinWaitlistWindow(now, window, time.Hour) {
				delete(s.contactWins, key)
			}
		}
		s.lastCleanup = now
	}
	if !withinWaitlistWindow(now, s.ipWindows[ip], time.Minute) {
		s.ipWindows[ip] = waitlistWindow{started: now}
	}
	if !withinWaitlistWindow(now, s.contactWins[contact], time.Hour) {
		s.contactWins[contact] = waitlistWindow{started: now}
	}
	ipWindow := s.ipWindows[ip]
	contactWindow := s.contactWins[contact]
	if ipWindow.count >= WaitlistIPLimit || contactWindow.count >= WaitlistContactLimit {
		return false
	}
	ipWindow.count++
	contactWindow.count++
	s.ipWindows[ip] = ipWindow
	s.contactWins[contact] = contactWindow
	return true
}

func withinWaitlistWindow(now time.Time, window waitlistWindow, duration time.Duration) bool {
	return !window.started.IsZero() && now.Sub(window.started) < duration && !now.Before(window.started)
}

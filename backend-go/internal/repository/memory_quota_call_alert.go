package repository

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"scam-shield-copilot/backend-go/internal/domain"
)

// MemoryFairUseQuotaRepository is a thread-safe in-memory FairUseQuota store.
type MemoryFairUseQuotaRepository struct {
	mu     sync.RWMutex
	quotas map[string]domain.FairUseQuota // key: guardianID + ":" + monthKey
}

// NewMemoryFairUseQuotaRepository initializes a new in-memory FairUseQuotaRepository.
func NewMemoryFairUseQuotaRepository() *MemoryFairUseQuotaRepository {
	return &MemoryFairUseQuotaRepository{
		quotas: make(map[string]domain.FairUseQuota),
	}
}

func quotaKey(guardianID, monthKey string) string {
	return guardianID + ":" + monthKey
}

func defaultQuota(guardianID, monthKey string) domain.FairUseQuota {
	return domain.FairUseQuota{
		GuardianID:      guardianID,
		MonthKey:        monthKey,
		LimitSeconds:    domain.DefaultFairUseLimitSeconds,
		UsedSeconds:     0,
		GraceMaxSeconds: domain.DefaultGraceMaxSeconds,
		UpdatedAt:       time.Now().UTC(),
	}
}

// GetOrCreate returns the household's monthly FairUseQuota, creating the default 25-min quota if absent.
func (r *MemoryFairUseQuotaRepository) GetOrCreate(_ context.Context, guardianID, monthKey string) (*domain.FairUseQuota, error) {
	key := quotaKey(guardianID, monthKey)
	r.mu.Lock()
	defer r.mu.Unlock()

	q, ok := r.quotas[key]
	if !ok {
		q = defaultQuota(guardianID, monthKey)
		r.quotas[key] = q
	}
	cp := q
	return &cp, nil
}

// AddUsageSeconds atomically increments used seconds and flags one-time 80% / 100% alert crossings.
func (r *MemoryFairUseQuotaRepository) AddUsageSeconds(_ context.Context, guardianID, monthKey string, deltaSec int) (*domain.FairUseQuota, bool, bool, error) {
	key := quotaKey(guardianID, monthKey)
	r.mu.Lock()
	defer r.mu.Unlock()

	q, ok := r.quotas[key]
	if !ok {
		q = defaultQuota(guardianID, monthKey)
	}
	if deltaSec > 0 {
		q.UsedSeconds += deltaSec
	}

	var crossed80, crossed100 bool
	threshold80 := (q.LimitSeconds * 80) / 100
	if !q.Alert80Sent && q.UsedSeconds >= threshold80 {
		q.Alert80Sent = true
		crossed80 = true
	}
	if !q.Alert100Sent && q.UsedSeconds >= q.LimitSeconds {
		q.Alert100Sent = true
		crossed100 = true
	}

	q.UpdatedAt = time.Now().UTC()
	r.quotas[key] = q
	cp := q
	return &cp, crossed80, crossed100, nil
}

// CreditSeconds increases the household's FairUseQuota limit (e.g., Stripe Plus upgrade or minute top-up).
func (r *MemoryFairUseQuotaRepository) CreditSeconds(_ context.Context, guardianID, monthKey string, addSec int) (*domain.FairUseQuota, error) {
	key := quotaKey(guardianID, monthKey)
	r.mu.Lock()
	defer r.mu.Unlock()

	q, ok := r.quotas[key]
	if !ok {
		q = defaultQuota(guardianID, monthKey)
	}
	if addSec > 0 {
		q.LimitSeconds += addSec
	}
	q.UpdatedAt = time.Now().UTC()
	r.quotas[key] = q
	cp := q
	return &cp, nil
}

// MemoryScreenedCallRepository is a thread-safe in-memory ScreenedCall store.
type MemoryScreenedCallRepository struct {
	mu    sync.RWMutex
	calls map[string]domain.ScreenedCall
}

// NewMemoryScreenedCallRepository initializes a new in-memory ScreenedCallRepository.
func NewMemoryScreenedCallRepository() *MemoryScreenedCallRepository {
	return &MemoryScreenedCallRepository{
		calls: make(map[string]domain.ScreenedCall),
	}
}

func cloneScreenedCall(c domain.ScreenedCall) domain.ScreenedCall {
	cp := c
	if len(c.MaskedTranscripts) > 0 {
		cp.MaskedTranscripts = make([]string, len(c.MaskedTranscripts))
		copy(cp.MaskedTranscripts, c.MaskedTranscripts)
	}
	if c.EndedAt != nil {
		ended := *c.EndedAt
		cp.EndedAt = &ended
	}
	return cp
}

// Create inserts a new ScreenedCall.
func (r *MemoryScreenedCallRepository) Create(_ context.Context, call domain.ScreenedCall) (*domain.ScreenedCall, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if call.ID == "" {
		call.ID = uuid.NewString()
	}
	if call.StartedAt.IsZero() {
		call.StartedAt = time.Now().UTC()
	}
	stored := cloneScreenedCall(call)
	r.calls[call.ID] = stored
	cp := cloneScreenedCall(stored)
	return &cp, nil
}

// GetByID fetches a ScreenedCall by ID.
func (r *MemoryScreenedCallRepository) GetByID(_ context.Context, callID string) (*domain.ScreenedCall, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	c, ok := r.calls[callID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := cloneScreenedCall(c)
	return &cp, nil
}

// Update persists modifications to an existing ScreenedCall.
func (r *MemoryScreenedCallRepository) Update(_ context.Context, call domain.ScreenedCall) (*domain.ScreenedCall, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.calls[call.ID]; !ok {
		return nil, domain.ErrNotFound
	}
	stored := cloneScreenedCall(call)
	r.calls[call.ID] = stored
	cp := cloneScreenedCall(stored)
	return &cp, nil
}

// ListAll returns a snapshot of all ScreenedCalls.
func (r *MemoryScreenedCallRepository) ListAll(_ context.Context) ([]domain.ScreenedCall, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]domain.ScreenedCall, 0, len(r.calls))
	for _, c := range r.calls {
		out = append(out, cloneScreenedCall(c))
	}
	return out, nil
}

// MemoryAlertQueue is a thread-safe in-memory SQS AlertQueue stub for tests and local runs.
type MemoryAlertQueue struct {
	mu       sync.RWMutex
	messages []domain.AlertMessage
}

// NewMemoryAlertQueue initializes a new in-memory AlertQueue.
func NewMemoryAlertQueue() *MemoryAlertQueue {
	return &MemoryAlertQueue{}
}

// EnqueueLINEAlert appends a LINE Push alert message.
func (q *MemoryAlertQueue) EnqueueLINEAlert(_ context.Context, msg domain.AlertMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()

	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	q.messages = append(q.messages, msg)
	return nil
}

// Messages returns a thread-safe snapshot of all enqueued LINE alerts.
func (q *MemoryAlertQueue) Messages() []domain.AlertMessage {
	q.mu.RLock()
	defer q.mu.RUnlock()

	cp := make([]domain.AlertMessage, len(q.messages))
	copy(cp, q.messages)
	return cp
}

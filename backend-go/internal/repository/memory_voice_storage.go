package repository

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"scam-shield-copilot/backend-go/internal/domain"
)

// MemoryVoiceProfileRepository is a thread-safe in-memory VoiceProfile store.
type MemoryVoiceProfileRepository struct {
	mu       sync.RWMutex
	profiles map[string]domain.VoiceProfile // keyed by guardianID
}

// NewMemoryVoiceProfileRepository initializes a new in-memory VoiceProfileRepository.
func NewMemoryVoiceProfileRepository() *MemoryVoiceProfileRepository {
	return &MemoryVoiceProfileRepository{
		profiles: make(map[string]domain.VoiceProfile),
	}
}

// Save upserts a Guardian's VoiceProfile.
func (r *MemoryVoiceProfileRepository) Save(_ context.Context, profile domain.VoiceProfile) (*domain.VoiceProfile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if profile.ID == "" {
		profile.ID = uuid.NewString()
	}
	if profile.CreatedAt.IsZero() {
		profile.CreatedAt = time.Now().UTC()
	}
	r.profiles[profile.GuardianID] = profile
	cp := profile
	return &cp, nil
}

// GetByGuardian retrieves a Guardian's VoiceProfile.
func (r *MemoryVoiceProfileRepository) GetByGuardian(_ context.Context, guardianID string) (*domain.VoiceProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.profiles[guardianID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := p
	return &cp, nil
}

// DeleteByGuardian permanently deletes a Guardian's VoiceProfile.
func (r *MemoryVoiceProfileRepository) DeleteByGuardian(_ context.Context, guardianID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.profiles[guardianID]; !ok {
		return domain.ErrNotFound
	}
	delete(r.profiles, guardianID)
	return nil
}

// MemoryVoiceProfileCache is a thread-safe in-memory Redis cache for guardian_id -> warning_mp3_key.
type MemoryVoiceProfileCache struct {
	mu      sync.RWMutex
	entries map[string]string
}

// NewMemoryVoiceProfileCache initializes a new in-memory VoiceProfileCache.
func NewMemoryVoiceProfileCache() *MemoryVoiceProfileCache {
	return &MemoryVoiceProfileCache{
		entries: make(map[string]string),
	}
}

// GetWarningMP3Key returns the cached warning .mp3 S3 key for a Guardian.
func (c *MemoryVoiceProfileCache) GetWarningMP3Key(_ context.Context, guardianID string) (string, bool, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	v, ok := c.entries[guardianID]
	return v, ok, nil
}

// SetWarningMP3Key writes guardian_id -> warning_mp3_key to cache.
func (c *MemoryVoiceProfileCache) SetWarningMP3Key(_ context.Context, guardianID, mp3Key string, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[guardianID] = mp3Key
	return nil
}

// DeleteVoiceProfile invalidates a Guardian's cached voice profile entry.
func (c *MemoryVoiceProfileCache) DeleteVoiceProfile(_ context.Context, guardianID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.entries, guardianID)
	return nil
}

// MemoryObjectStorage is a thread-safe in-memory S3 ObjectStorage implementation
// that records PutObject and DeleteObject operations for PDPA verification.
type MemoryObjectStorage struct {
	mu          sync.RWMutex
	objects     map[string][]byte
	putKeys     []string
	deletedKeys []string
}

// NewMemoryObjectStorage initializes a new in-memory ObjectStorage.
func NewMemoryObjectStorage() *MemoryObjectStorage {
	return &MemoryObjectStorage{
		objects: make(map[string][]byte),
	}
}

// PutObject stores bytes under key.
func (s *MemoryObjectStorage) PutObject(_ context.Context, key string, data []byte, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cp := make([]byte, len(data))
	copy(cp, data)
	s.objects[key] = cp
	s.putKeys = append(s.putKeys, key)
	return nil
}

// DeleteObject permanently removes key from storage.
func (s *MemoryObjectStorage) DeleteObject(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.objects, key)
	s.deletedKeys = append(s.deletedKeys, key)
	return nil
}

// Exists checks whether key currently exists in storage.
func (s *MemoryObjectStorage) Exists(_ context.Context, key string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.objects[key]
	return ok, nil
}

// PutKeys returns a snapshot of all keys ever uploaded to this storage.
func (s *MemoryObjectStorage) PutKeys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cp := make([]string, len(s.putKeys))
	copy(cp, s.putKeys)
	return cp
}

// StubAISynthesizer is a configurable FastAPI synthesis client stub.
type StubAISynthesizer struct {
	err error
}

// NewStubAISynthesizer creates a StubAISynthesizer that succeeds unless err != nil.
func NewStubAISynthesizer(err error) *StubAISynthesizer {
	return &StubAISynthesizer{err: err}
}

// SynthesizeWarningMP3 simulates FastAPI synthesizing a Thai warning .mp3 from the transient S3 sample.
func (s *StubAISynthesizer) SynthesizeWarningMP3(_ context.Context, _ string, _ string, _ string, _ []byte) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	return []byte("ID3\x03\x00\x00\x00\x00\x00\x00stub-warning-mp3-bytes"), nil
}

// HTTPFastAPISynthesizer calls the Python FastAPI service (`POST /ai/voice-profile/synthesize`).
type HTTPFastAPISynthesizer struct {
	baseURL string
	client  *http.Client
}

// NewHTTPFastAPISynthesizer creates an HTTP client adapter for FastAPI voice profile synthesis.
func NewHTTPFastAPISynthesizer(baseURL string, client *http.Client) *HTTPFastAPISynthesizer {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &HTTPFastAPISynthesizer{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  client,
	}
}

// SynthesizeWarningMP3 calls FastAPI POST /ai/voice-profile/synthesize and decodes audio_mp3_base64.
func (h *HTTPFastAPISynthesizer) SynthesizeWarningMP3(ctx context.Context, guardianID, sampleS3Key, warningText string, sampleAudio []byte) ([]byte, error) {
	samplePayload := sampleS3Key
	if len(sampleAudio) == 0 && strings.TrimSpace(samplePayload) == "" {
		samplePayload = "transient-voice-sample"
	}
	if len(sampleAudio) == 0 {
		sampleAudio = []byte(samplePayload)
	}

	bodyBytes, err := json.Marshal(map[string]any{
		"guardian_id":     guardianID,
		"consent_granted": true,
		"sample_base64":   base64.StdEncoding.EncodeToString(sampleAudio),
		"sample_s3_key":   sampleS3Key,
		"warning_text":    warningText,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/ai/voice-profile/synthesize", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("fastapi voice-profile/synthesize returned status %d", resp.StatusCode)
	}

	var apiResp struct {
		AudioMP3Base64 string `json:"audio_mp3_base64"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}
	if strings.TrimSpace(apiResp.AudioMP3Base64) == "" {
		return nil, fmt.Errorf("fastapi voice-profile/synthesize returned empty audio_mp3_base64")
	}
	return base64.StdEncoding.DecodeString(apiResp.AudioMP3Base64)
}

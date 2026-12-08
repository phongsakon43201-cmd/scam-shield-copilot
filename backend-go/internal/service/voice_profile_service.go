package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

const (
	// DefaultVoiceProfileCacheTTL is the Redis TTL for guardian_id -> warning_mp3_key.
	DefaultVoiceProfileCacheTTL = 1 * time.Hour

	// DefaultWarningText is used when a Guardian does not provide a custom Thai warning phrase.
	DefaultWarningText = "แม่ครับ วางสายก่อนนะครับ สายนี้น่าจะเป็นมิจฉาชีพ ห้ามโอนเงินเด็ดขาด"
)

// CreateVoiceProfileInput holds the Guardian's PDPA Section 26 consent and raw 30s audio sample.
type CreateVoiceProfileInput struct {
	GuardianID    string
	ConsentPDPA26 bool
	SampleAudio   []byte
	WarningText   string
}

// VoiceProfileService enforces PDPA Section 26 explicit consent, transient S3 upload +
// guaranteed immediate deletion of the raw 30s sample via defer, and Right to Erasure.
type VoiceProfileService struct {
	repo        repository.VoiceProfileRepository
	cache       repository.VoiceProfileCache
	storage     repository.ObjectStorage
	synthesizer repository.AISynthesizer
	cacheTTL    time.Duration
}

// NewVoiceProfileService constructs a VoiceProfileService.
func NewVoiceProfileService(
	repo repository.VoiceProfileRepository,
	cache repository.VoiceProfileCache,
	storage repository.ObjectStorage,
	synthesizer repository.AISynthesizer,
) *VoiceProfileService {
	return &VoiceProfileService{
		repo:        repo,
		cache:       cache,
		storage:     storage,
		synthesizer: synthesizer,
		cacheTTL:    DefaultVoiceProfileCacheTTL,
	}
}

// CreateVoiceProfile verifies explicit PDPA Section 26 consent, uploads the 30s sample transiently
// to S3, calls FastAPI synthesis, stores only the resulting warning .mp3 + metadata, and ALWAYS
// deletes the raw 30s sample from S3 immediately via defer (on both success and synthesis failure).
func (s *VoiceProfileService) CreateVoiceProfile(ctx context.Context, input CreateVoiceProfileInput) (created *domain.VoiceProfile, resultErr error) {
	if strings.TrimSpace(input.GuardianID) == "" {
		return nil, domain.ErrUnauthorized
	}
	if !input.ConsentPDPA26 {
		return nil, domain.ErrPDPA26ConsentRequired
	}
	if len(input.SampleAudio) == 0 {
		return nil, domain.ErrVoiceSampleRequired
	}

	warningText := strings.TrimSpace(input.WarningText)
	if warningText == "" {
		warningText = DefaultWarningText
	}

	// Upload raw 30s voice sample transiently to S3.
	sampleKey := fmt.Sprintf("transient-samples/%s/%s.wav", input.GuardianID, uuid.NewString())
	if err := s.storage.PutObject(ctx, sampleKey, input.SampleAudio, "audio/wav"); err != nil {
		return nil, fmt.Errorf("failed to upload transient sample: %w", err)
	}

	// PDPA Section 26 Zero Raw Sample Retention: ALWAYS delete the raw 30s sample immediately
	// upon synthesis completion or error.
	defer func() {
		if deleteErr := s.storage.DeleteObject(context.Background(), sampleKey); deleteErr != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("failed to delete transient sample from storage: %w", deleteErr))
		}
	}()

	// Call FastAPI voice synthesis client.
	mp3Bytes, err := s.synthesizer.SynthesizeWarningMP3(ctx, input.GuardianID, sampleKey, warningText, input.SampleAudio)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrVoiceSynthesisFailed, err)
	}

	mp3Key := fmt.Sprintf("voice-profiles/%s/warning.mp3", input.GuardianID)
	if err := s.storage.PutObject(ctx, mp3Key, mp3Bytes, "audio/mpeg"); err != nil {
		return nil, fmt.Errorf("failed to store synthesized warning mp3: %w", err)
	}

	now := time.Now().UTC()
	profile, err := s.repo.Save(ctx, domain.VoiceProfile{
		GuardianID:        input.GuardianID,
		ConsentPDPA26:     true,
		ConsentRecordedAt: &now,
		WarningMP3Key:     mp3Key,
		Status:            "READY",
		CreatedAt:         now,
	})
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		if err := s.cache.SetWarningMP3Key(ctx, input.GuardianID, mp3Key, s.cacheTTL); err != nil {
			return profile, fmt.Errorf("failed to cache voice profile: %w", err)
		}
	}

	return profile, nil
}

// EraseVoiceProfile permanently deletes the Guardian's VoiceProfile metadata, Redis cache entry,
// and synthesized warning .mp3 object from S3 (PDPA Right to Erasure).
func (s *VoiceProfileService) EraseVoiceProfile(ctx context.Context, guardianID string) error {
	if strings.TrimSpace(guardianID) == "" {
		return domain.ErrUnauthorized
	}

	profile, err := s.repo.GetByGuardian(ctx, guardianID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrNotFound
		}
		return err
	}

	if profile.WarningMP3Key != "" && s.storage != nil {
		if err := s.storage.DeleteObject(ctx, profile.WarningMP3Key); err != nil {
			return fmt.Errorf("failed to delete warning mp3 from storage: %w", err)
		}
	}

	if err := s.repo.DeleteByGuardian(ctx, guardianID); err != nil {
		return err
	}

	if s.cache != nil {
		if err := s.cache.DeleteVoiceProfile(ctx, guardianID); err != nil {
			return fmt.Errorf("failed to invalidate voice profile cache: %w", err)
		}
	}

	return nil
}

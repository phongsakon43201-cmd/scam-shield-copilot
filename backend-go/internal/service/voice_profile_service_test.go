package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
)

type failingVoiceCache struct{ deleteErr error }

func (f failingVoiceCache) GetWarningMP3Key(context.Context, string) (string, bool, error) {
	return "", false, nil
}
func (f failingVoiceCache) SetWarningMP3Key(context.Context, string, string, time.Duration) error {
	return nil
}
func (f failingVoiceCache) DeleteVoiceProfile(context.Context, string) error { return f.deleteErr }

type failingDeleteStorage struct {
	repository.ObjectStorage
	deleteErr error
}

func (f failingDeleteStorage) DeleteObject(context.Context, string) error { return f.deleteErr }

func TestEraseVoiceProfilePropagatesCacheInvalidationError(t *testing.T) {
	ctx := context.Background()
	repo := repository.NewMemoryVoiceProfileRepository()
	if _, err := repo.Save(ctx, domain.VoiceProfile{GuardianID: "guardian-1", WarningMP3Key: "warning.mp3"}); err != nil {
		t.Fatal(err)
	}
	want := errors.New("redis unavailable")
	svc := NewVoiceProfileService(repo, failingVoiceCache{deleteErr: want}, repository.NewMemoryObjectStorage(), repository.NewStubAISynthesizer(nil))
	err := svc.EraseVoiceProfile(ctx, "guardian-1")
	if !errors.Is(err, want) || !strings.Contains(err.Error(), "cache") {
		t.Fatalf("expected cache deletion error to propagate, got %v", err)
	}
}

func TestCreateVoiceProfilePropagatesTransientSampleDeletionError(t *testing.T) {
	want := errors.New("s3 delete unavailable")
	storage := failingDeleteStorage{ObjectStorage: repository.NewMemoryObjectStorage(), deleteErr: want}
	svc := NewVoiceProfileService(repository.NewMemoryVoiceProfileRepository(), nil, storage, repository.NewStubAISynthesizer(nil))
	_, err := svc.CreateVoiceProfile(context.Background(), CreateVoiceProfileInput{GuardianID: "guardian-1", ConsentPDPA26: true, SampleAudio: []byte("sample")})
	if !errors.Is(err, want) || !strings.Contains(err.Error(), "transient sample") {
		t.Fatalf("expected transient sample deletion error to propagate, got %v", err)
	}
}

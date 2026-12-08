package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"scam-shield-copilot/backend-go/internal/app"
	"scam-shield-copilot/backend-go/internal/domain"
	"scam-shield-copilot/backend-go/internal/repository"
	"scam-shield-copilot/backend-go/internal/service"
)

type lineProfileCache struct {
	values  map[string]string
	deletes int
}

func (c *lineProfileCache) Get(_ context.Context, k string) (string, error) {
	v, ok := c.values[k]
	if !ok {
		return "", repository.ErrCacheMiss
	}
	return v, nil
}
func (c *lineProfileCache) Set(_ context.Context, k, v string, _ time.Duration) error {
	if c.values == nil {
		c.values = map[string]string{}
	}
	c.values[k] = v
	return nil
}
func (c *lineProfileCache) SetNX(ctx context.Context, k, v string, ttl time.Duration) (bool, error) {
	if _, ok := c.values[k]; ok {
		return false, nil
	}
	return true, c.Set(ctx, k, v, ttl)
}
func (c *lineProfileCache) Del(_ context.Context, keys ...string) error {
	c.deletes++
	for _, k := range keys {
		delete(c.values, k)
	}
	return nil
}

func TestGuardianLineProfileBindingPersistsRecipientForPushResolution(t *testing.T) {
	guardians := repository.NewMemoryGuardianRepository()
	guardian, err := guardians.GetOrCreateByPhone(context.Background(), "+66812345678")
	if err != nil {
		t.Fatal(err)
	}
	cache := &lineProfileCache{}
	cachedGuardians := repository.NewRedisGuardianRepository(cache, guardians)
	if _, err := cachedGuardians.GetByID(context.Background(), guardian.ID); err != nil {
		t.Fatal(err)
	}
	fiberApp := app.NewApp(app.Config{JWTSecret: testJWTSecret, GuardianRepo: cachedGuardians})
	token := mustSignToken(t, guardian.ID, time.Hour)
	req := httptest.NewRequest(http.MethodPut, "/v1/guardian/line-profile", bytes.NewBufferString(`{"line_user_id":"Uguardian123"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := fiberApp.Test(req, -1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var body struct {
		LineUserID string `json:"line_user_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	stored, err := guardians.GetByID(context.Background(), guardian.ID)
	if err != nil {
		t.Fatal(err)
	}
	if body.LineUserID != "Uguardian123" || stored.LineUserID != body.LineUserID {
		t.Fatalf("Guardian LINE recipient was not persisted: response=%q stored=%q", body.LineUserID, stored.LineUserID)
	}
	if cache.deletes != 1 {
		t.Fatalf("expected Guardian cache invalidation, got %d DEL calls", cache.deletes)
	}
	var pushedTo string
	lineServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			To string `json:"to"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		pushedTo = payload.To
		w.WriteHeader(http.StatusOK)
	}))
	defer lineServer.Close()
	delivery := service.NewAlertDeliveryService(cachedGuardians, repository.NewLinePushClient("token", lineServer.URL, lineServer.Client()), nil)
	if err := delivery.ProcessAlert(context.Background(), domain.AlertMessage{Type: domain.AlertTypeCriticalRisk, GuardianID: guardian.ID, Message: "risk alert"}); err != nil {
		t.Fatal(err)
	}
	if pushedTo != "Uguardian123" {
		t.Fatalf("expected LINE push to persisted profile %q, got %q", "Uguardian123", pushedTo)
	}
}

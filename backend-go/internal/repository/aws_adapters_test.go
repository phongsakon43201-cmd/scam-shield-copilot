package repository

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"scam-shield-copilot/backend-go/internal/domain"
)

func TestS3AdapterPutAndDeleteUseConfiguredEndpoint(t *testing.T) {
	var puts, deletes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/bucket/voice-profiles/guardian/warning.mp3") {
			t.Errorf("unexpected S3 path %s", r.URL.Path)
		}
		switch r.Method {
		case http.MethodPut:
			puts.Add(1)
			data, _ := io.ReadAll(r.Body)
			if string(data) != "audio" {
				t.Errorf("unexpected body %q", data)
			}
		case http.MethodDelete:
			deletes.Add(1)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cfg := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("local", "local", "")}
	c := s3.NewFromConfig(cfg, func(o *s3.Options) { o.BaseEndpoint = aws.String(srv.URL); o.UsePathStyle = true })
	store := NewAWSS3ObjectStorage(c, "bucket")
	if err := store.PutObject(context.Background(), "voice-profiles/guardian/warning.mp3", []byte("audio"), "audio/mpeg"); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteObject(context.Background(), "voice-profiles/guardian/warning.mp3"); err != nil {
		t.Fatal(err)
	}
	if puts.Load() != 1 || deletes.Load() != 1 {
		t.Fatalf("put/delete counts %d/%d", puts.Load(), deletes.Load())
	}
}

func TestSQSProducerUsesConfiguredEndpoint(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var request struct {
			MessageBody string `json:"MessageBody"`
		}
		_ = json.Unmarshal(body, &request)
		got = request.MessageBody
		w.Header().Set("Content-Type", "application/x-amz-json-1.0")
		_, _ = io.WriteString(w, `{"MessageId":"id"}`)
	}))
	defer srv.Close()
	cfg := aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("local", "local", "")}
	c := sqs.NewFromConfig(cfg, func(o *sqs.Options) { o.BaseEndpoint = aws.String(srv.URL) })
	msg := domain.AlertMessage{Type: domain.AlertTypeHighRisk, GuardianID: "g", CallID: "c", Message: "alert"}
	if err := NewAWSSQSAlertQueue(c, srv.URL+"/queue").EnqueueLINEAlert(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	var decoded domain.AlertMessage
	if err := json.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.CallID != "c" {
		t.Fatalf("unexpected queued message %#v", decoded)
	}
}

func TestLinePushUsesBearerAndExpectedPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/bot/message/push" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer channel-token" {
			t.Errorf("missing bearer auth")
		}
		body, _ := io.ReadAll(r.Body)
		var v struct {
			To       string `json:"to"`
			Messages []struct {
				Text string `json:"text"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(body, &v); err != nil {
			t.Error(err)
		}
		if v.To != "U123" || len(v.Messages) != 1 || v.Messages[0].Text != "scam warning" {
			t.Errorf("unexpected payload %s", body)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if err := NewLinePushClient("channel-token", srv.URL, nil).Push(context.Background(), "U123", "scam warning"); err != nil {
		t.Fatal(err)
	}
}

type fakeSQS struct {
	deleted      int
	receiveCalls int
}

func (f *fakeSQS) SendMessage(context.Context, *sqs.SendMessageInput, ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	return &sqs.SendMessageOutput{}, nil
}
func (f *fakeSQS) ReceiveMessage(ctx context.Context, _ *sqs.ReceiveMessageInput, _ ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	f.receiveCalls++
	if f.receiveCalls > 1 {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return &sqs.ReceiveMessageOutput{}, nil
}
func (f *fakeSQS) DeleteMessage(context.Context, *sqs.DeleteMessageInput, ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error) {
	f.deleted++
	return &sqs.DeleteMessageOutput{}, nil
}

type fakeGuardianLookup struct{}

func (fakeGuardianLookup) GetByID(context.Context, string) (*domain.Guardian, error) {
	return &domain.Guardian{ID: "g", LineUserID: "U123"}, nil
}

func TestSQSWorkerConsumesAlertIdempotentlyAndStopsOnCancel(t *testing.T) {
	var pushes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { pushes.Add(1); w.WriteHeader(http.StatusOK) }))
	defer srv.Close()
	f := &fakeSQS{}
	w := NewSQSAlertWorker(f, "queue", fakeGuardianLookup{}, NewLinePushClient("token", srv.URL, nil))
	body, _ := json.Marshal(domain.AlertMessage{Type: domain.AlertTypeCriticalRisk, GuardianID: "g", CallID: "c", Message: "alert"})
	message := types.Message{Body: aws.String(string(body)), ReceiptHandle: aws.String("receipt")}
	if err := w.process(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if err := w.process(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if pushes.Load() != 1 || f.deleted != 2 {
		t.Fatalf("pushes/deletes=%d/%d", pushes.Load(), f.deleted)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}

package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"scam-shield-copilot/backend-go/internal/domain"
)

type S3ObjectAPI interface {
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
}

type AWSS3ObjectStorage struct {
	client S3ObjectAPI
	bucket string
}

func NewAWSS3ObjectStorage(client S3ObjectAPI, bucket string) *AWSS3ObjectStorage {
	return &AWSS3ObjectStorage{client: client, bucket: bucket}
}

func (s *AWSS3ObjectStorage) PutObject(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String(contentType)})
	return err
}
func (s *AWSS3ObjectStorage) DeleteObject(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	return err
}
func (s *AWSS3ObjectStorage) Exists(ctx context.Context, key string) (bool, error) {
	_, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		var notFound interface{ HTTPStatusCode() int }
		if errors.As(err, &notFound) && notFound.HTTPStatusCode() == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

type SQSAPI interface {
	SendMessage(context.Context, *sqs.SendMessageInput, ...func(*sqs.Options)) (*sqs.SendMessageOutput, error)
	ReceiveMessage(context.Context, *sqs.ReceiveMessageInput, ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(context.Context, *sqs.DeleteMessageInput, ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
}

type AWSSQSAlertQueue struct {
	client   SQSAPI
	queueURL string
}

func NewAWSSQSAlertQueue(client SQSAPI, queueURL string) *AWSSQSAlertQueue {
	return &AWSSQSAlertQueue{client: client, queueURL: queueURL}
}
func (q *AWSSQSAlertQueue) EnqueueLINEAlert(ctx context.Context, msg domain.AlertMessage) error {
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = q.client.SendMessage(ctx, &sqs.SendMessageInput{QueueUrl: aws.String(q.queueURL), MessageBody: aws.String(string(body))})
	return err
}

type LinePushClient struct {
	token, baseURL string
	http           *http.Client
}

func NewLinePushClient(token, baseURL string, client *http.Client) *LinePushClient {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.line.me"
	}
	return &LinePushClient{token: token, baseURL: strings.TrimRight(baseURL, "/"), http: client}
}
func (c *LinePushClient) Push(ctx context.Context, lineUserID, message string) error {
	if strings.TrimSpace(c.token) == "" {
		return errors.New("LINE_CHANNEL_ACCESS_TOKEN is required")
	}
	body, err := json.Marshal(map[string]any{"to": lineUserID, "messages": []any{map[string]string{"type": "text", "text": message}}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v2/bot/message/push", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("LINE push returned status %d", resp.StatusCode)
	}
	return nil
}

type LineRecipientRepository interface {
	GetByID(context.Context, string) (*domain.Guardian, error)
}

// SQSAlertWorker consumes at-least-once alert jobs and pushes each logical alert once per process.
type SQSAlertWorker struct {
	client    SQSAPI
	queueURL  string
	guardians LineRecipientRepository
	line      *LinePushClient
	mu        sync.Mutex
	processed map[string]struct{}
}

func NewSQSAlertWorker(client SQSAPI, queueURL string, guardians LineRecipientRepository, line *LinePushClient) *SQSAlertWorker {
	return &SQSAlertWorker{client: client, queueURL: queueURL, guardians: guardians, line: line, processed: make(map[string]struct{})}
}
func alertIdempotencyKey(msg domain.AlertMessage) string {
	return fmt.Sprintf("%s:%s:%s:%d:%d", msg.Type, msg.GuardianID, msg.CallID, msg.UsedSeconds, msg.LimitSeconds)
}
func (w *SQSAlertWorker) process(ctx context.Context, raw types.Message) error {
	var msg domain.AlertMessage
	if err := json.Unmarshal([]byte(aws.ToString(raw.Body)), &msg); err != nil {
		return err
	}
	key := alertIdempotencyKey(msg)
	w.mu.Lock()
	_, done := w.processed[key]
	w.mu.Unlock()
	if !done {
		guardian, err := w.guardians.GetByID(ctx, msg.GuardianID)
		if err != nil {
			return err
		}
		if guardian.LineUserID == "" {
			return errors.New("Guardian has no LINE recipient")
		}
		if err := w.line.Push(ctx, guardian.LineUserID, msg.Message); err != nil {
			return err
		}
		w.mu.Lock()
		w.processed[key] = struct{}{}
		w.mu.Unlock()
	}
	_, err := w.client.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: aws.String(w.queueURL), ReceiptHandle: raw.ReceiptHandle})
	return err
}
func (w *SQSAlertWorker) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return nil
		}
		out, err := w.client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{QueueUrl: aws.String(w.queueURL), MaxNumberOfMessages: 10, WaitTimeSeconds: 10})
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		for _, msg := range out.Messages {
			if err := w.process(ctx, msg); err != nil && ctx.Err() == nil {
				continue
			}
		}
	}
}

func NewAWSConfig(ctx context.Context, region, endpoint string) (aws.Config, error) {
	if region == "" {
		region = "ap-southeast-1"
	}
	options := []func(*config.LoadOptions) error{
		config.WithRegion(region),
	}
	if endpoint = strings.TrimSpace(endpoint); endpoint != "" {
		options = append(options, config.WithBaseEndpoint(endpoint))
		options = append(options, config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("local", "local", "")))
	}
	return config.LoadDefaultConfig(ctx, options...)
}

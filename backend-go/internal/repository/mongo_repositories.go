package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"scam-shield-copilot/backend-go/internal/domain"
)

func mongoQueryContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 5*time.Second)
}

type MongoGuardianRepository struct{ coll *mongo.Collection }

func NewMongoGuardianRepository(coll *mongo.Collection) *MongoGuardianRepository {
	return &MongoGuardianRepository{coll: coll}
}
func (r *MongoGuardianRepository) GetOrCreateByPhone(ctx context.Context, phone string) (*domain.Guardian, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var g domain.Guardian
	err := r.coll.FindOneAndUpdate(c, bson.M{"phone_e164": phone}, bson.M{"$setOnInsert": bson.M{"_id": "guardian-" + uuid.NewString(), "phone_e164": phone, "display_name": phone, "created_at": time.Now().UTC()}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&g)
	if mongo.IsDuplicateKeyError(err) {
		err = r.coll.FindOne(c, bson.M{"phone_e164": phone}).Decode(&g)
	}
	return &g, err
}
func (r *MongoGuardianRepository) GetByID(ctx context.Context, id string) (*domain.Guardian, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var g domain.Guardian
	err := r.coll.FindOne(c, bson.M{"_id": id}).Decode(&g)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, domain.ErrNotFound
	}
	return &g, err
}
func (r *MongoGuardianRepository) MarkRealPaidConverted(ctx context.Context, id string) error {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	_, err := r.coll.UpdateOne(c, bson.M{"_id": id}, bson.M{"$set": bson.M{"real_paid_converted": true}, "$setOnInsert": bson.M{"created_at": time.Now().UTC()}}, options.Update().SetUpsert(true))
	return err
}
func (r *MongoGuardianRepository) UpdateLineUserID(ctx context.Context, id, lineUserID string) error {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	res, err := r.coll.UpdateOne(c, bson.M{"_id": id}, bson.M{"$set": bson.M{"line_user_id": lineUserID}})
	if err == nil && res.MatchedCount == 0 {
		return domain.ErrNotFound
	}
	return err
}
func (r *MongoGuardianRepository) IsRealPaidConverted(ctx context.Context, id string) (bool, error) {
	g, err := r.GetByID(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return g.RealPaidConverted, nil
}
func (r *MongoGuardianRepository) ListAll(ctx context.Context) ([]domain.Guardian, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	cur, err := r.coll.Find(c, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(c)
	out := []domain.Guardian{}
	err = cur.All(c, &out)
	return out, err
}

type MongoVoiceProfileRepository struct{ coll *mongo.Collection }

func NewMongoVoiceProfileRepository(coll *mongo.Collection) *MongoVoiceProfileRepository {
	return &MongoVoiceProfileRepository{coll: coll}
}
func (r *MongoVoiceProfileRepository) Save(ctx context.Context, p domain.VoiceProfile) (*domain.VoiceProfile, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	_, err := r.coll.ReplaceOne(c, bson.M{"guardian_id": p.GuardianID}, p, options.Replace().SetUpsert(true))
	if err != nil {
		return nil, err
	}
	return &p, nil
}
func (r *MongoVoiceProfileRepository) GetByGuardian(ctx context.Context, id string) (*domain.VoiceProfile, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var p domain.VoiceProfile
	err := r.coll.FindOne(c, bson.M{"guardian_id": id}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, domain.ErrNotFound
	}
	return &p, err
}
func (r *MongoVoiceProfileRepository) DeleteByGuardian(ctx context.Context, id string) error {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	res, err := r.coll.DeleteOne(c, bson.M{"guardian_id": id})
	if err == nil && res.DeletedCount == 0 {
		return domain.ErrNotFound
	}
	return err
}

type MongoScreenedCallRepository struct{ coll *mongo.Collection }

func NewMongoScreenedCallRepository(coll *mongo.Collection) *MongoScreenedCallRepository {
	return &MongoScreenedCallRepository{coll: coll}
}
func (r *MongoScreenedCallRepository) Create(ctx context.Context, v domain.ScreenedCall) (*domain.ScreenedCall, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	if v.ID == "" {
		v.ID = uuid.NewString()
	}
	if v.StartedAt.IsZero() {
		v.StartedAt = time.Now().UTC()
	}
	_, err := r.coll.InsertOne(c, v)
	return &v, err
}
func (r *MongoScreenedCallRepository) GetByID(ctx context.Context, id string) (*domain.ScreenedCall, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var v domain.ScreenedCall
	err := r.coll.FindOne(c, bson.M{"_id": id}).Decode(&v)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, domain.ErrNotFound
	}
	return &v, err
}
func (r *MongoScreenedCallRepository) Update(ctx context.Context, v domain.ScreenedCall) (*domain.ScreenedCall, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	res, err := r.coll.ReplaceOne(c, bson.M{"_id": v.ID}, v)
	if err == nil && res.MatchedCount == 0 {
		return nil, domain.ErrNotFound
	}
	return &v, err
}
func (r *MongoScreenedCallRepository) ListAll(ctx context.Context) ([]domain.ScreenedCall, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	cur, err := r.coll.Find(c, bson.M{})
	if err != nil {
		return nil, err
	}
	defer cur.Close(c)
	out := []domain.ScreenedCall{}
	err = cur.All(c, &out)
	return out, err
}

type MongoStripeEventRepository struct{ coll *mongo.Collection }

func NewMongoStripeEventRepository(coll *mongo.Collection) *MongoStripeEventRepository {
	return &MongoStripeEventRepository{coll: coll}
}
func (r *MongoStripeEventRepository) RecordOnce(ctx context.Context, id, typ, guardian string) (bool, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	_, err := r.coll.InsertOne(c, bson.M{"_id": id, "event_type": typ, "guardian_id": guardian, "processed_at": time.Now().UTC()})
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}
	return err == nil, err
}

type MongoOTPRepository struct{ coll *mongo.Collection }

func NewMongoOTPRepository(coll *mongo.Collection) *MongoOTPRepository {
	return &MongoOTPRepository{coll: coll}
}
func (r *MongoOTPRepository) Get(ctx context.Context, phone string) (*domain.OTPChallenge, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var v domain.OTPChallenge
	err := r.coll.FindOne(c, bson.M{"_id": phone}).Decode(&v)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, domain.ErrNotFound
	}
	if err == nil && !time.Now().Before(v.ExpiresAt) && !time.Now().Before(v.ResendAllowedAt) {
		_ = r.Delete(ctx, phone)
		return nil, domain.ErrNotFound
	}
	return &v, err
}
func (r *MongoOTPRepository) Save(ctx context.Context, v domain.OTPChallenge) error {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	_, err := r.coll.ReplaceOne(c, bson.M{"_id": v.PhoneE164}, v, options.Replace().SetUpsert(true))
	return err
}
func (r *MongoOTPRepository) Delete(ctx context.Context, phone string) error {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	_, err := r.coll.DeleteOne(c, bson.M{"_id": phone})
	return err
}

type MongoFairUseQuotaRepository struct{ coll *mongo.Collection }

func NewMongoFairUseQuotaRepository(coll *mongo.Collection) *MongoFairUseQuotaRepository {
	return &MongoFairUseQuotaRepository{coll: coll}
}
func (r *MongoFairUseQuotaRepository) GetOrCreate(ctx context.Context, id, month string) (*domain.FairUseQuota, error) {
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	def := defaultQuota(id, month)
	var q domain.FairUseQuota
	err := r.coll.FindOneAndUpdate(c, bson.M{"guardian_id": id, "month_key": month}, bson.M{"$setOnInsert": def}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&q)
	return &q, err
}
func (r *MongoFairUseQuotaRepository) AddUsageSeconds(ctx context.Context, id, month string, delta int) (*domain.FairUseQuota, bool, bool, error) {
	q, err := r.GetOrCreate(ctx, id, month)
	if err != nil {
		return nil, false, false, err
	}
	now := time.Now().UTC()
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var out domain.FairUseQuota
	err = r.coll.FindOneAndUpdate(c, bson.M{"guardian_id": id, "month_key": month}, bson.M{"$inc": bson.M{"used_seconds": max(delta, 0)}, "$set": bson.M{"updated_at": now}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&out)
	if err != nil {
		return nil, false, false, err
	}
	crossed80, crossed100 := false, false
	if out.UsedSeconds >= out.LimitSeconds*80/100 && !q.Alert80Sent {
		c2, cancel2 := mongoQueryContext(ctx)
		res, updateErr := r.coll.UpdateOne(c2, bson.M{"guardian_id": id, "month_key": month, "alert_80_sent": bson.M{"$ne": true}, "used_seconds": bson.M{"$gte": out.LimitSeconds * 80 / 100}}, bson.M{"$set": bson.M{"alert_80_sent": true}})
		cancel2()
		crossed80 = updateErr == nil && res.ModifiedCount == 1
	}
	if out.UsedSeconds >= out.LimitSeconds && !q.Alert100Sent {
		c2, cancel2 := mongoQueryContext(ctx)
		res, updateErr := r.coll.UpdateOne(c2, bson.M{"guardian_id": id, "month_key": month, "alert_100_sent": bson.M{"$ne": true}, "used_seconds": bson.M{"$gte": out.LimitSeconds}}, bson.M{"$set": bson.M{"alert_100_sent": true}})
		cancel2()
		crossed100 = updateErr == nil && res.ModifiedCount == 1
	}
	return &out, crossed80, crossed100, nil
}
func (r *MongoFairUseQuotaRepository) CreditSeconds(ctx context.Context, id, month string, add int) (*domain.FairUseQuota, error) {
	_, err := r.GetOrCreate(ctx, id, month)
	if err != nil {
		return nil, err
	}
	c, cancel := mongoQueryContext(ctx)
	defer cancel()
	var q domain.FairUseQuota
	err = r.coll.FindOneAndUpdate(c, bson.M{"guardian_id": id, "month_key": month}, bson.M{"$inc": bson.M{"limit_seconds": max(add, 0)}, "$set": bson.M{"updated_at": time.Now().UTC()}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&q)
	return &q, err
}

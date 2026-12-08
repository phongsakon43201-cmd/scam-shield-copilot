package domain

import (
	"encoding/json"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func TestWaitlistEntryKeepsContactSerializationContract(t *testing.T) {
	entry := WaitlistEntry{
		ContactType:  WaitlistContactEmail,
		ContactValue: WaitlistContactValue("pilot@example.com"),
		CreatedAt:    time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}

	jsonBytes, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var jsonFields map[string]any
	if err := json.Unmarshal(jsonBytes, &jsonFields); err != nil {
		t.Fatal(err)
	}
	if jsonFields["contact_type"] != "email" || jsonFields["contact_value"] != "pilot@example.com" {
		t.Fatalf("JSON contact fields = %#v, want existing string fields", jsonFields)
	}

	bsonBytes, err := bson.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	var bsonFields bson.M
	if err := bson.Unmarshal(bsonBytes, &bsonFields); err != nil {
		t.Fatal(err)
	}
	if bsonFields["contact_type"] != "email" || bsonFields["contact_value"] != "pilot@example.com" {
		t.Fatalf("BSON contact fields = %#v, want existing string fields", bsonFields)
	}
}

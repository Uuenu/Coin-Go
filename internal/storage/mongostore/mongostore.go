// Package mongostore is the MongoDB-backed storage.Store.
//
// All chats share one "transactions" collection, indexed by
// (chat_id, created_at) so per-chat range queries stay fast.
package mongostore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/Uuenu/Coin-Go/internal/ledger"
	"github.com/Uuenu/Coin-Go/internal/storage"
)

const collection = "transactions"

type Store struct {
	client *mongo.Client
	coll   *mongo.Collection
}

var _ storage.Store = (*Store)(nil)

type document struct {
	ID        bson.ObjectID `bson:"_id,omitempty"`
	ChatID    int64         `bson:"chat_id"`
	Kind      string        `bson:"kind"`
	Amount    int64         `bson:"amount"`
	Category  string        `bson:"category"`
	Note      string        `bson:"note,omitempty"`
	CreatedAt time.Time     `bson:"created_at"`
}

// newestFirst gives a stable order even for entries in the same millisecond.
var newestFirst = bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}

// Open connects, verifies the connection and makes sure indexes exist.
func Open(ctx context.Context, uri, database string) (*Store, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("mongo: connect: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("mongo: ping: %w", err)
	}

	coll := client.Database(database).Collection(collection)
	_, err = coll.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "chat_id", Value: 1}, {Key: "created_at", Value: -1}},
	})
	if err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("mongo: create index: %w", err)
	}
	return &Store{client: client, coll: coll}, nil
}

func (s *Store) Add(ctx context.Context, tx *ledger.Transaction) error {
	doc := document{
		ID:        bson.NewObjectID(),
		ChatID:    tx.ChatID,
		Kind:      string(tx.Kind),
		Amount:    tx.Amount,
		Category:  tx.Category,
		Note:      tx.Note,
		CreatedAt: tx.CreatedAt.UTC(),
	}
	if _, err := s.coll.InsertOne(ctx, doc); err != nil {
		return fmt.Errorf("mongo: insert: %w", err)
	}
	tx.ID = doc.ID.Hex()
	return nil
}

func (s *Store) Get(ctx context.Context, chatID int64, id string) (ledger.Transaction, error) {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return ledger.Transaction{}, storage.ErrNotFound
	}
	return s.findOne(ctx, bson.D{{Key: "_id", Value: oid}, {Key: "chat_id", Value: chatID}}, nil)
}

func (s *Store) Delete(ctx context.Context, chatID int64, id string) error {
	oid, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return storage.ErrNotFound
	}
	res, err := s.coll.DeleteOne(ctx, bson.D{{Key: "_id", Value: oid}, {Key: "chat_id", Value: chatID}})
	if err != nil {
		return fmt.Errorf("mongo: delete: %w", err)
	}
	if res.DeletedCount == 0 {
		return storage.ErrNotFound
	}
	return nil
}

func (s *Store) Last(ctx context.Context, chatID int64) (ledger.Transaction, error) {
	return s.findOne(ctx, bson.D{{Key: "chat_id", Value: chatID}}, newestFirst)
}

func (s *Store) Recent(ctx context.Context, chatID int64, limit int) ([]ledger.Transaction, error) {
	opts := options.Find().SetSort(newestFirst).SetLimit(int64(limit))
	return s.find(ctx, bson.D{{Key: "chat_id", Value: chatID}}, opts)
}

func (s *Store) Between(ctx context.Context, chatID int64, from, to time.Time) ([]ledger.Transaction, error) {
	filter := bson.D{{Key: "chat_id", Value: chatID}}
	rng := bson.D{}
	if !from.IsZero() {
		rng = append(rng, bson.E{Key: "$gte", Value: from.UTC()})
	}
	if !to.IsZero() {
		rng = append(rng, bson.E{Key: "$lt", Value: to.UTC()})
	}
	if len(rng) > 0 {
		filter = append(filter, bson.E{Key: "created_at", Value: rng})
	}
	opts := options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "_id", Value: 1}})
	return s.find(ctx, filter, opts)
}

func (s *Store) Close(ctx context.Context) error {
	return s.client.Disconnect(ctx)
}

func (s *Store) findOne(ctx context.Context, filter, sort bson.D) (ledger.Transaction, error) {
	opts := options.FindOne()
	if sort != nil {
		opts.SetSort(sort)
	}
	var doc document
	err := s.coll.FindOne(ctx, filter, opts).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ledger.Transaction{}, storage.ErrNotFound
	}
	if err != nil {
		return ledger.Transaction{}, fmt.Errorf("mongo: find: %w", err)
	}
	return doc.transaction(), nil
}

func (s *Store) find(ctx context.Context, filter bson.D, opts *options.FindOptionsBuilder) ([]ledger.Transaction, error) {
	cur, err := s.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, fmt.Errorf("mongo: find: %w", err)
	}
	var docs []document
	if err := cur.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("mongo: read cursor: %w", err)
	}
	out := make([]ledger.Transaction, len(docs))
	for i, d := range docs {
		out[i] = d.transaction()
	}
	return out, nil
}

func (d document) transaction() ledger.Transaction {
	return ledger.Transaction{
		ID:        d.ID.Hex(),
		ChatID:    d.ChatID,
		Kind:      ledger.Kind(d.Kind),
		Amount:    d.Amount,
		Category:  d.Category,
		Note:      d.Note,
		CreatedAt: d.CreatedAt,
	}
}

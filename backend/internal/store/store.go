// Package store is the permanent record, kept in MongoDB.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/AFTAN18/trustflo/backend/internal/model"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("already exists")
)

type Store struct {
	client *mongo.Client
	users  *mongo.Collection
	polls  *mongo.Collection
	votes  *mongo.Collection
}

func Open(ctx context.Context, uri, database string) (*Store, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetTimeout(10 * time.Second))
	if err != nil {
		return nil, fmt.Errorf("connect to MongoDB: %w", err)
	}
	db := client.Database(database)
	s := &Store{
		client: client,
		users:  db.Collection("users"),
		polls:  db.Collection("polls"),
		votes:  db.Collection("votes"),
	}
	if err := s.createIndexes(ctx); err != nil {
		_ = client.Disconnect(ctx)
		return nil, fmt.Errorf("create MongoDB indexes: %w", err)
	}
	return s, nil
}

func (s *Store) createIndexes(ctx context.Context) error {
	unique := func(keys bson.D) mongo.IndexModel {
		return mongo.IndexModel{Keys: keys, Options: options.Index().SetUnique(true)}
	}
	expiry := mongo.IndexModel{
		Keys:    bson.D{{Key: "expiresAt", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(0),
	}

	if _, err := s.users.Indexes().CreateOne(ctx, unique(bson.D{{Key: "email", Value: 1}})); err != nil {
		return err
	}
	if _, err := s.polls.Indexes().CreateMany(ctx, []mongo.IndexModel{
		unique(bson.D{{Key: "slug", Value: 1}}),
		{Keys: bson.D{{Key: "ownerId", Value: 1}, {Key: "createdAt", Value: -1}}},
		expiry,
	}); err != nil {
		return err
	}
	// This index is what stops double voting, even for simultaneous requests.
	_, err := s.votes.Indexes().CreateMany(ctx, []mongo.IndexModel{
		unique(bson.D{{Key: "pollId", Value: 1}, {Key: "voterHash", Value: 1}}),
		expiry,
	})
	return err
}

func (s *Store) Ping(ctx context.Context) error  { return s.client.Ping(ctx, nil) }
func (s *Store) Close(ctx context.Context) error { return s.client.Disconnect(ctx) }

func (s *Store) CreateUser(ctx context.Context, u model.User) error {
	_, err := s.users.InsertOne(ctx, u)
	return translate(err)
}

func (s *Store) UserByEmail(ctx context.Context, email string) (model.User, error) {
	var u model.User
	err := s.users.FindOne(ctx, bson.M{"email": email}).Decode(&u)
	return u, translate(err)
}

func (s *Store) UserByID(ctx context.Context, id bson.ObjectID) (model.User, error) {
	var u model.User
	err := s.users.FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	return u, translate(err)
}

func (s *Store) CreatePoll(ctx context.Context, p model.Poll) error {
	_, err := s.polls.InsertOne(ctx, p)
	return translate(err)
}

func (s *Store) PollByID(ctx context.Context, id bson.ObjectID) (model.Poll, error) {
	var p model.Poll
	err := s.polls.FindOne(ctx, bson.M{"_id": id}).Decode(&p)
	return p, translate(err)
}

func (s *Store) PollBySlug(ctx context.Context, slug string) (model.Poll, error) {
	var p model.Poll
	err := s.polls.FindOne(ctx, bson.M{"slug": slug}).Decode(&p)
	return p, translate(err)
}

func (s *Store) PollsByOwner(ctx context.Context, owner bson.ObjectID) ([]model.Poll, error) {
	cur, err := s.polls.Find(ctx, bson.M{"ownerId": owner},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(100))
	if err != nil {
		return nil, err
	}
	polls := []model.Poll{}
	return polls, cur.All(ctx, &polls)
}

// OpenPolls lists real polls that may still be receiving votes.
func (s *Store) OpenPolls(ctx context.Context) ([]model.Poll, error) {
	cur, err := s.polls.Find(ctx, bson.M{"closed": false, "demo": false},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(200))
	if err != nil {
		return nil, err
	}
	polls := []model.Poll{}
	return polls, cur.All(ctx, &polls)
}

// ClosePoll closes a poll only if it belongs to owner.
func (s *Store) ClosePoll(ctx context.Context, id, owner bson.ObjectID) error {
	res, err := s.polls.UpdateOne(ctx,
		bson.M{"_id": id, "ownerId": owner}, bson.M{"$set": bson.M{"closed": true}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePoll removes a poll and its votes, only if it belongs to owner.
func (s *Store) DeletePoll(ctx context.Context, id, owner bson.ObjectID) error {
	res, err := s.polls.DeleteOne(ctx, bson.M{"_id": id, "ownerId": owner})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	_, err = s.votes.DeleteMany(ctx, bson.M{"pollId": id})
	return err
}

func (s *Store) CreateVote(ctx context.Context, v model.Vote) error {
	_, err := s.votes.InsertOne(ctx, v)
	return translate(err)
}

func (s *Store) VoteByVoter(ctx context.Context, poll bson.ObjectID, voterHash string) (model.Vote, error) {
	var v model.Vote
	err := s.votes.FindOne(ctx, bson.M{"pollId": poll, "voterHash": voterHash}).Decode(&v)
	return v, translate(err)
}

// FinishVote saves a guess, or a skip when guess is nil. It works once per vote,
// so nobody can change their guess after seeing the results.
func (s *Store) FinishVote(ctx context.Context, id bson.ObjectID, guess *int) error {
	set := bson.M{"done": true}
	if guess != nil {
		set["guess"] = *guess
	}
	res, err := s.votes.UpdateOne(ctx, bson.M{"_id": id, "done": false}, bson.M{"$set": set})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrDuplicate
	}
	return nil
}

func (s *Store) VotesByPoll(ctx context.Context, poll bson.ObjectID) ([]model.Vote, error) {
	cur, err := s.votes.Find(ctx, bson.M{"pollId": poll},
		options.Find().SetProjection(bson.M{"optionId": 1, "guess": 1}))
	if err != nil {
		return nil, err
	}
	votes := []model.Vote{}
	return votes, cur.All(ctx, &votes)
}

func translate(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, mongo.ErrNoDocuments):
		return ErrNotFound
	case mongo.IsDuplicateKeyError(err):
		return ErrDuplicate
	default:
		return err
	}
}

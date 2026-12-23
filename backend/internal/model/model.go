// Package model holds the records shared by the rest of the backend.
package model

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type User struct {
	ID           bson.ObjectID `bson:"_id"`
	Name         string        `bson:"name"`
	Email        string        `bson:"email"`
	PasswordHash []byte        `bson:"passwordHash"`
	CreatedAt    time.Time     `bson:"createdAt"`
}

type Option struct {
	ID   string `bson:"id" json:"id"`
	Text string `bson:"text" json:"text"`
}

type Poll struct {
	ID        bson.ObjectID `bson:"_id"`
	Slug      string        `bson:"slug"`
	OwnerID   bson.ObjectID `bson:"ownerId,omitempty"`
	Question  string        `bson:"question"`
	Options   []Option      `bson:"options"`
	Closed    bool          `bson:"closed"`
	ClosesAt  *time.Time    `bson:"closesAt,omitempty"`
	Demo      bool          `bson:"demo"`
	CreatedAt time.Time     `bson:"createdAt"`
	// ExpiresAt is set only on demo polls. MongoDB removes them after it passes.
	ExpiresAt *time.Time `bson:"expiresAt,omitempty"`
}

// IsClosed reports whether the poll has stopped accepting votes.
func (p Poll) IsClosed(now time.Time) bool {
	return p.Closed || (p.ClosesAt != nil && !now.Before(*p.ClosesAt))
}

func (p Poll) HasOption(id string) bool {
	for _, o := range p.Options {
		if o.ID == id {
			return true
		}
	}
	return false
}

type Vote struct {
	ID        bson.ObjectID `bson:"_id"`
	PollID    bson.ObjectID `bson:"pollId"`
	VoterHash string        `bson:"voterHash"`
	OptionID  string        `bson:"optionId"`
	// Guess is the voter's estimate, 0-100, of how many people agree with them.
	Guess *int `bson:"guess,omitempty"`
	// Done means the voter has guessed or chosen to skip.
	Done      bool       `bson:"done"`
	CreatedAt time.Time  `bson:"createdAt"`
	ExpiresAt *time.Time `bson:"expiresAt,omitempty"`
}

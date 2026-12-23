package core

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tethrtv/tethr/internal/store"
)

var ErrSignUpsFull = errors.New("today's sign-up places have gone")

const signUpDay = 24 * time.Hour

const (
	SignUpsOpen       = "open"
	SignUpsFull       = "full"
	SignUpsInviteOnly = "invite_only"
)

type SignUpRules struct {
	InviteOnly bool
	PerDay     int
}

func (r SignUpRules) Invites() bool {
	return r.InviteOnly || r.PerDay > 0
}

type SignUpState struct {
	Status    string
	Invites   bool
	ReopensAt time.Time
}

func SignUpsNow(ctx context.Context, db *pgxpool.Pool, rules SignUpRules) (SignUpState, error) {
	state := SignUpState{Status: SignUpsOpen, Invites: rules.Invites()}
	if rules.InviteOnly {
		state.Status = SignUpsInviteOnly
		return state, nil
	}
	if rules.PerDay <= 0 {
		return state, nil
	}
	reopens, full, err := placesGone(ctx, store.New(db), rules.PerDay)
	if full {
		state.Status = SignUpsFull
		state.ReopensAt = reopens
	}
	return state, err
}

func placesGone(ctx context.Context, q *store.Queries, perDay int) (time.Time, bool, error) {
	last, err := q.SignUpTakingLastPlace(ctx, store.SignUpTakingLastPlaceParams{Since: time.Now().Add(-signUpDay), Places: int32(perDay)})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return last.Add(signUpDay), true, nil
}

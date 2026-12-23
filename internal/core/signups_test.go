package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tethrtv/tethr/internal/dbtest"
)

func TestSignUpsPerDay(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	rules := SignUpRules{PerDay: 2}
	join := func(name, invite string) error {
		_, err := StartSignUp(ctx, db, SignUp{Email: name + "@example.com", Name: name, Username: name, Invite: invite}, rules)
		return err
	}
	invite := func() string {
		t.Helper()
		code, err := CreateInvite(ctx, db, "")
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	state := func() SignUpState {
		t.Helper()
		s, err := SignUpsNow(ctx, db, rules)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	madeAt := func(name string) time.Time {
		t.Helper()
		var at time.Time
		if err := db.QueryRow(ctx, `SELECT created_at FROM accounts WHERE email = $1`, name+"@example.com").Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	if s := state(); s.Status != SignUpsOpen || !s.Invites {
		t.Errorf("before anyone joins = %+v, want open with invites", s)
	}
	if err := join("first", "NOPE-NOPE"); err != nil {
		t.Fatalf("made-up invite while there are places = %v", err)
	}
	if err := join("invited", invite()); err != nil {
		t.Fatalf("with an invite = %v", err)
	}
	if s := state(); s.Status != SignUpsOpen {
		t.Errorf("an invited account used a place: %+v", s)
	}
	if err := join("second", ""); err != nil {
		t.Fatal(err)
	}

	if err := join("third", ""); !errors.Is(err, ErrSignUpsFull) {
		t.Errorf("on a full day = %v, want ErrSignUpsFull", err)
	}
	if err := join("first", ""); !errors.Is(err, ErrSignUpsFull) {
		t.Errorf("an address with an account on a full day = %v, want ErrSignUpsFull", err)
	}
	if err := join("typo", "NOPE-NOPE"); !errors.Is(err, ErrInvalidInvite) {
		t.Errorf("made-up invite on a full day = %v, want ErrInvalidInvite", err)
	}
	if err := join("late", invite()); err != nil {
		t.Errorf("with an invite on a full day = %v", err)
	}
	s := state()
	if want := madeAt("first").Add(24 * time.Hour); s.Status != SignUpsFull || !s.ReopensAt.Equal(want) {
		t.Errorf("full day = %+v, want full until %s", s, want)
	}

	if _, err := db.Exec(ctx, `UPDATE accounts SET created_at = now() - interval '25 hours' WHERE email = 'first@example.com'`); err != nil {
		t.Fatal(err)
	}
	if s := state(); s.Status != SignUpsOpen || !s.ReopensAt.IsZero() {
		t.Errorf("a day after the first sign-up = %+v, want open", s)
	}
	if err := join("third", ""); err != nil {
		t.Errorf("once a place is free = %v", err)
	}
	s = state()
	if want := madeAt("second").Add(24 * time.Hour); s.Status != SignUpsFull || !s.ReopensAt.Equal(want) {
		t.Errorf("full again = %+v, want full until %s", s, want)
	}
}

func TestSignUpsNowWithoutALimit(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	tests := []struct {
		name  string
		rules SignUpRules
		want  SignUpState
	}{
		{"anyone", SignUpRules{}, SignUpState{Status: SignUpsOpen}},
		{"invite-only", SignUpRules{InviteOnly: true}, SignUpState{Status: SignUpsInviteOnly, Invites: true}},
		{"invite-only wins over a limit", SignUpRules{InviteOnly: true, PerDay: 1}, SignUpState{Status: SignUpsInviteOnly, Invites: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SignUpsNow(ctx, db, tt.rules)
			if err != nil || got != tt.want {
				t.Errorf("= %+v, %v, want %+v", got, err, tt.want)
			}
		})
	}
}

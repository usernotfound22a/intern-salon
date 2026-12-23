package main

import (
	"context"
	"errors"

	"seve/internal/catalog"
	"seve/internal/identity"
	"seve/internal/scheduling"
)

type catalogAuth struct {
	accounts *identity.Service
}

func (a catalogAuth) Current(ctx context.Context, token string) (catalog.Actor, error) {
	account, err := a.accounts.Current(ctx, token)
	if err != nil {
		if errors.Is(err, identity.ErrUnauthenticated) {
			return catalog.Actor{}, catalog.ErrUnauthenticated
		}
		return catalog.Actor{}, err
	}
	return catalog.Actor{AccountID: account.ID(), Email: account.Email()}, nil
}

type schedulingAuth struct {
	accounts *identity.Service
}

func (a schedulingAuth) Current(ctx context.Context, token string) (scheduling.Actor, error) {
	account, err := a.accounts.Current(ctx, token)
	if err != nil {
		if errors.Is(err, identity.ErrUnauthenticated) {
			return scheduling.Actor{}, scheduling.ErrUnauthenticated
		}
		return scheduling.Actor{}, err
	}
	return scheduling.Actor{AccountID: account.ID(), Email: account.Email(), Name: account.Name(), Phone: account.Phone()}, nil
}

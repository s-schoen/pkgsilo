package database

import (
	"context"
)

// Transactor runs functions in a transaction that travels in their context, so that a service can run several
// repositories, its own or other features', in one commit without seeing SQL. A repository takes part when it
// takes its querier from the context with QuerierFrom.
type Transactor interface {
	// Run runs fn in a transaction. It begins one, or joins the one already in ctx, whose outer Run commits
	// or rolls back, and passes fn a context that holds it. A Run that began the transaction commits it if fn
	// returns nil and rolls it back otherwise. Run returns fn's error unchanged.
	//
	// fn runs its queries with the context it's passed, one after another: a transaction is one connection,
	// which runs no queries concurrently.
	Run(ctx context.Context, fn func(ctx context.Context) error) error
}

// txKey is the context key of the transaction that Transactor.Run puts into the context.
type txKey struct{}

// PostgresTransactor is the Transactor of a connection pool, such as a *sqlx.DB.
type PostgresTransactor struct {
	db Querier
}

var _ Transactor = (*PostgresTransactor)(nil)

// NewPostgresTransactor returns a PostgresTransactor that begins its transactions on db, which must begin
// transactions, as a *sqlx.DB does; see InTx.
func NewPostgresTransactor(db Querier) *PostgresTransactor {
	return &PostgresTransactor{db: db}
}

// Run runs fn in a transaction, as Transactor.Run describes. A transaction it begins is InTx's, with its span
// (see InTx).
func (t *PostgresTransactor) Run(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(Querier); ok {
		return fn(ctx)
	}

	return InTx(ctx, t.db, func(ctx context.Context, tx Querier) error {
		return fn(context.WithValue(ctx, txKey{}, tx))
	})
}

// QuerierFrom returns the transaction in ctx that Transactor.Run put there, or fallback, the repository's
// pool, if ctx holds none. A repository calls it for each query, so that it takes part in the transaction of
// its caller's Run and behaves as on its own outside one.
func QuerierFrom(ctx context.Context, fallback Querier) Querier {
	if tx, ok := ctx.Value(txKey{}).(Querier); ok {
		return tx
	}

	return fallback
}

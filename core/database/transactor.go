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
	// returns nil and rolls it back otherwise, and then runs the hooks that AfterCommit or AfterRollback
	// registered. Run returns fn's error unchanged, or the commit's.
	//
	// fn runs its queries with the context it's passed, one after another: a transaction is one connection,
	// which runs no queries concurrently.
	Run(ctx context.Context, fn func(ctx context.Context) error) error
	// AfterCommit registers fn to run once the transaction in ctx has committed, such as deleting the files
	// of rows that it deleted, which must stay while the rows may still come back. Outside a transaction,
	// there's nothing to wait for, so it runs fn at once.
	AfterCommit(ctx context.Context, fn func(ctx context.Context))
	// AfterRollback registers fn to run once the transaction in ctx has rolled back, or failed to commit,
	// such as discarding the files written for rows that are gone with it. Outside a transaction, nothing
	// rolls back, so it never runs fn.
	AfterRollback(ctx context.Context, fn func(ctx context.Context))
}

// txKey is the context key of the transaction that Transactor.Run puts into the context.
type txKey struct{}

// transaction is what Transactor.Run puts into the context: the querier of the transaction and the hooks to
// run once it ends.
type transaction struct {
	querier                    Querier
	afterCommit, afterRollback []func(ctx context.Context)
}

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
// (see InTx). The hooks run in registration order, after the transaction's span ended, with ctx without its
// cancellation, so that a canceled request still cleans up.
func (t *PostgresTransactor) Run(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*transaction); ok {
		return fn(ctx)
	}

	var current *transaction
	err := InTx(ctx, t.db, func(txCtx context.Context, tx Querier) error {
		current = &transaction{querier: tx}
		return fn(context.WithValue(txCtx, txKey{}, current))
	})
	if current == nil {
		// The transaction didn't begin, so fn registered nothing.
		return err
	}

	hooks := current.afterCommit
	if err != nil {
		hooks = current.afterRollback
	}
	hookCtx := context.WithoutCancel(ctx)
	for _, hook := range hooks {
		hook(hookCtx)
	}

	return err
}

// AfterCommit registers fn to run once the transaction in ctx has committed, as Transactor.AfterCommit
// describes.
func (*PostgresTransactor) AfterCommit(ctx context.Context, fn func(ctx context.Context)) {
	tx, ok := ctx.Value(txKey{}).(*transaction)
	if !ok {
		fn(ctx)
		return
	}
	tx.afterCommit = append(tx.afterCommit, fn)
}

// AfterRollback registers fn to run once the transaction in ctx has rolled back, as Transactor.AfterRollback
// describes.
func (*PostgresTransactor) AfterRollback(ctx context.Context, fn func(ctx context.Context)) {
	if tx, ok := ctx.Value(txKey{}).(*transaction); ok {
		tx.afterRollback = append(tx.afterRollback, fn)
	}
}

// QuerierFrom returns the transaction in ctx that Transactor.Run put there, or fallback, the repository's
// pool, if ctx holds none. A repository calls it for each query, so that it takes part in the transaction of
// its caller's Run and behaves as on its own outside one.
func QuerierFrom(ctx context.Context, fallback Querier) Querier {
	if tx, ok := ctx.Value(txKey{}).(*transaction); ok {
		return tx.querier
	}

	return fallback
}

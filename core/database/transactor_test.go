package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"

	"pkgsilo/core/database"
	"pkgsilo/test/databasetest"
	"pkgsilo/test/telemetrytest"
)

// scratchRepository is a repository of the scratch table that takes its querier from the context, as the
// repositories of the features do.
type scratchRepository struct {
	db    database.Querier
	table string
}

// insert inserts a row into the repository's table.
func (r scratchRepository) insert(ctx context.Context) error {
	_, err := database.QuerierFrom(ctx, r.db).ExecContext(ctx, `INSERT INTO `+r.table+` (n) VALUES (1)`)
	return err
}

// newScratchRepositories creates the tables first and second on a new database and returns a repository of
// each, and the database.
func newScratchRepositories(t *testing.T) (first, second scratchRepository, db *sqlx.DB) {
	t.Helper()
	db = databasetest.New(t)
	for _, table := range []string{"first", "second"} {
		_, err := db.ExecContext(t.Context(), `CREATE TABLE `+table+` (n int NOT NULL)`)
		require.NoError(t, err)
	}

	return scratchRepository{db: db, table: "first"}, scratchRepository{db: db, table: "second"}, db
}

// countTable returns the number of rows in the table.
func countTable(t *testing.T, q database.Querier, table string) int {
	t.Helper()
	var count int
	require.NoError(t, q.GetContext(t.Context(), &count, `SELECT count(*) FROM `+table))
	return count
}

func TestTransactor_Commits(t *testing.T) {
	t.Parallel()
	first, _, db := newScratchRepositories(t)

	err := database.NewPostgresTransactor(db).Run(t.Context(), first.insert)

	require.NoError(t, err)
	assert.Equal(t, 1, countTable(t, db, "first"))
}

func TestTransactor_RollsBackOnError(t *testing.T) {
	t.Parallel()
	first, _, db := newScratchRepositories(t)
	errFailed := errors.New("failed")

	err := database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		return errFailed
	})

	require.ErrorIs(t, err, errFailed)
	assert.Equal(t, 0, countTable(t, db, "first"))
}

// TestTransactor_RepositoriesCommitTogether checks that two repositories in one Run commit together, and
// that nothing is visible outside the transaction before the commit.
func TestTransactor_RepositoriesCommitTogether(t *testing.T) {
	t.Parallel()
	first, second, db := newScratchRepositories(t)

	err := database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		require.NoError(t, second.insert(ctx))
		assert.Equal(t, 0, countTable(t, db, "first"), "nothing may commit before Run does")
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, 1, countTable(t, db, "first"))
	assert.Equal(t, 1, countTable(t, db, "second"))
}

// TestTransactor_RepositoriesRollBackTogether checks that a failing second repository takes the first one's
// write with it.
func TestTransactor_RepositoriesRollBackTogether(t *testing.T) {
	t.Parallel()
	first, _, db := newScratchRepositories(t)
	missing := scratchRepository{db: db, table: "missing"}

	err := database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		return missing.insert(ctx)
	})

	require.Error(t, err)
	assert.Equal(t, 0, countTable(t, db, "first"))
}

// TestTransactor_NestedRunJoins checks that a Run inside another joins its transaction: the inner one commits
// nothing, and the outer one's rollback takes the inner one's writes with it.
func TestTransactor_NestedRunJoins(t *testing.T) {
	t.Parallel()
	first, second, db := newScratchRepositories(t)
	transactor := database.NewPostgresTransactor(db)
	errFailed := errors.New("failed")

	err := transactor.Run(t.Context(), func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		require.NoError(t, transactor.Run(ctx, second.insert))
		assert.Equal(t, 0, countTable(t, db, "second"), "the inner Run may not commit")
		return errFailed
	})

	require.ErrorIs(t, err, errFailed)
	assert.Equal(t, 0, countTable(t, db, "first"))
	assert.Equal(t, 0, countTable(t, db, "second"))
}

// TestTransactor_NestedRunError checks that an inner Run returns its error unchanged and leaves the outer
// transaction to its owner.
func TestTransactor_NestedRunError(t *testing.T) {
	t.Parallel()
	first, _, db := newScratchRepositories(t)
	transactor := database.NewPostgresTransactor(db)
	errFailed := errors.New("failed")

	err := transactor.Run(t.Context(), func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		innerErr := transactor.Run(ctx, func(context.Context) error { return errFailed })
		require.ErrorIs(t, innerErr, errFailed)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, 1, countTable(t, db, "first"))
}

// TestQuerierFrom_OutsideRun checks that a repository outside Run uses its pool, so that it behaves as
// before.
func TestQuerierFrom_OutsideRun(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)

	assert.Same(t, db, database.QuerierFrom(t.Context(), db))
}

// TestQuerierFrom_InRun checks that a repository inside Run gets the transaction instead of its pool.
func TestQuerierFrom_InRun(t *testing.T) {
	t.Parallel()
	db := databasetest.New(t)

	require.NoError(t, database.NewPostgresTransactor(db).Run(t.Context(), func(ctx context.Context) error {
		assert.IsType(t, &sqlx.Tx{}, database.QuerierFrom(ctx, db))
		return nil
	}))
}

// TestTransactor_Span checks that Run's transaction has InTx's span, under which the queries of both
// repositories nest, and that a nested Run adds none.
func TestTransactor_Span(t *testing.T) {
	t.Parallel()
	rec := telemetrytest.New(t)
	db := databasetest.NewWithProviders(t, rec.MeterProvider(), rec.TracerProvider())
	for _, table := range []string{"first", "second"} {
		_, err := db.ExecContext(t.Context(), `CREATE TABLE `+table+` (n int NOT NULL)`)
		require.NoError(t, err)
	}
	first := scratchRepository{db: db, table: "first"}
	second := scratchRepository{db: db, table: "second"}
	transactor := database.NewPostgresTransactor(db)

	ctx, parent := startParent(t, rec)
	err := transactor.Run(ctx, func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		return transactor.Run(ctx, second.insert)
	})
	parent.End()
	require.NoError(t, err)

	spans := rec.Spans()
	tx := transactionSpan(t, spans)
	assert.Equal(t, parent.SpanContext().SpanID(), tx.Parent().SpanID())
	assert.Equal(t, []attribute.KeyValue{attribute.String("pkgsilo.database.transaction.outcome", "commit")},
		tx.Attributes())
	assert.Equal(t, []string{"BEGIN", "INSERT", "INSERT", "COMMIT"}, childNames(spans, tx.SpanContext()))
}

// TestTransactor_AfterCommit checks that the hooks of a committed transaction run after the commit, in order,
// those of a nested Run included, and that the rollback hooks don't.
func TestTransactor_AfterCommit(t *testing.T) {
	t.Parallel()
	first, _, db := newScratchRepositories(t)
	transactor := database.NewPostgresTransactor(db)
	var ran []string

	err := transactor.Run(t.Context(), func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		transactor.AfterCommit(ctx, func(context.Context) {
			assert.Equal(t, 1, countTable(t, db, "first"), "a hook runs after the commit")
			ran = append(ran, "outer")
		})
		transactor.AfterRollback(ctx, func(context.Context) { ran = append(ran, "rollback") })
		return transactor.Run(ctx, func(ctx context.Context) error {
			transactor.AfterCommit(ctx, func(context.Context) { ran = append(ran, "inner") })
			assert.Empty(t, ran, "no hook runs before the commit")
			return nil
		})
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"outer", "inner"}, ran)
}

// TestTransactor_AfterRollback checks that the rollback hooks of a failed transaction run, and the commit hooks
// don't.
func TestTransactor_AfterRollback(t *testing.T) {
	t.Parallel()
	first, _, db := newScratchRepositories(t)
	transactor := database.NewPostgresTransactor(db)
	errFailed := errors.New("failed")
	var ran []string

	err := transactor.Run(t.Context(), func(ctx context.Context) error {
		require.NoError(t, first.insert(ctx))
		transactor.AfterCommit(ctx, func(context.Context) { ran = append(ran, "commit") })
		transactor.AfterRollback(ctx, func(context.Context) {
			assert.Equal(t, 0, countTable(t, db, "first"), "a hook runs after the rollback")
			ran = append(ran, "rollback")
		})
		return errFailed
	})

	require.ErrorIs(t, err, errFailed)
	assert.Equal(t, []string{"rollback"}, ran)
}

// TestTransactor_HooksSurviveCancellation checks that the hooks run with a context that isn't canceled with the
// request's, so that a canceled request still cleans up.
func TestTransactor_HooksSurviveCancellation(t *testing.T) {
	t.Parallel()
	_, _, db := newScratchRepositories(t)
	transactor := database.NewPostgresTransactor(db)
	ctx, cancel := context.WithCancel(t.Context())
	var hookErr error

	err := transactor.Run(ctx, func(ctx context.Context) error {
		transactor.AfterRollback(ctx, func(ctx context.Context) { hookErr = ctx.Err() })
		cancel()
		return ctx.Err()
	})

	require.ErrorIs(t, err, context.Canceled)
	assert.NoError(t, hookErr)
}

// TestTransactor_HooksOutsideRun checks that outside a transaction a commit hook runs at once, and a rollback
// hook never.
func TestTransactor_HooksOutsideRun(t *testing.T) {
	t.Parallel()
	transactor := database.NewPostgresTransactor(databasetest.New(t))
	var ran []string

	transactor.AfterCommit(t.Context(), func(context.Context) { ran = append(ran, "commit") })
	transactor.AfterRollback(t.Context(), func(context.Context) { ran = append(ran, "rollback") })

	assert.Equal(t, []string{"commit"}, ran)
}

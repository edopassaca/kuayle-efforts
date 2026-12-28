package repository

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestBaselineTransactionCommitRollback(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set")
	}
	db := isolatedPrivacyDatabase(t, databaseURL)

	for _, test := range []struct {
		name   string
		commit bool
	}{
		{name: "commit persists", commit: true},
		{name: "rollback does not persist"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			id := uuid.New()
			tx, err := db.BeginTxx(ctx, nil)
			require.NoError(t, err)
			t.Cleanup(func() {
				if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
					t.Errorf("clean up baseline transaction: %v", err)
				}
			})
			_, err = tx.ExecContext(ctx, `INSERT INTO users(id,email,name,password_hash) VALUES($1,$2,'Baseline','not-a-login-hash')`, id, id.String()+"@baseline.test.invalid")
			require.NoError(t, err)

			var visible bool
			require.NoError(t, tx.GetContext(ctx, &visible, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, id))
			require.True(t, visible, "the transaction sees its own write")
			require.NoError(t, db.GetContext(ctx, &visible, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, id))
			require.False(t, visible, "an uncommitted write must not be visible outside the transaction")

			if test.commit {
				require.NoError(t, tx.Commit())
			} else {
				require.NoError(t, tx.Rollback())
			}
			require.NoError(t, db.GetContext(ctx, &visible, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, id))
			require.Equal(t, test.commit, visible)
		})
	}
}

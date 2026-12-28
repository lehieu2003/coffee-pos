package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/lehieu2003/coffee-pos/server/internal/platform/db"
	"github.com/lehieu2003/coffee-pos/server/internal/platform/dbtest"
)

const insertMark = "INSERT INTO marks (n) VALUES (1)"

// Mất câu trả lời của commit thì dữ liệu có thể đã ghi, nên lỗi không được trông như lỗi "chắc chắn chưa ghi".
func TestInTxReportsUnclearCommit(t *testing.T) {
	t.Parallel()
	for name, how := range map[string]dbtest.LostCommit{"mất kết nối": dbtest.CommitDisconnects, "hết giờ": dbtest.CommitHangs} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pool := dbtest.New(t)
			mustExec(t, pool, "CREATE TABLE marks (n int)")
			faulty, fault := dbtest.WithCommitFault(t, pool)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			fault.Arm(how)
			err := db.InTx(ctx, faulty, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, insertMark)
				return err
			})
			if !errors.Is(err, db.ErrCommitUnclear) {
				t.Errorf("lỗi = %v, cần ErrCommitUnclear", err)
			}
			if db.IsUnavailable(err) || errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("lỗi %v bị coi là chưa ghi", err)
			}
			if n := queryInt(t, pool, "SELECT count(*) FROM marks"); n != 1 {
				t.Errorf("có %d dòng, test cần commit đã xong", n)
			}
		})
	}
}

// PostgreSQL tắt lúc commit: câu trả lời lớp 57 không nói được transaction đã ghi hay chưa.
func TestInTxReportsUnclearOnShutdown(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	err := db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		var pid int
		if err := tx.QueryRow(t.Context(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
			return err
		}
		mustExec(t, pool, "SELECT pg_terminate_backend($1, 5000)", pid)
		return nil
	})
	if !errors.Is(err, db.ErrCommitUnclear) || db.IsUnavailable(err) {
		t.Errorf("lỗi = %v, cần ErrCommitUnclear", err)
	}
}

// Những lỗi chắc chắn đã hủy transaction giữ nguyên, để service đổi sang mã của hợp đồng hoặc trả 503.
func TestInTxKeepsCertainErrors(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	mustExec(t, pool, "CREATE TABLE marks (n int CONSTRAINT marks_n_key UNIQUE DEFERRABLE INITIALLY DEFERRED)")
	mustExec(t, pool, insertMark)
	insert := func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), insertMark)
		return err
	}

	err := db.InTx(t.Context(), pool, insert)
	wantPgError(t, "vi phạm ràng buộc hoãn", err, uniqueViolation, "marks_n_key")

	mustExec(t, pool, "DELETE FROM marks")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
		err := insert(tx)
		cancel()
		return err
	})
	if !errors.Is(err, context.Canceled) || errors.Is(err, db.ErrCommitUnclear) {
		t.Errorf("hủy trước khi gửi commit: %v", err)
	}

	err = db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "SELECT pg_terminate_backend(pg_backend_pid())")
		return err
	})
	if !db.IsUnavailable(err) || errors.Is(err, db.ErrCommitUnclear) {
		t.Errorf("mất kết nối trước commit: %v", err)
	}

	err = db.InTx(t.Context(), pool, func(tx pgx.Tx) error {
		// fn bỏ qua lỗi, nên transaction đã hỏng và commit thành rollback.
		_, _ = tx.Exec(t.Context(), "SELECT 1/0")
		return nil
	})
	if !errors.Is(err, pgx.ErrTxCommitRollback) || errors.Is(err, db.ErrCommitUnclear) {
		t.Errorf("commit thành rollback: %v", err)
	}
	if n := queryInt(t, pool, "SELECT count(*) FROM marks"); n != 0 {
		t.Errorf("có %d dòng, cần 0", n)
	}
}

package configapply

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestApplyRollbackPreservesConfigOwnershipAndPermissions(t *testing.T) {
	path, old, tx := fixture(t)
	if err := os.Chmod(path, 0640); err != nil { t.Fatal(err) }
	before, err := os.Stat(path)
	if err != nil { t.Fatal(err) }
	beforeStat, ok := before.Sys().(*syscall.Stat_t)
	if !ok { t.Skip("platform does not expose Unix ownership metadata") }
	calls := 0
	tx.Activator = activatorFunc(func(context.Context) error {
		calls++
		if calls == 1 { return errors.New("simulated activation failure") }
		return nil
	})
	result, applyErr := tx.Apply(context.Background(), path, []byte("new config"), digest(old))
	if applyErr == nil || !result.RolledBack { t.Fatalf("expected verified rollback, result=%#v err=%v", result, applyErr) }
	after, err := os.Stat(path)
	if err != nil { t.Fatal(err) }
	afterStat := after.Sys().(*syscall.Stat_t)
	if beforeStat.Uid != afterStat.Uid || beforeStat.Gid != afterStat.Gid {
		t.Fatalf("rollback ownership = %d:%d, want %d:%d", afterStat.Uid, afterStat.Gid, beforeStat.Uid, beforeStat.Gid)
	}
	if after.Mode().Perm() != before.Mode().Perm() { t.Fatalf("rollback mode = %o, want %o", after.Mode().Perm(), before.Mode().Perm()) }
}

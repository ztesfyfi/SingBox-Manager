package configapply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"path/filepath"
	"testing"
)

type validatorFunc func(context.Context,[]byte)error
func(f validatorFunc)Validate(c context.Context,b []byte)error{return f(c,b)}
type activatorFunc func(context.Context)error
func(f activatorFunc)Activate(c context.Context)error{return f(c)}
type healthFunc func(context.Context)error
func(f healthFunc)Healthy(c context.Context)error{return f(c)}

func fixture(t *testing.T)(string,[]byte,*Transaction){
	t.Helper();path:=filepath.Join(t.TempDir(),"config.json");old:=[]byte(`{"old":true}`)
	if err:=os.WriteFile(path,old,0600);err!=nil{t.Fatal(err)}
	tx:=&Transaction{Validator:validatorFunc(func(context.Context,[]byte)error{return nil}),Activator:activatorFunc(func(context.Context)error{return nil}),Health:healthFunc(func(context.Context)error{return nil})}
	return path,old,tx
}
func TestApplyAtomicallyReplacesConfigAndKeepsPrivateBackup(t *testing.T){
	path,old,tx:=fixture(t);candidate:=[]byte(`{"new":true}`)
	result,err:=tx.Apply(context.Background(),path,candidate,digest(old));if err!=nil{t.Fatal(err)}
	got,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)};if string(got)!=string(candidate){t.Fatalf("active=%s",got)}
	backup,err:=os.ReadFile(result.BackupPath);if err!=nil{t.Fatal(err)};if string(backup)!=string(old){t.Fatalf("backup=%s",backup)}
	info,err:=os.Stat(result.BackupPath);if err!=nil{t.Fatal(err)};if info.Mode().Perm()&0077!=0{t.Fatalf("backup permissions too broad: %o",info.Mode().Perm())}
	if result.RolledBack||result.CurrentSHA256!=digest(candidate)||result.Stage!="applied"{t.Fatalf("unexpected result: %#v",result)}
}
func TestApplyRejectsStalePreviewWithoutMutation(t *testing.T){
	path,old,tx:=fixture(t);if err:=os.WriteFile(path,[]byte("external edit"),0600);err!=nil{t.Fatal(err)}
	_,err:=tx.Apply(context.Background(),path,[]byte("candidate"),digest(old));if err==nil{t.Fatal("expected stale config rejection")}
	got,_:=os.ReadFile(path);if string(got)!="external edit"{t.Fatalf("active config changed: %s",got)}
}
func TestApplyValidationFailureDoesNotReplaceConfig(t *testing.T){
	path,old,tx:=fixture(t);tx.Validator=validatorFunc(func(context.Context,[]byte)error{return errors.New("sing-box check failed")})
	_,err:=tx.Apply(context.Background(),path,[]byte("bad"),digest(old));if err==nil{t.Fatal("expected validation failure")}
	got,_:=os.ReadFile(path);if string(got)!=string(old){t.Fatalf("active config changed: %s",got)}
}
func TestApplyActivationFailureRollsBack(t *testing.T){
	path,old,tx:=fixture(t);activationCalls:=0
	tx.Activator=activatorFunc(func(context.Context)error{activationCalls++;if activationCalls==1{return errors.New("reload failed")};return nil})
	result,err:=tx.Apply(context.Background(),path,[]byte("new config"),digest(old));if err==nil{t.Fatal("expected activation failure")}
	got,_:=os.ReadFile(path);if string(got)!=string(old){t.Fatalf("rollback failed, active config=%s",got)}
	if !result.RolledBack||result.Stage!="rolled_back"{t.Fatalf("rollback flag/stage not set: %#v",result)}
}
func TestApplyHealthFailureRollsBackAndReactivatesOldConfig(t *testing.T){
	path,old,tx:=fixture(t);healthCalls:=0;activationCalls:=0
	tx.Activator=activatorFunc(func(context.Context)error{activationCalls++;return nil})
	tx.Health=healthFunc(func(context.Context)error{healthCalls++;if healthCalls==1{return errors.New("health timeout")};return nil})
	result,err:=tx.Apply(context.Background(),path,[]byte("new config"),digest(old));if err==nil{t.Fatal("expected health failure")}
	got,_:=os.ReadFile(path);if string(got)!=string(old){t.Fatalf("rollback failed, active config=%s",got)}
	if !result.RolledBack||result.Stage!="rolled_back"||activationCalls!=2||healthCalls!=2{t.Fatalf("rollback not fully verified: result=%#v activations=%d health=%d",result,activationCalls,healthCalls)}
}
func TestApplyRejectsSymlinkTarget(t *testing.T){
	dir:=t.TempDir();real:=filepath.Join(dir,"real.json");link:=filepath.Join(dir,"link.json")
	if err:=os.WriteFile(real,[]byte("old"),0600);err!=nil{t.Fatal(err)};if err:=os.Symlink(real,link);err!=nil{t.Fatal(err)}
	tx:=&Transaction{Validator:validatorFunc(func(context.Context,[]byte)error{return nil}),Activator:activatorFunc(func(context.Context)error{return nil}),Health:healthFunc(func(context.Context)error{return nil})}
	if _,err:=tx.Apply(context.Background(),link,[]byte("new"),digest([]byte("old")));err==nil{t.Fatal("expected symlink target rejection")}
}

func TestApplyPreservesManagedConfigGroupReadableMode(t *testing.T) {
	path, old, tx := fixture(t)
	if err := os.Chmod(path, 0640); err != nil { t.Fatal(err) }
	if _, err := tx.Apply(context.Background(), path, []byte("new config"), digest(old)); err != nil { t.Fatal(err) }
	info, err := os.Stat(path)
	if err != nil { t.Fatal(err) }
	if got := info.Mode().Perm(); got != 0640 { t.Fatalf("candidate permissions = %o, want 640", got) }
}

func TestApplyCancellationDuringActivationStillRestoresAndReactivatesBackup(t *testing.T) {
	path, old, tx := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	activationCalls := 0
	tx.Activator = activatorFunc(func(callCtx context.Context) error {
		activationCalls++
		if activationCalls == 1 {
			cancel()
			return errors.New("activation interrupted")
		}
		if callCtx.Err() != nil { t.Fatalf("rollback activation inherited cancelled context: %v", callCtx.Err()) }
		return nil
	})
	result, err := tx.Apply(ctx, path, []byte("new config"), digest(old))
	if err == nil { t.Fatal("expected activation interruption") }
	got, readErr := os.ReadFile(path)
	if readErr != nil { t.Fatal(readErr) }
	if string(got) != string(old) { t.Fatalf("active config not restored after cancellation: %s", got) }
	if !result.RolledBack || result.Stage != "rolled_back" || activationCalls != 2 { t.Fatalf("rollback did not complete: result=%#v activation calls=%d", result, activationCalls) }
}


func TestPruneBackupsKeepsLimitAndPreservesRecoveryPoint(t *testing.T) {
	dir := t.TempDir()
	paths := make([]string, 12)
	baseTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range paths {
		paths[i] = filepath.Join(dir, fmt.Sprintf("sing-box.json.backup-%02d", i))
		if err := os.WriteFile(paths[i], []byte("backup"), 0600); err != nil { t.Fatal(err) }
		stamp := baseTime.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(paths[i], stamp, stamp); err != nil { t.Fatal(err) }
	}
	if err := pruneBackups(dir, "sing-box.json", 10, paths[0]); err != nil { t.Fatal(err) }
	remaining := 0
	for _, path := range paths {
		_, err := os.Stat(path)
		if err == nil { remaining++ } else if !os.IsNotExist(err) { t.Fatal(err) }
	}
	if remaining != 10 { t.Fatalf("remaining backups = %d, want 10", remaining) }
	if _, err := os.Stat(paths[0]); err != nil { t.Fatalf("recovery point was pruned: %v", err) }
	if _, err := os.Stat(paths[1]); !os.IsNotExist(err) { t.Fatalf("old non-preserved backup should be pruned, err=%v", err) }
	if _, err := os.Stat(paths[11]); err != nil { t.Fatalf("newest backup was pruned: %v", err) }
}

func TestApplyRetentionKeepsTenBackupsAfterSuccessfulHealthCheck(t *testing.T) {
	path, _, tx := fixture(t)
	var last Result
	for i := 0; i < 12; i++ {
		current, err := os.ReadFile(path)
		if err != nil { t.Fatal(err) }
		last, err = tx.Apply(context.Background(), path, []byte(fmt.Sprintf("config-%02d", i)), digest(current))
		if err != nil { t.Fatalf("apply %d: %v", i, err) }
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil { t.Fatal(err) }
	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), filepath.Base(path)+".backup-") {
			count++
		}
	}
	if count != backupRetention { t.Fatalf("backup count = %d, want %d", count, backupRetention) }
	if _, err := os.Stat(last.BackupPath); err != nil { t.Fatalf("latest recovery point was removed: %v", err) }
}

func TestApplyFailureDoesNotRunBackupRetention(t *testing.T) {
	path, old, tx := fixture(t)
	dir := filepath.Dir(path)
	for i := 0; i < backupRetention; i++ {
		name := filepath.Join(dir, fmt.Sprintf("%s.backup-seed-%02d", filepath.Base(path), i))
		if err := os.WriteFile(name, []byte("older backup"), 0600); err != nil { t.Fatal(err) }
		stamp := time.Date(2025, 1, 1, 0, i, 0, 0, time.UTC)
		if err := os.Chtimes(name, stamp, stamp); err != nil { t.Fatal(err) }
	}
	tx.Activator = activatorFunc(func(context.Context) error { return errors.New("restart failed") })
	if _, err := tx.Apply(context.Background(), path, []byte("candidate"), digest(old)); err == nil {
		t.Fatal("expected activation failure")
	}
	entries, err := os.ReadDir(dir)
	if err != nil { t.Fatal(err) }
	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), filepath.Base(path)+".backup-") { count++ }
	}
	if count != backupRetention+1 {
		t.Fatalf("backup count after failed apply = %d, want %d (retention must not run)", count, backupRetention+1)
	}
}

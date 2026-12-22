package database

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCatalogueBeforeEviction(t *testing.T) {
	sys, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer sys.Close()
	db, _, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	mgr := &connectionManager{systemDB: sys, workspacePools: map[string]*sql.DB{"known": db}, poolAccessTimes: map[string]time.Time{"known": {}}}
	for _, fail := range []bool{false, true} {
		q := m.ExpectQuery("SELECT EXISTS .*FROM workspaces WHERE id").WithArgs("absent")
		want := ErrUnknownWorkspace
		if fail {
			want = errors.New("catalogue offline")
			q.WillReturnError(want)
		} else {
			q.WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
		}
		if _, err := mgr.GetWorkspaceConnection(context.Background(), "absent"); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
		if got, err := mgr.GetWorkspaceConnection(context.Background(), "known"); err != nil || got != db {
			t.Fatal("cached pool lost")
		}
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func BenchmarkCachedTenant(b *testing.B) {
	mgr := &connectionManager{workspacePools: map[string]*sql.DB{"known": {}}, poolAccessTimes: map[string]time.Time{"known": {}}}
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := mgr.GetWorkspaceConnection(context.Background(), "known"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

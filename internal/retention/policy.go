package retention

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
)

type Spec struct {
	Key        string `json:"category"`
	Minimum    int    `json:"min_days"`
	Suggestion int    `json:"suggested_days"`
	Default    int    `json:"default_days"`
}

var specs = []Spec{
	{"inactive_contacts", 180, 1095, 0}, {"message_history", 90, 1095, 0}, {"contact_timeline", 90, 1095, 0}, {"custom_events", 30, 1095, 0}, {"automation_history", 90, 1095, 0}, {"web_analytics", 30, 761, 0}, {"inbound_webhook_events", 30, 365, 0}, {"webhook_deliveries", 7, 7, 7}, {"failed_emails", 7, 7, 7},
}

type Days map[string]int
type Policy struct {
	Days     Days     `json:"categories"`
	Lists    []string `json:"exempt_list_ids,omitempty"`
	Segments []string `json:"exempt_segment_ids,omitempty"`
	Events   []string `json:"engagement_event_names,omitempty"`
}
type Change struct {
	Policy    Policy    `json:"policy"`
	At        time.Time `json:"effective_at"`
	By        string    `json:"requested_by"`
	Requested time.Time `json:"requested_at"`
}
type State struct {
	Policy   Policy  `json:"policy"`
	Pending  *Change `json:"pending,omitempty"`
	Revision int     `json:"revision"`
}
type View struct {
	State
	Current  Days       `json:"in_force"`
	Defaults Days       `json:"defaults"`
	Specs    []Spec     `json:"categories"`
	Future   Days       `json:"pending_days,omitempty"`
	At       *time.Time `json:"pending_at,omitempty"`
	Ready    bool       `json:"backfill_ready"`
	Runs     []Run      `json:"runs"`
	Names    []string   `json:"event_names"`
}
type Manager struct {
	DB         *sql.DB
	Workspaces domain.WorkspaceRepository
	Notify     func(email, workspace string, at time.Time) error
}

var ErrInvalid = errors.New("invalid policy")

func (p Policy) Validate(root bool) error {
	if p.Days == nil {
		return ErrInvalid
	}
	for key, n := range p.Days {
		i := slices.IndexFunc(specs, func(s Spec) bool { return s.Key == key })
		if i < 0 || n != 0 && (n < specs[i].Minimum || n > 3650) {
			return fmt.Errorf("%w: check days for %s", ErrInvalid, key)
		}
	}
	for _, list := range [][]string{p.Lists, p.Segments, p.Events} {
		if len(list) > 100 || root && len(list) > 0 {
			return ErrInvalid
		}
		for _, v := range list {
			if v == "" || len(v) > 255 {
				return ErrInvalid
			}
		}
	}
	return nil
}
func merge(base, override Days) Days {
	v := maps.Clone(base)
	maps.Copy(v, override)
	return v
}
func baseDays() Days {
	d := Days{}
	for _, s := range specs {
		d[s.Key] = s.Default
	}
	return d
}
func increases(old, next Policy, base Days) bool {
	a, b := merge(base, old.Days), merge(base, next.Days)
	for key, n := range b {
		if n > 0 && (a[key] == 0 || n < a[key]) {
			return true
		}
	}
	if b["inactive_contacts"] > 0 {
		for _, pair := range [][2][]string{{old.Lists, next.Lists}, {old.Segments, next.Segments}, {old.Events, next.Events}} {
			for _, item := range pair[0] {
				if !slices.Contains(pair[1], item) {
					return true
				}
			}
		}
	}
	return false
}
func read(ctx context.Context, tx *sql.Tx, id string) (State, error) {
	var b []byte
	var s State
	err := tx.QueryRowContext(ctx, "SELECT body FROM retention_policies WHERE scope=$1", id).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return State{Policy: Policy{Days: Days{}}}, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(b, &s)
	return s, err
}
func write(ctx context.Context, tx *sql.Tx, id string, s State) error {
	s.Revision++
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO retention_policies(scope,body) VALUES($1,$2) ON CONFLICT(scope) DO UPDATE SET body=excluded.body", id, b)
	return err
}
func (m Manager) lock(ctx context.Context, id string) (*sql.Tx, error) {
	tx, err := m.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(9001854)"); err == nil && id != "" {
		var found string
		err = tx.QueryRowContext(ctx, "SELECT id FROM workspaces WHERE id=$1 FOR SHARE", id).Scan(&found)
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}
func view(ctx context.Context, tx *sql.Tx, id string) (View, error) {
	v := View{Defaults: baseDays(), Specs: specs, Ready: true, Runs: []Run{}, Names: []string{}}
	s, err := read(ctx, tx, id)
	if err != nil {
		return v, err
	}
	v.State = s
	if id != "" {
		root, err := read(ctx, tx, "")
		if err != nil {
			return v, err
		}
		v.Defaults = merge(v.Defaults, root.Policy.Days)
		if root.Pending != nil {
			v.At = &root.Pending.At
			v.Future = merge(merge(baseDays(), root.Pending.Policy.Days), s.Policy.Days)
		}
	}
	v.Current = merge(v.Defaults, s.Policy.Days)
	if s.Pending != nil && (v.At == nil || s.Pending.At.Before(*v.At)) {
		v.Future = merge(v.Defaults, s.Pending.Policy.Days)
		v.At = &s.Pending.At
	}
	return v, nil
}
func (m Manager) Get(ctx context.Context, id string) (View, error) {
	tx, err := m.lock(ctx, id)
	if err != nil {
		return View{}, err
	}
	defer tx.Rollback()
	v, err := view(ctx, tx, id)
	if err != nil || id == "" {
		return v, err
	}
	db, err := m.Workspaces.GetConnection(ctx, id)
	if err != nil {
		return v, err
	}
	v.Runs, err = History(ctx, db, 10)
	if err != nil {
		return v, err
	}
	rows, err := db.QueryContext(ctx, "SELECT DISTINCT event_name FROM custom_events WHERE deleted_at IS NULL ORDER BY 1 LIMIT 500")
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return v, err
		}
		v.Names = append(v.Names, name)
	}
	return v, rows.Err()
}

var ErrNotice = errors.New("could not notify workspace owners")

func (m Manager) Set(ctx context.Context, id, actor string, p *Policy) error {
	if p != nil {
		if err := p.Validate(id == ""); err != nil {
			return err
		}
	}
	tx, err := m.lock(ctx, id)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	v, err := view(ctx, tx, id)
	if err != nil {
		return err
	}
	s := v.State
	s.Pending = nil
	if p != nil {
		delay := increases(s.Policy, *p, v.Defaults)
		if id != "" {
			root, e := read(ctx, tx, "")
			if e != nil {
				return e
			}
			if root.Pending != nil {
				delay = delay || increases(s.Policy, *p, merge(baseDays(), root.Pending.Policy.Days))
			}
		}
		if delay {
			now := time.Now().UTC()
			s.Pending = &Change{*p, now.Add(7 * 24 * time.Hour), actor, now}
			rows, e := tx.QueryContext(ctx, `SELECT w.name,u.email FROM workspaces w LEFT JOIN user_workspaces m ON m.workspace_id=w.id AND m.role='owner'
LEFT JOIN users u ON u.id=m.user_id AND u.type='user' WHERE $1='' OR w.id=$1 ORDER BY w.id`, id)
			if e != nil {
				return e
			}
			defer rows.Close()
			for rows.Next() {
				var name, email string
				if rows.Scan(&name, &email) != nil || m.Notify == nil || m.Notify(email, name, s.Pending.At) != nil {
					return ErrNotice
				}
			}
			if e = rows.Err(); e != nil {
				return e
			}
		} else {
			s.Policy = *p
		}
	}
	if err = write(ctx, tx, id, s); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM workspaces WHERE $1='' OR id=$1", id)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, key)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, key := range ids {
		v, err := view(ctx, tx, key)
		if err != nil {
			return err
		}
		db, err := m.Workspaces.GetConnection(ctx, key)
		if err != nil {
			return err
		}
		copyTx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err = mirror(ctx, copyTx, v); err != nil {
			copyTx.Rollback()
			return err
		}
		if err = copyTx.Commit(); err != nil {
			return err
		}
	}
	return tx.Commit()
}

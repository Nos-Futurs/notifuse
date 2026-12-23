package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
)

// Read a consistent snapshot so a completed attempt and its next step cannot
// appear on different sides of a transition. Only aggregate counts leave SQL.
func (r *AutomationRepository) StepReport(ctx context.Context, workspace string, a *domain.Automation, since, until *time.Time, mail bool) (*domain.StepReport, error) {
	db, err := r.getDB(ctx, workspace)
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	report := &domain.StepReport{AutomationID: a.ID, Since: since, Until: until, Nodes: map[string]*domain.StepCounts{}}
	for _, step := range a.Nodes {
		if step == nil {
			continue
		}
		n := &domain.StepCounts{NodeType: step.Type, Branches: map[string]int64{}, SkipReasons: map[string]int64{}}
		if step.Type == domain.NodeTypeEmail && mail {
			n.Email = &domain.StepMail{}
		}
		report.Nodes[step.ID] = n
	}
	read := func(query string, scan func(*sql.Rows) error) error {
		rows, err := tx.QueryContext(ctx, query, a.ID, since, until)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	const attempts = `WITH ordered AS (
 SELECT node_id,entered_at,action,output,
 lag(action) OVER w previous,lag(node_id) OVER w prior_node
 FROM automation_node_executions WHERE automation_id=$1 AND action<>'entered'
 WINDOW w AS (PARTITION BY contact_automation_id ORDER BY entered_at,id))
 SELECT node_id,action,output->>'error' IS NOT NULL,
 CASE WHEN output->>'skipped'='true' OR action='skipped' THEN coalesce(output->>'skip_reason',output->>'reason','unknown') ELSE '' END,
 coalesce(output->>'path_taken',output->>'variant_id',output->>'branch_taken',
 CASE output->>'filter_passed' WHEN 'true' THEN 'yes' WHEN 'false' THEN 'no' ELSE '' END),
 count(*),count(*) FILTER(WHERE previous IS DISTINCT FROM 'failed' OR prior_node IS DISTINCT FROM node_id)
 FROM ordered WHERE ($2::timestamptz IS NULL OR entered_at BETWEEN $2 AND $3) GROUP BY 1,2,3,4,5`
	err = read(attempts, func(rows *sql.Rows) error {
		var id, action, skip, path string
		var problem bool
		var total, visits int64
		if err := rows.Scan(&id, &action, &problem, &skip, &path, &total, &visits); err != nil {
			return err
		}
		n := report.Nodes[id]
		if n == nil {
			return nil
		}
		n.Visits += visits
		switch {
		case action == "failed":
			n.FailedAttempts += total
		case action == "completed" && problem:
			n.Errors += total
		case action == "completed" || action == "skipped":
			n.Completed += total
			if path != "" {
				n.Branches[path] += total
			}
			if skip != "" {
				n.Skipped += total
				n.SkipReasons[skip] += total
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	const positions = `WITH positions AS (
 SELECT c.*,last.node_id AS recent,last.action,
 coalesce(last.node_type='delay' AND last.action='completed' AND c.scheduled_at>now() AND
 CASE WHEN pg_input_is_valid(last.output->>'delay_until','timestamptz') THEN (last.output->>'delay_until')::timestamptz>now() ELSE false END,false) AS delayed
 FROM contact_automations c LEFT JOIN LATERAL (
 SELECT node_id,action,node_type,output FROM automation_node_executions
 WHERE contact_automation_id=c.id AND action<>'entered' ORDER BY entered_at DESC,id DESC LIMIT 1
 ) last ON true WHERE c.automation_id=$1 AND c.status IN ('active','failed'))
 SELECT CASE WHEN delayed THEN recent ELSE coalesce(current_node_id,recent) END,
 count(*) FILTER(WHERE status='failed' AND ($2::timestamptz IS NULL OR entered_at BETWEEN $2 AND $3)),
 count(*) FILTER(WHERE status='active' AND delayed),
 count(*) FILTER(WHERE status='active' AND NOT delayed AND action='failed'),
 count(*) FILTER(WHERE status='active' AND NOT delayed AND action IS DISTINCT FROM 'failed')
 FROM positions GROUP BY 1`
	err = read(positions, func(rows *sql.Rows) error {
		var id sql.NullString
		var failed, waiting, retrying, running int64
		if err := rows.Scan(&id, &failed, &waiting, &retrying, &running); err != nil {
			return err
		}
		if n := report.Nodes[id.String]; n != nil {
			n.FailedJourneys = failed
			n.Waiting = waiting
			n.Retrying = retrying
			n.InProgress = running
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if mail {
		err = read(stepMailSQL, func(rows *sql.Rows) error {
			var id string
			m := new(domain.StepMail)
			if err := rows.Scan(&id, &m.Executions, &m.Queued, &m.NotSent, &m.Sent, &m.Delivered, &m.Opened, &m.OpensTracked, &m.Clicked, &m.ClicksTracked, &m.Failed, &m.Bounced, &m.Complained, &m.Unsubscribed); err != nil {
				return err
			}
			if n := report.Nodes[id]; n != nil && n.Email != nil {
				n.Email = m
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return report, tx.Commit()
}

const stepMailSQL = `WITH sends AS (
 SELECT node_id,output->>'message_id' mid FROM automation_node_executions
 WHERE automation_id=$1 AND action='completed' AND node_type='email'
 AND nullif(output->>'message_id','') IS NOT NULL AND ($2::timestamptz IS NULL OR entered_at BETWEEN $2 AND $3)
), outcomes AS (
 SELECT s.node_id,h.*,h.id IS NULL AND EXISTS(SELECT 1 FROM email_queue q WHERE q.message_id=s.mid) pending
 FROM sends s LEFT JOIN message_history h ON h.id=s.mid AND h.automation_id=$1)
 SELECT node_id,count(*),count(*) FILTER(WHERE pending),count(*) FILTER(WHERE id IS NULL AND NOT pending),
 count(id) FILTER(WHERE failed_at IS NULL),count(delivered_at),count(opened_at),
 count(*) FILTER(WHERE COALESCE(tracked_opens,true) AND failed_at IS NULL),count(clicked_at),
 count(*) FILTER(WHERE COALESCE(tracked_clicks,true) AND failed_at IS NULL),count(failed_at),count(bounced_at),count(complained_at),count(unsubscribed_at)
 FROM outcomes GROUP BY node_id`

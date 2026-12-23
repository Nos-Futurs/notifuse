package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/google/uuid"
	"time"
)

type VisitPosition struct {
	Created time.Time
	ID      uuid.UUID
}

const visitFields = `s.id,s.session_date,s.created_at,s.duration_ms,s.pageview_count,s.landing_path,s.exit_path,
s.channel,s.channel_group,s.referrer_domain,s.utm_source,s.utm_campaign,s.device,s.os,s.browser,s.country,s.goal_count,s.goal_value,
(select goal_name from web_goals g where (g.session_date,g.session_id)=(s.session_date,s.id)
order by goal_at,tab_id,client_ts_ms,goal_name limit 1) first_goal_name`

func ContactVisits(ctx context.Context, db *sql.DB, email, filter string, limit int, after *VisitPosition) (map[string]any, *VisitPosition, error) {
	args := []any{email, limit + 1}
	query := "select " + visitFields + " from web_sessions s where s.contact_email=$1"
	switch filter {
	case "email":
		query += " and s.channel_group='email'"
	case "goal":
		query += " and s.goal_count>0"
	}
	if after != nil {
		query += " and (s.created_at,s.id)<($3,$4)"
		args = append(args, after.Created, after.ID)
	}
	rows, err := db.QueryContext(ctx, "select row_to_json(v),v.created_at,v.id from ("+query+" order by s.created_at desc,s.id desc limit $2) v", args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	sessions := []json.RawMessage{}
	var last VisitPosition
	var next *VisitPosition
	for rows.Next() {
		if len(sessions) == limit {
			next = &last
			break
		}
		var item []byte
		if err = rows.Scan(&item, &last.Created, &last.ID); err != nil {
			return nil, nil, err
		}
		sessions = append(sessions, item)
	}
	if err = rows.Close(); err != nil {
		return nil, nil, err
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	out := map[string]any{"sessions": sessions}
	if after == nil {
		var summary []byte
		err = db.QueryRowContext(ctx, `select json_build_object(
'sessions',count(*),'goal_sessions',count(*) filter(where goal_count>0),
'email_sessions',count(*) filter(where channel_group='email'),
'median_duration_ms',coalesce(percentile_cont(0.5) within group(order by duration_ms),0)::bigint,
'first_session',(select row_to_json(f) from (select `+visitFields+` from web_sessions s where contact_email=$1 order by created_at,id limit 1) f),
'goals',coalesce((select json_agg(g) from (select goal_name,count(*) as count,sum(goal_value) as value from web_goals where contact_email=$1 group by goal_name order by count(*) desc,goal_name limit 5) g),'[]'),
'top_pages',coalesce((select json_agg(p) from (select path,count(*) as views from web_pages where contact_email=$1 group by path order by count(*) desc,path limit 3) p),'[]')
) from web_sessions where contact_email=$1`, email).Scan(&summary)
		if err != nil {
			return nil, nil, err
		}
		out["summary"] = json.RawMessage(summary)
	}
	return out, next, nil
}

// Bind both child collections to the contact's session in one database snapshot.
func ContactSession(ctx context.Context, db *sql.DB, email, date string, id uuid.UUID) (json.RawMessage, error) {
	var result []byte
	err := db.QueryRowContext(ctx, `with owned as (
 select session_date,id as session_id from web_sessions where session_date=$2 and id=$3 and contact_email=$1
), p as (
 select entered_at,path,duration_ms,page_number from owned join web_pages using(session_date,session_id)
 order by entered_at,tab_id,page_number limit 201
), g as (
 select goal_at,goal_name,goal_value,path from owned join web_goals using(session_date,session_id)
 order by goal_at,tab_id,client_ts_ms,goal_name limit 201
)
select json_build_object('pages',coalesce((select json_agg(a) from (select * from p limit 200) a),'[]'),
'goals',coalesce((select json_agg(b) from (select * from g limit 200) b),'[]'),
'pages_truncated',(select count(*)>200 from p),'goals_truncated',(select count(*)>200 from g))`, email, date, id).Scan(&result)
	return result, err
}

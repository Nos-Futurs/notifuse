package migrations

import (
	"context"
	"encoding/json"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/lib/pq"
)

// RemoveLocalLinks drops only internal destinations. Aggregate click times
// and per-link counters for external destinations remain unchanged.
func RemoveLocalLinks(ctx context.Context, db DBExecutor, endpoints ...string) error {
	hosts := map[string]bool{}
	for _, endpoint := range endpoints {
		if h, err := domain.EndpointHost(endpoint); err == nil && h != "" {
			hosts[h] = true
		}
	}
	if len(hosts) == 0 {
		return nil
	}
	cursor := ""
	for {
		rows, err := db.QueryContext(ctx, `SELECT id,clicked_links FROM message_history
 WHERE id>$1 AND jsonb_typeof(clicked_links)='object' ORDER BY id LIMIT 250 FOR UPDATE`, cursor)
		if err != nil {
			return err
		}
		remove := map[string][]string{}
		n := 0
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&cursor, &raw); err != nil {
				rows.Close()
				return err
			}
			var links map[string]json.RawMessage
			if err = json.Unmarshal(raw, &links); err != nil {
				rows.Close()
				return err
			}
			for link := range links {
				if host, e := domain.EndpointHost(link); e == nil && hosts[host] {
					remove[cursor] = append(remove[cursor], link)
				}
			}
			n++
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err = rows.Close(); err != nil {
			return err
		}
		for id, keys := range remove {
			if _, err = db.ExecContext(ctx, "UPDATE message_history SET clicked_links=clicked_links-$2::text[] WHERE id=$1", id, pq.Array(keys)); err != nil {
				return err
			}
		}
		if n < 250 {
			return nil
		}
	}
}

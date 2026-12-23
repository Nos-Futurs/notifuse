package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Notifuse/notifuse/internal/domain"
)

// ContactValueError runs only after a failed preview. The normal count has no
// extra table scan. Return at most one bounded example to the authorized caller.
func (qb *QueryBuilder) ContactValueError(ctx context.Context, db *sql.DB, tree *domain.TreeNode) error {
	if tree == nil {
		return nil
	}
	if tree.Branch != nil {
		for _, child := range tree.Branch.Leaves {
			if problem := qb.ContactValueError(ctx, db, child); problem != nil {
				return problem
			}
		}
		return nil
	}
	if tree.Leaf == nil || tree.Leaf.Contact == nil {
		return nil
	}
	for _, f := range tree.Leaf.Contact.Filters {
		if f == nil || f.Operator == "is_set" || f.Operator == "is_not_set" {
			continue
		}
		field, ok := qb.allowedFields[f.FieldName]
		if !ok || field.fieldType != "json" {
			continue
		}
		kind := ""
		switch f.FieldType {
		case "number":
			kind = "numeric"
		case "time":
			kind = "timestamptz"
		default:
			continue
		}
		expr := qb.buildJSONPath(field.dbColumn, f.JSONPath)
		if len(f.JSONPath) > 0 {
			expr = "(" + expr + " #>> '{}')"
		} else {
			expr = "CASE WHEN jsonb_typeof(" + expr + ")='object' THEN " + expr + "::text END"
		}
		query := fmt.Sprintf(`SELECT email,left(raw_value,120) FROM (SELECT email,%s AS raw_value FROM contacts) vals
 WHERE raw_value IS NOT NULL AND NOT pg_input_is_valid(raw_value,$1) LIMIT 1`, expr)
		var email, value string
		if err := db.QueryRowContext(ctx, query, kind).Scan(&email, &value); err == nil {
			path := strings.Join(append([]string{field.dbColumn}, f.JSONPath...), ".")
			return domain.InvalidInput{Cause: fmt.Errorf("%s has %q in %s, which cannot be read as a %s", email, value, path, f.FieldType)}
		}
	}
	return nil
}

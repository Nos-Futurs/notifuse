package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/pkg/crypto"
)

func parseKeys(raw string) ([]string, error) {
	keys := strings.Split(raw, ",")
	for i, key := range keys {
		if strings.TrimSpace(key) == "" {
			return nil, errors.New("empty SECRET_KEY entry")
		}
		if len(keys) > 1 {
			keys[i] = strings.TrimSpace(key)
		}
	}
	if len(strings.TrimSpace(keys[0])) < 32 || keys[0] == "your-secret-key-here" || fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(keys[0])))) == "1a792822151257d08abb381ce0a056f9525c48f87ecd6eda5124e4be116958d1" {
		return nil, errors.New("SECRET_KEY must start with a unique key of at least 32 bytes. To rotate existing credentials append the old key after a comma")
	}
	return keys, nil
}

// Re-encrypt only recognized credentials. Authentication failure aborts the
// transaction before any old ciphertext is replaced.
func rewrap(blob string, keys []string) (string, error) {
	if blob == "" {
		return "", nil
	}
	for i, key := range keys {
		plain, err := crypto.DecryptFromHexString(blob, key)
		if err != nil {
			continue
		}
		if i == 0 {
			return blob, nil
		}
		return crypto.EncryptString(plain, keys[0])
	}
	return "", errors.New("no configured key can open a stored credential")
}

func rotateFields(value any, keys []string) (bool, error) {
	changed := false
	switch obj := value.(type) {
	case []any:
		for _, item := range obj {
			updated, err := rotateFields(item, keys)
			if err != nil {
				return false, err
			}
			changed = changed || updated
		}
	case map[string]any:
		for k, v := range obj {
			switch k {
			case "encrypted_secret_key", "encrypted_api_key", "encrypted_password", "encrypted_username", "encrypted_server_token", "encrypted_signature_key", "encrypted_oauth2_client_secret", "encrypted_oauth2_refresh_token":
				if v == nil {
					continue
				}
				old, ok := v.(string)
				if !ok {
					return false, fmt.Errorf("unexpected value for %s", k)
				}
				fresh, err := rewrap(old, keys)
				if err != nil {
					return false, fmt.Errorf("%s: %w", k, err)
				}
				if fresh != old {
					obj[k] = fresh
					changed = true
				}
			default:
				updated, err := rotateFields(v, keys)
				if err != nil {
					return false, err
				}
				changed = changed || updated
			}
		}
	}
	return changed, nil
}

func rotateDocument(raw []byte, keys []string, settings bool) ([]byte, bool, error) {
	if len(raw) == 0 && !settings {
		return nil, false, nil
	}
	var doc any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, false, err
	}
	target := doc
	if settings {
		obj, ok := doc.(map[string]any)
		if !ok {
			return nil, false, errors.New("invalid workspace settings")
		}
		old, ok := obj["encrypted_secret_key"].(string)
		if !ok || old == "" {
			return nil, false, errors.New("missing workspace secret")
		}
		target = map[string]any{"encrypted_secret_key": old, "file_manager": obj["file_manager"]}
	}
	changed, err := rotateFields(target, keys)
	if err != nil || !changed {
		return raw, false, err
	}
	if settings {
		doc.(map[string]any)["encrypted_secret_key"] = target.(map[string]any)["encrypted_secret_key"]
	}
	fresh, err := json.Marshal(doc)
	return fresh, true, err
}

// PrepareSecrets runs on server boot before loading the SMTP or OIDC settings.
// A new database has neither table. Existing rows are locked in a stable order
// so concurrent starts cannot overwrite a more recent change.
func PrepareSecrets(parent context.Context, db *sql.DB, keys []string) error {
	if len(keys) == 0 {
		return errors.New("missing SECRET_KEY")
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var system, tenants bool
	if err = tx.QueryRowContext(ctx, "SELECT to_regclass('settings') IS NOT NULL, to_regclass('workspaces') IS NOT NULL").Scan(&system, &tenants); err != nil {
		return err
	}
	if system {
		for _, name := range []string{"encrypted_smtp_password", "encrypted_smtp_username", "encrypted_smtp_bridge_tls_cert_base64", "encrypted_smtp_bridge_tls_key_base64", "encrypted_oidc_client_secret"} {
			var old string
			err = tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=$1 FOR UPDATE", name).Scan(&old)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			next, err := rewrap(old, keys)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if next != old {
				if _, err = tx.ExecContext(ctx, "UPDATE settings SET value=$2 WHERE key=$1", name, next); err != nil {
					return err
				}
			}
		}
	}
	if tenants {
		rows, err := tx.QueryContext(ctx, "SELECT id,settings,integrations FROM workspaces ORDER BY id FOR UPDATE")
		if err != nil {
			return err
		}
		defer rows.Close()
		type update struct {
			id                     string
			settings, integrations []byte
		}
		var updates []update
		for rows.Next() {
			var u update
			if err := rows.Scan(&u.id, &u.settings, &u.integrations); err != nil {
				return err
			}
			a, changeA, err := rotateDocument(u.settings, keys, true)
			if err != nil {
				return fmt.Errorf("workspace %s: %w", u.id, err)
			}
			b, changeB, err := rotateDocument(u.integrations, keys, false)
			if err != nil {
				return fmt.Errorf("workspace %s integration: %w", u.id, err)
			}
			if changeA || changeB {
				updates = append(updates, update{u.id, a, b})
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		for _, u := range updates {
			if _, err = tx.ExecContext(ctx, "UPDATE workspaces SET settings=$2, integrations=$3 WHERE id=$1", u.id, u.settings, u.integrations); err != nil {
				return err
			}
		}
	}
	var factors bool
	if err = tx.QueryRowContext(ctx, "SELECT to_regclass('authenticators') IS NOT NULL").Scan(&factors); err != nil {
		return err
	}
	if factors {
		rows, err := tx.QueryContext(ctx, "SELECT user_id,seed FROM authenticators WHERE seed<>'' ORDER BY user_id FOR UPDATE")
		if err != nil {
			return err
		}
		pending := map[string]string{}
		for rows.Next() {
			var uid, seed string
			if err := rows.Scan(&uid, &seed); err != nil {
				rows.Close()
				return err
			}
			next, err := rewrap(seed, keys)
			if err != nil {
				rows.Close()
				return err
			}
			if next != seed {
				pending[uid] = next
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for uid, seed := range pending {
			if _, err := tx.ExecContext(ctx, "UPDATE authenticators SET seed=$1 WHERE user_id=$2", seed, uid); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

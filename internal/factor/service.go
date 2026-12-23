package factor

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/pkg/crypto"
	"github.com/lib/pq"
	"github.com/pquerna/otp/totp"
)

type Service struct {
	DB       *sql.DB
	Key      string
	Required bool
}
type Challenge struct {
	Required bool      `json:"two_factor_required"`
	Token    string    `json:"challenge_token,omitempty"`
	Expires  time.Time `json:"challenge_expires_at"`
	Enroll   bool      `json:"enrollment_required"`
	Secret   string    `json:"secret,omitempty"`
	URI      string    `json:"otpauth_uri,omitempty"`
}
type Status struct {
	Enabled   bool       `json:"enabled"`
	EnabledAt *time.Time `json:"enabled_at,omitempty"`
	Remaining int        `json:"recovery_codes_remaining"`
	Required  bool       `json:"require_two_factor"`
	Locked    bool       `json:"environment_locked"`
}
type Proof struct {
	Code     string `json:"code"`
	Recovery string `json:"recovery_code"`
	Token    string `json:"challenge_token"`
}
type Result struct {
	User    string
	Session string
	Codes   []string
}

var ErrInvalid = errors.New("invalid or expired verification")
var ErrPolicy = errors.New("two-factor authentication required")
var ErrSlow = errors.New("too many attempts, try again later")
var ErrEnabled = errors.New("authenticator already configured")

func digest(code string) []byte { sum := sha256.Sum256([]byte(code)); return sum[:] }
func (s Service) Status(ctx context.Context, id string) (Status, error) {
	result := Status{Locked: s.Required}
	err := s.DB.QueryRowContext(ctx, `SELECT a.enabled_at,COALESCE(cardinality(a.recovery),0),p.required FROM authenticator_policy p LEFT JOIN authenticators a ON a.user_id=$1`, id).Scan(&result.EnabledAt, &result.Remaining, &result.Required)
	result.Enabled = result.EnabledAt != nil
	result.Required = result.Required || s.Required
	return result, err
}

func lock(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO authenticators(user_id) VALUES($1) ON CONFLICT DO NOTHING", id)
	if err != nil {
		return err
	}
	var v int
	return tx.QueryRowContext(ctx, "SELECT 1 FROM authenticators WHERE user_id=$1 FOR UPDATE", id).Scan(&v)
}
func (s Service) setup(ctx context.Context, tx *sql.Tx, id, sid, email string) (Challenge, error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Notifuse", AccountName: email})
	if err != nil {
		return Challenge{}, err
	}
	sealed, err := crypto.EncryptString(id+":"+key.Secret(), s.Key)
	if err != nil {
		return Challenge{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE authenticators SET seed=$1,setup_sid=$2,setup_until=now()+interval '10 minutes' WHERE user_id=$3 AND enabled_at IS NULL`, sealed, sid, id)
	if err != nil {
		return Challenge{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Challenge{}, ErrEnabled
	}
	return Challenge{Secret: key.Secret(), URI: key.URL()}, nil
}

// Begin binds the pending proof to the newly created session. No bearer
// credential is returned to the browser until Verify consumes the challenge.
func (s Service) Begin(ctx context.Context, id, sid, email string, login bool) (*Challenge, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := lock(ctx, tx, id); err != nil {
		return nil, err
	}
	var enabled, required bool
	err = tx.QueryRowContext(ctx, `SELECT enabled_at IS NOT NULL,required FROM authenticators CROSS JOIN authenticator_policy WHERE user_id=$1 AND EXISTS(SELECT 1 FROM user_sessions WHERE id=$2 AND user_id=$1 AND expires_at>(now() AT TIME ZONE 'UTC') AND magic_code IS NULL)`, id, sid).Scan(&enabled, &required)
	if err != nil {
		return nil, err
	}
	if login && !enabled && !required && !s.Required {
		return nil, tx.Commit()
	}
	var result Challenge
	if !enabled || !login {
		result, err = s.setup(ctx, tx, id, sid, email)
		if err != nil {
			return nil, err
		}
	}
	if login {
		result.Required = true
		result.Enroll = !enabled
		result.Token = rand.Text()
		result.Expires = time.Now().UTC().Add(5 * time.Minute)
		_, err = tx.ExecContext(ctx, "DELETE FROM authenticator_challenges WHERE expires_at<=now()")
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO authenticator_challenges(digest,session_id,expires_at,enrollment) VALUES($1,$2,$3,$4)", digest(result.Token), sid, result.Expires, result.Enroll)
		if err != nil {
			return nil, err
		}
	}
	return &result, tx.Commit()
}

func newCodes() ([]string, pq.StringArray) {
	var codes []string
	var hashes pq.StringArray
	for range 10 {
		code := rand.Text()
		codes = append(codes, code)
		hashes = append(hashes, hex.EncodeToString(digest(code)))
	}
	return codes, hashes
}

func (s Service) Verify(ctx context.Context, op, id, sid string, p Proof) (Result, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback()
	login := op == "verify"
	enroll := op == "enable"
	if login {
		if p.Token == "" {
			return Result{}, ErrInvalid
		}
		err = tx.QueryRowContext(ctx, `SELECT u.user_id,u.id,c.enrollment FROM authenticator_challenges c JOIN user_sessions u ON u.id=c.session_id WHERE c.digest=$1 AND c.attempts<5 AND c.expires_at>now() AND u.expires_at>(now() AT TIME ZONE 'UTC')`, digest(p.Token)).Scan(&id, &sid, &enroll)
		if err != nil {
			return Result{}, ErrInvalid
		}
	}
	if err = lock(ctx, tx, id); err != nil {
		return Result{}, err
	}
	if login {
		var attempt int
		err = tx.QueryRowContext(ctx, `UPDATE authenticator_challenges SET attempts=attempts+1 WHERE digest=$1 AND attempts<5 AND expires_at>now() RETURNING attempts`, digest(p.Token)).Scan(&attempt)
		if err != nil {
			return Result{}, ErrInvalid
		}
	}
	var seed string
	var last int64
	var hashes pq.StringArray
	var enabled, pending, blocked, required bool
	err = tx.QueryRowContext(ctx, `SELECT seed,last_step,recovery,enabled_at IS NOT NULL,COALESCE(setup_sid=$2 AND setup_until>now(),false),COALESCE(retry_after>now(),false),required FROM authenticators CROSS JOIN authenticator_policy WHERE user_id=$1 AND EXISTS(SELECT 1 FROM user_sessions WHERE id=$2 AND user_id=$1 AND expires_at>(now() AT TIME ZONE 'UTC'))`, id, sid).Scan(&seed, &last, &hashes, &enabled, &pending, &blocked, &required)
	if err != nil {
		return Result{}, err
	}
	if blocked {
		return Result{}, ErrSlow
	}
	if (enroll && (!pending || enabled)) || (!enroll && !enabled) {
		return Result{}, ErrInvalid
	}
	if op == "disable" && (required || s.Required) {
		return Result{}, ErrPolicy
	}
	valid := false
	if p.Recovery != "" && !enroll {
		token := hex.EncodeToString(digest(strings.ToUpper(strings.TrimSpace(p.Recovery))))
		for i, h := range hashes {
			if subtle.ConstantTimeCompare([]byte(h), []byte(token)) == 1 {
				hashes = append(hashes[:i], hashes[i+1:]...)
				valid = true
				break
			}
		}
	} else {
		plain, err := crypto.DecryptFromHexString(seed, s.Key)
		if err != nil || !strings.HasPrefix(plain, id+":") {
			return Result{}, ErrInvalid
		}
		secret := strings.TrimPrefix(plain, id+":")
		now := time.Now().Unix() / 30
		for _, step := range []int64{now, now - 1, now + 1} {
			if step <= last {
				continue
			}
			expected, err := totp.GenerateCode(secret, time.Unix(step*30, 0))
			if err == nil && subtle.ConstantTimeCompare([]byte(p.Code), []byte(expected)) == 1 {
				valid = true
				last = step
				break
			}
		}
	}
	if !valid {
		_, err = tx.ExecContext(ctx, `UPDATE authenticators SET failures=failures+1,retry_after=CASE WHEN failures>=4 THEN now()+LEAST(900,30*(failures-3))*interval '1 second' END WHERE user_id=$1`, id)
		if err != nil {
			return Result{}, err
		}
		if err = tx.Commit(); err != nil {
			return Result{}, err
		}
		return Result{}, ErrInvalid
	}
	result := Result{User: id, Session: sid}
	if enroll || op == "regenerateRecoveryCodes" {
		result.Codes, hashes = newCodes()
	}
	if op == "disable" {
		_, err = tx.ExecContext(ctx, "DELETE FROM authenticators WHERE user_id=$1", id)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE authenticators SET enabled_at=COALESCE(enabled_at,now()),recovery=$2,last_step=$3,failures=0,retry_after=NULL,setup_sid=NULL,setup_until=NULL WHERE user_id=$1`, id, hashes, last)
	}
	if err != nil {
		return Result{}, err
	}
	if enroll || op == "disable" {
		if _, err = tx.ExecContext(ctx, "DELETE FROM user_sessions WHERE user_id=$1 AND id<>$2", id, sid); err != nil {
			return Result{}, err
		}
	}
	if login {
		if _, err = tx.ExecContext(ctx, "DELETE FROM authenticator_challenges WHERE digest=$1", digest(p.Token)); err != nil {
			return Result{}, err
		}
	}
	return result, tx.Commit()
}

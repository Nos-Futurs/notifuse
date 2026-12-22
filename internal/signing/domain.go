package signing

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/crypto"
	"github.com/emersion/go-msgauth/dkim"
	"golang.org/x/net/idna"
)

type Record struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}
type Sender struct {
	ID   string `json:"integration_id"`
	Name string `json:"integration_name"`
}
type Domain struct {
	Status     string     `json:"status"`
	DNS        Record     `json:"dns_record"`
	Created    time.Time  `json:"created_at"`
	VerifiedAt *time.Time `json:"verified_at,omitempty"`
	Checked    *time.Time `json:"last_checked_at,omitempty"`
	Failures   int        `json:"consecutive_failures"`
	UsedBy     []Sender   `json:"used_by"`
	Name       string     `json:"domain"`
	Selector   string     `json:"selector"`
	Record     string     `json:"-"`
	Verified   bool       `json:"-"`
}
type Manager struct {
	Workspaces domain.WorkspaceRepository
	Lookup     func(context.Context, string) ([]string, error)
}

func Normalize(name string) (string, error) {
	ascii, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.TrimSpace(name), "."))
	if err != nil || !strings.Contains(ascii, ".") || net.ParseIP(ascii) != nil || len(ascii) > 220 {
		return "", errors.New("invalid domain")
	}
	for _, label := range strings.Split(ascii, ".") {
		if len(label) < 1 || len(label) > 63 {
			return "", errors.New("invalid label")
		}
	}
	return strings.ToLower(ascii), nil
}
func (m Manager) List(ctx context.Context, workspace string) ([]Domain, error) {
	db, err := m.Workspaces.GetConnection(ctx, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT domain,selector,record,verified_at,created_at,checked_at,failures FROM smtp_signing_domains ORDER BY domain")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ws, err := m.Workspaces.GetByID(ctx, workspace)
	if err != nil {
		return nil, err
	}
	result := []Domain{}
	for rows.Next() {
		var d Domain
		if err := rows.Scan(&d.Name, &d.Selector, &d.Record, &d.VerifiedAt, &d.Created, &d.Checked, &d.Failures); err != nil {
			return nil, err
		}
		d.Status = "pending"
		if d.VerifiedAt != nil {
			d.Status = "published"
		} else if d.Failures > 0 {
			d.Status = "mismatch"
		}
		d.DNS = Record{"TXT", d.Selector + "._domainkey." + d.Name, d.Record}
		d.UsedBy = []Sender{}
		for _, integration := range ws.Integrations {
			if integration.EmailProvider.Kind != domain.EmailProviderKindSMTP {
				continue
			}
			for _, sender := range integration.EmailProvider.Senders {
				if strings.HasSuffix(strings.ToLower(sender.Email), "@"+d.Name) {
					d.UsedBy = append(d.UsedBy, Sender{integration.ID, integration.Name})
					break
				}
			}
		}
		result = append(result, d)
	}
	return result, rows.Err()
}
func (m Manager) Create(ctx context.Context, workspace, name string, rotate bool) (Domain, error) {
	name, err := Normalize(name)
	if err != nil {
		return Domain{}, err
	}
	ws, err := m.Workspaces.GetByID(ctx, workspace)
	if err != nil {
		return Domain{}, err
	}
	db, err := m.Workspaces.GetConnection(ctx, workspace)
	if err != nil {
		return Domain{}, err
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return Domain{}, err
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return Domain{}, err
	}
	secret, err := crypto.EncryptString(base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key)), ws.Settings.SecretKey)
	if err != nil {
		return Domain{}, err
	}
	d := Domain{Name: name, Selector: "nf" + strings.ToLower(rand.Text()[:12]), Record: "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(public)}
	query := "INSERT INTO smtp_signing_domains(domain,selector,record,encrypted_key) VALUES($1,$2,$3,$4)"
	if rotate {
		query = "UPDATE smtp_signing_domains SET selector=$2,record=$3,encrypted_key=$4,verified_at=NULL,checked_at=NULL,created_at=now(),failures=0 WHERE domain=$1"
	}
	err = db.QueryRowContext(ctx, query+" RETURNING created_at", name, d.Selector, d.Record, secret).Scan(&d.Created)
	d.Status = "pending"
	d.UsedBy = []Sender{}
	d.DNS = Record{"TXT", d.Selector + "._domainkey." + name, d.Record}
	return d, err
}

func (m Manager) Check(ctx context.Context, db *sql.DB, name string, manual bool) (bool, error) {
	var selector, record string
	var checked time.Time
	err := db.QueryRowContext(ctx, `UPDATE smtp_signing_domains SET checked_at=now() WHERE domain=$1 AND ($2 OR checked_at IS NULL OR checked_at < now()-interval '1 minute') RETURNING selector,record,checked_at`, name, manual).Scan(&selector, &record, &checked)
	if errors.Is(err, sql.ErrNoRows) && !manual {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lookup := m.Lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupTXT
	}
	timeout, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	values, err := lookup(timeout, selector+"._domainkey."+name+".")
	if err != nil {
		var dns *net.DNSError
		if errors.As(err, &dns) && dns.IsNotFound {
			values = nil
		} else {
			return false, err
		}
	}
	valid := len(values) == 1 && matchesTXT(values[0], record)
	result, err := db.ExecContext(ctx, `UPDATE smtp_signing_domains SET verified_at=CASE WHEN $3 THEN COALESCE(verified_at,now()) WHEN failures<2 THEN verified_at END, failures=CASE WHEN $3 THEN 0 ELSE failures+1 END WHERE domain=$1 AND selector=$2 AND checked_at=$4`, name, selector, valid, checked)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return valid && n == 1, err
}

func (m Manager) Sign(ctx context.Context, workspace, from string, raw []byte) ([]byte, error) {
	at := strings.LastIndexByte(from, '@')
	if at < 1 {
		return raw, nil
	}
	name, err := Normalize(from[at+1:])
	if err != nil {
		return raw, nil
	}
	db, err := m.Workspaces.GetConnection(ctx, workspace)
	if err != nil {
		return nil, err
	}
	var d Domain
	var secret string
	err = db.QueryRowContext(ctx, `SELECT domain,selector,record,verified_at IS NOT NULL,encrypted_key FROM smtp_signing_domains WHERE domain=$1`, name).Scan(&d.Name, &d.Selector, &d.Record, &d.Verified, &secret)
	if errors.Is(err, sql.ErrNoRows) {
		return raw, nil
	}
	if err != nil {
		return nil, err
	}
	if !d.Verified {
		ok, err := m.Check(ctx, db, name, false)
		if err != nil || !ok {
			return raw, nil
		}
		// The next query checks the selector again in case of concurrent rotation.
	}
	return m.signVerified(ctx, db, workspace, d, secret, raw)
}
func (m Manager) signVerified(ctx context.Context, db *sql.DB, workspace string, d Domain, secret string, raw []byte) ([]byte, error) {
	if !d.Verified {
		var verified bool
		if err := db.QueryRowContext(ctx, "SELECT verified_at IS NOT NULL FROM smtp_signing_domains WHERE domain=$1 AND selector=$2", d.Name, d.Selector).Scan(&verified); err != nil || !verified {
			return raw, nil
		}
	}
	ws, err := m.Workspaces.GetByID(ctx, workspace)
	if err != nil {
		return nil, err
	}
	encoded, err := crypto.DecryptFromHexString(secret, ws.Settings.SecretKey)
	if err != nil {
		return nil, errors.New("cannot decrypt signing key")
	}
	der, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	key, err := x509.ParsePKCS1PrivateKey(der)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = dkim.Sign(&out, bytes.NewReader(raw), &dkim.SignOptions{Domain: d.Name, Selector: d.Selector, Signer: key, HeaderCanonicalization: dkim.CanonicalizationRelaxed, BodyCanonicalization: dkim.CanonicalizationRelaxed, HeaderKeys: []string{"From", "To", "Subject", "Date", "Message-ID", "MIME-Version", "Content-Type", "Content-Transfer-Encoding", "Reply-To", "List-Unsubscribe", "List-Unsubscribe-Post"}})
	return out.Bytes(), err
}

// Refresh checks a bounded batch of least recently checked selectors.
// Close the cursor before updates so a pool with one connection still works.
func (m Manager) Refresh(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT domain FROM smtp_signing_domains WHERE checked_at IS NULL OR checked_at<now()-interval '12 hours' ORDER BY checked_at NULLS FIRST LIMIT 50`)
	if err != nil {
		return err
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		names = append(names, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var failures []error
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := m.Check(ctx, db, name, false); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func matchesTXT(value, expected string) bool {
	// TXT fragments are concatenated by the resolver. Whitespace is
	// insignificant in the key data but the base64 alphabet is case sensitive.
	tags := map[string]string{}
	for _, pair := range strings.Split(value, ";") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		key, data, ok := strings.Cut(pair, "=")
		if !ok {
			return false
		}
		key = strings.TrimSpace(key)
		if _, dup := tags[key]; dup {
			return false
		}
		tags[key] = strings.Join(strings.Fields(data), "")
	}
	_, pub, ok := strings.Cut(expected, "p=")
	return ok && tags["p"] != "" && tags["p"] == pub && (tags["v"] == "" || tags["v"] == "DKIM1") && (tags["k"] == "" || tags["k"] == "rsa")
}

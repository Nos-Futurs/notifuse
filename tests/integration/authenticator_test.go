package integration

import (
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuthenticator(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	u, err := f.CreateUser()
	require.NoError(t, err)
	c := suite.APIClient
	require.NoError(t, c.Login(u.Email, "password"))
	type body = map[string]any
	post := func(op string, input body, status int) body {
		t.Helper()
		r, err := c.Post("/api/user."+op, input)
		require.NoError(t, err)
		defer r.Body.Close()
		var reply body
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reply))
		require.Equal(t, status, r.StatusCode, op)
		return reply
	}
	setup := post("twoFactor.setup", body{}, 200)
	secret := setup["secret"].(string)
	db := suite.DBManager.GetDB()
	var sealed string
	require.NoError(t, db.QueryRow("SELECT seed FROM authenticators WHERE user_id=$1", u.ID).Scan(&sealed))
	require.NotContains(t, sealed, secret)
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	codes := post("twoFactor.enable", body{"code": code}, 200)["recovery_codes"].([]any)
	require.Len(t, codes, 10)
	post("twoFactor.setup", body{}, 400)
	login := func(email string) body {
		magic := post("signin", body{"email": email}, 200)["code"]
		r := post("verify", body{"email": email, "code": magic}, 200)
		require.Nil(t, r["token"])
		require.Nil(t, r["user"])
		require.Equal(t, true, r["two_factor_required"])
		return r
	}
	challenge := login(u.Email)["challenge_token"]
	post("twoFactor.verify", body{"challenge_token": challenge, "code": code}, 400)
	var wg sync.WaitGroup
	var successes atomic.Int32
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := c.Post("/api/user.twoFactor.verify", body{"challenge_token": challenge, "recovery_code": codes[0]})
			if e != nil {
				t.Error(e)
				return
			}
			defer r.Body.Close()
			if r.StatusCode == 200 {
				successes.Add(1)
			} else if r.StatusCode != 400 {
				t.Errorf("status %d", r.StatusCode)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), successes.Load())
	next := login(u.Email)["challenge_token"]
	post("twoFactor.verify", body{"challenge_token": next, "recovery_code": codes[0]}, 400)
	verified := post("twoFactor.verify", body{"challenge_token": next, "recovery_code": codes[1]}, 200)
	require.NotEmpty(t, verified["token"])
	c.SetToken(verified["token"].(string))
	replacement := post("twoFactor.regenerateRecoveryCodes", body{"recovery_code": codes[2]}, 200)["recovery_codes"].([]any)
	require.Len(t, replacement, 10)
	post("twoFactor.disable", body{"recovery_code": codes[3]}, 400)
	post("twoFactor.disable", body{"recovery_code": replacement[0]}, 200)
	_, err = db.Exec("UPDATE authenticator_policy SET required=true")
	require.NoError(t, err)
	defer db.Exec("UPDATE authenticator_policy SET required=false")
	other, err := f.CreateUser()
	require.NoError(t, err)
	pending := login(other.Email)
	require.Equal(t, true, pending["enrollment_required"])
	code, err = totp.GenerateCode(pending["secret"].(string), time.Now())
	require.NoError(t, err)
	enrolled := post("twoFactor.verify", body{"challenge_token": pending["challenge_token"], "code": code}, 200)
	require.NotEmpty(t, enrolled["token"])
	c.SetToken(enrolled["token"].(string))
	post("twoFactor.disable", body{"recovery_code": enrolled["recovery_codes"].([]any)[0]}, 403)
	post("twoFactor.policy", body{"require_two_factor": false}, 403)
	pending = login(other.Email)
	_, err = db.Exec("UPDATE authenticator_challenges SET expires_at=now()-interval '1 second'")
	require.NoError(t, err)
	post("twoFactor.verify", body{"challenge_token": pending["challenge_token"], "recovery_code": enrolled["recovery_codes"].([]any)[0]}, 400)

	require.Len(t, enrolled["recovery_codes"], 10)
}

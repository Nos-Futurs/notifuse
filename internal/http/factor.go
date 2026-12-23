package http

import (
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/factor"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"net/http"
	"os"
	"strings"
)

type FactorHandler struct {
	Service factor.Service
	Config  *config.Config
	Auth    domain.AuthService
	Repo    domain.UserRepository
	Secret  func() ([]byte, error)
}

func (h *FactorHandler) Register(mux *http.ServeMux, u *UserHandler, ws *WorkspaceHandler) {
	h.Service.Required = strings.EqualFold(os.Getenv("REQUIRE_TWO_FACTOR"), "true")
	restrict := middleware.RestrictedInDemo(h.Config.IsDemo())
	if !h.Config.IsDemo() {
		u.factor = h
		ws.factor = h
	}
	auth := middleware.NewAuthMiddleware(h.Secret).RequireAuth()
	for _, op := range []string{"status", "verify", "setup", "enable", "regenerateRecoveryCodes", "disable", "reset", "policy"} {
		path := "/api/user.twoFactor." + op
		if op == "reset" {
			path = "/api/users.resetTwoFactor"
		}
		var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if err := h.handle(w, r, op); err != nil {
				switch err {
				case factor.ErrSlow:
					WriteJSONError(w, err.Error(), 429)
				case factor.ErrPolicy:
					WriteJSONError(w, err.Error(), 403)
				case factor.ErrInvalid, factor.ErrEnabled:
					WriteJSONError(w, err.Error(), 400)
				default:
					WriteJSONError(w, "Could not complete verification", 500)
				}
			}
		})
		if op != "verify" {
			handler = auth(handler)
		}
		mux.Handle(path, restrict(handler))
	}
}

func (h *FactorHandler) challenge(w http.ResponseWriter, r *http.Request, response *domain.AuthResponse) bool {
	if h == nil {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	if response == nil || response.SessionID == "" || response.User.Type != domain.UserTypeUser {
		WriteJSONError(w, "Invalid user session", 403)
		return true
	}
	c, err := h.Service.Begin(r.Context(), response.User.ID, response.SessionID, response.User.Email, true)
	if err != nil {
		WriteJSONError(w, "Could not verify session", 500)
		return true
	}
	if c == nil {
		return false
	}
	writeJSON(w, 200, c)
	return true
}

func (h *FactorHandler) handle(w http.ResponseWriter, r *http.Request, op string) error {
	var body struct {
		factor.Proof
		ID      string `json:"user_id"`
		Email   string `json:"email"`
		Require *bool  `json:"require_two_factor"`
	}
	ctx := r.Context()
	if op == "status" {
		if r.Method != "GET" {
			WriteJSONError(w, "GET required", 405)
			return nil
		}
	} else {
		if r.Method != "POST" {
			WriteJSONError(w, "POST required", 405)
			return nil
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			return factor.ErrInvalid
		}
	}
	if op == "verify" {
		result, err := h.Service.Verify(ctx, op, "", "", body.Proof)
		if err != nil {
			return err
		}
		user, err := h.Auth.VerifyUserSession(ctx, result.User, result.Session)
		if err != nil || user == nil || user.Type != domain.UserTypeUser {
			return factor.ErrInvalid
		}
		session, err := h.Repo.GetSessionByID(ctx, result.Session)
		if err != nil {
			return factor.ErrInvalid
		}
		token := h.Auth.GenerateUserAuthToken(user, session.ID, session.ExpiresAt)
		writeJSON(w, 200, map[string]any{"token": token, "expires_at": session.ExpiresAt, "user": user, "recovery_codes": result.Codes})
		return nil
	}
	user, err := h.Auth.AuthenticateUserFromContext(ctx)
	sid, _ := ctx.Value(domain.SessionIDKey).(string)
	if err != nil {
		if !writeServiceError(w, err, "Access denied") {
			WriteJSONError(w, "Could not verify session", 500)
		}
		return nil
	}
	if user == nil || sid == "" || user.Type != domain.UserTypeUser {
		WriteJSONError(w, "A console session is required", 403)
		return nil
	}
	switch op {
	case "status":
		status, err := h.Service.Status(ctx, user.ID)
		if err != nil {
			return err
		}
		writeJSON(w, 200, status)
		return nil
	case "setup":
		challenge, err := h.Service.Begin(ctx, user.ID, sid, user.Email, false)
		if err != nil {
			return err
		}
		writeJSON(w, 200, challenge)
		return nil
	case "policy", "reset":
		if !h.Config.IsRootEmail(user.Email) {
			WriteJSONError(w, "Root access required", 403)
			return nil
		}
		if op == "policy" && (h.Service.Required || body.Require == nil) {
			return factor.ErrPolicy
		}
		if op == "reset" && body.Email == "" && body.ID == "" {
			return factor.ErrInvalid
		}
	}
	result, err := h.Service.Verify(ctx, op, user.ID, sid, body.Proof)
	if err != nil {
		return err
	}
	switch op {
	case "policy":
		_, err = h.Service.DB.ExecContext(ctx, "UPDATE authenticator_policy SET required=$1", *body.Require)
	case "reset":
		var target *domain.User
		if body.ID != "" {
			target, err = h.Repo.GetUserByID(ctx, body.ID)
		} else {
			target, err = h.Repo.GetUserByEmail(ctx, body.Email)
		}
		if err != nil || target == nil || target.ID == user.ID || target.Type != domain.UserTypeUser || h.Config.IsRootEmail(target.Email) || (body.Email != "" && !strings.EqualFold(target.Email, body.Email)) {
			return factor.ErrInvalid
		}
		tx, err := h.Service.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx, "DELETE FROM authenticators WHERE user_id=$1", target.ID); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM user_sessions WHERE user_id=$1", target.ID); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	writeJSON(w, 200, map[string]any{"success": true, "recovery_codes": result.Codes})
	return nil
}

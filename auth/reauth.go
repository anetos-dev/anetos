// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"net/http"
	"time"

	"anetos.dev/anetos/cache"
	"anetos.dev/anetos/session"
	"anetos.dev/anetos/web/ratelimit"
)

// ErrNotReauthenticated is returned by actions that need the user to
// prove who they are again in the same request ([Auth.Reauthenticate]),
// such as transferring an org. 403.
var ErrNotReauthenticated error = &statusError{http.StatusForbidden, "auth: confirm your password (and two-factor code) for this action"}

// Reauthenticate checks again, in this request, that the logged-in user
// is who they say: their password, and their two-factor code (or a
// recovery code) when two-factor authentication is on. If both are right,
// [Reauthenticated] reports true for the rest of the request, and only
// for it: an action that asks for it, such as transferring an org, needs
// the password in its own request, never a confirmation from earlier. A
// user without a password (logging in with Google, say) has none to give:
// for them, having logged in within AUTH_CONFIRM_TTL counts instead, with
// the code when two-factor authentication is on. It fails with
// [ErrInvalidCredentials], [ErrTwoFactorRequired] (no code given),
// [ErrInvalidCode], or a [*ThrottledError], with the budgets of
// [Auth.CheckPassword] and of two-factor codes; and while impersonating
// another user.
//
//	if err := a.Reauthenticate(c, in.Password, in.Code); err != nil {
//		return err
//	}
//	err = orgs.StartTransfer(c, org, in.To, in.Slug)
func (a *Auth[U]) Reauthenticate(ctx context.Context, pw, code string) error {
	st := stateFrom(ctx)
	if st == nil {
		return errNoMiddleware
	}
	u, err := Current[U](ctx) // as stored, never a caller's copy
	if err != nil {
		return err
	}
	id := u.AuthID()
	if s := session.From(ctx); s != nil && s.GetString(keyImpersonator) != "" {
		return errConfirmActing
	}
	if u.AuthPassword() != "" {
		if err := a.CheckPassword(ctx, u, pw); err != nil {
			return err
		}
	} else if !a.PasswordConfirmed(ctx) {
		return ErrInvalidCredentials // log in again first
	}
	if err := a.checkReauthCode(ctx, u, code); err != nil {
		return err
	}
	st.mu.Lock()
	st.reauth = id
	st.mu.Unlock()
	return nil
}

// checkReauthCode checks u's two-factor code, if two-factor
// authentication is on, with the login's budget and lock: a code is used
// once.
func (a *Auth[U]) checkReauthCode(ctx context.Context, u U, code string) error {
	if a.users.TwoFactor == nil {
		return nil
	}
	st, err := a.twoFactor(u)
	if err != nil {
		return err
	}
	if st == nil || !st.Confirmed {
		return nil
	}
	if code == "" {
		return ErrTwoFactorRequired
	}
	id := u.AuthID()
	key := "auth:2fa\x00" + id
	limit := ratelimit.PerMinute(a.cfg.Throttle)
	dayKey, perDay := "auth:2fa-day\x00"+id, ratelimit.PerDay(codesPerDay)
	if res, err := ratelimit.Check(ctx, dayKey, perDay); err != nil {
		return err
	} else if !res.Allowed {
		return &ThrottledError{RetryAfter: res.RetryAfter()}
	}
	if err := a.hit(ctx, key, limit); err != nil {
		return err
	}
	err = cache.WithLock(ctx, twoFactorLock(id), 10*time.Second, func(ctx context.Context) error {
		fresh, err := a.users.ByID(ctx, id)
		if err != nil {
			return err
		}
		st, err := a.twoFactor(fresh)
		if err != nil {
			return err
		}
		if st == nil || !st.Confirmed {
			return nil // turned off meanwhile: the password was enough
		}
		if step, ok := checkTOTP(st.Secret, code, a.now(), st.LastStep); ok {
			st.LastStep = step
		} else if i := matchRecovery(st.Codes, code); i >= 0 {
			st.Codes = append(st.Codes[:i:i], st.Codes[i+1:]...)
		} else {
			a.log.WarnContext(ctx, "auth: a wrong two-factor code", "user", id)
			if _, err := ratelimit.Hit(ctx, dayKey, perDay); err != nil {
				return err
			}
			return ErrInvalidCode
		}
		return a.saveTwoFactor(ctx, fresh, st)
	})
	if err != nil {
		return err
	}
	a.clearHits(ctx, limit, key)
	a.clearHits(ctx, perDay, dayKey)
	return nil
}

// Reauthenticated reports whether the request's logged-in user proved who
// they are in this request ([Auth.Reauthenticate]).
func Reauthenticated(ctx context.Context) bool {
	st := stateFrom(ctx)
	if st == nil {
		return false
	}
	id, err := CurrentID(ctx)
	if err != nil {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.reauth != "" && st.reauth == id
}

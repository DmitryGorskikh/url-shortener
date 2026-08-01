package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

const (
	cookieName = "auth"
	secretKey  = "super-secret-signing-key"
)

type contextKey string

const (
	userIDKey        contextKey = "userID"
	authenticatedKey contextKey = "authenticated"
)

func sign(userID string) string {
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write([]byte(userID))
	return hex.EncodeToString(h.Sum(nil))
}

func newUserID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func parse(value string) (string, bool) {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) != 2 {
		return "", false
	}
	userID, signature := parts[0], parts[1]

	if !hmac.Equal([]byte(sign(userID)), []byte(signature)) {
		return "", false
	}
	return userID, true
}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var userID string
		authenticated := false
 
		if c, err := r.Cookie(cookieName); err == nil {
			if id, ok := parse(c.Value); ok {
				userID = id
				authenticated = true
			}
		}
 
		if !authenticated {
			userID = newUserID()
			http.SetCookie(w, &http.Cookie{
				Name:  cookieName,
				Value: userID + "." + sign(userID),
				Path:  "/",
			})
		}
 
		ctx := context.WithValue(r.Context(), userIDKey, userID)
		ctx = context.WithValue(ctx, authenticatedKey, authenticated)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func UserID(ctx context.Context) string {
	id, _ := ctx.Value(userIDKey).(string)
	return id
}

func Authenticated(ctx context.Context) bool {
	ok, _ := ctx.Value(authenticatedKey).(bool)
	return ok
}
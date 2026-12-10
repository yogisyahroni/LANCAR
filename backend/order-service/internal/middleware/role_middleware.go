package middleware

import "net/http"

// RequireRoles rejects a request whose authenticated role is not in the allow
// list. The admin surface in this service used to rely on authentication alone,
// which meant any signed-in customer or courier holding a valid token could
// reach /api/v1/admin/ride/*. Authorisation and authentication are different
// questions, and the answer to the second must not be "anyone".
//
// The response uses the same JSON envelope as the rest of the service so a
// client never has to parse plain text to learn it was refused.
func RequireRoles(allowedRoles ...string) func(http.HandlerFunc) http.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedRoles))
	for _, role := range allowedRoles {
		allowed[role] = struct{}{}
	}

	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			role := GetRoleFromContext(r.Context())
			if _, ok := allowed[role]; !ok {
				WriteError(w, http.StatusForbidden, "ERR_FORBIDDEN", "Forbidden: insufficient role", GetCorrelationID(r.Context()))
				return
			}
			next.ServeHTTP(w, r)
		}
	}
}

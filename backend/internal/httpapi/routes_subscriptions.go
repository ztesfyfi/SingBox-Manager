package httpapi

import "net/http"

func registerSubscriptionRoutes(mux *http.ServeMux, auth *authAPI, subscriptions *subscriptionAPI) {
	protected := func(handler http.HandlerFunc) http.Handler {
		return auth.requireSession(handler)
	}
	mux.Handle("GET /api/v1/subscriptions", protected(subscriptions.list))
	mux.Handle("POST /api/v1/subscriptions", protected(subscriptions.create))
	mux.Handle("POST /api/v1/subscriptions/{id}/rotate", protected(subscriptions.rotate))
	mux.Handle("PUT /api/v1/subscriptions/{id}/entries", protected(subscriptions.setEntries))
	mux.Handle("POST /api/v1/subscriptions/{id}/revoke", protected(subscriptions.revoke))
	mux.HandleFunc("GET /sub/{token}", subscriptions.serve)
}

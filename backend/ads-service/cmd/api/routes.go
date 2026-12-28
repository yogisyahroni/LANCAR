package main

import (
	"net/http"

	"tembus/ads-service/internal/handler"
	"tembus/ads-service/internal/middleware"
)

func newMux(h *handler.AdsHandler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"ads-service"}`))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ready","service":"ads-service"}`))
	})
	mux.HandleFunc("/api/v1/merchant/ads", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.CreateCampaign(w, r)
			return
		}
		if r.Method == http.MethodGet {
			h.ListMerchantCampaigns(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/merchant/ads/{id}/lifecycle", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.Transition(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/merchant/ads/{id}/active", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.SetActive(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/merchant/ads/performance", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			h.MerchantPerformance(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/merchant/ads/{id}/clone", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.Clone(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/ads/placements/{placement}", middleware.RequireMethod(http.MethodGet, h.Placement))
	mux.HandleFunc("/api/v1/ads/{event}", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && (r.PathValue("event") == "impressions" || r.PathValue("event") == "clicks") {
			if r.PathValue("event") == "impressions" {
				r.SetPathValue("event", "impression")
			} else {
				r.SetPathValue("event", "click")
			}
			h.Event(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/ads/experiments/exposures", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.ExperimentExposure(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/internal/v1/ads/conversions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.ServerConversion(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/admin/ads/campaigns", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			h.AdminCampaigns(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/admin/ads/campaigns/{id}/suspend", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.AdminSuspend(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/admin/ads/campaigns/{id}/moderation", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.AdminModerate(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/admin/ads/campaigns/{id}/billing-adjustment", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.AdminBillingAdjustment(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/admin/ads/policy/proposals", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.AdminPolicyProposal(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/admin/ads/debug", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			h.AdminDebug(w, r)
			return
		}
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	})
	mux.HandleFunc("/api/v1/admin/ads/inventory", middleware.RequireMethod(http.MethodGet, h.Inventory))
	mux.HandleFunc("/api/v1/admin/ads/audit", middleware.RequireMethod(http.MethodGet, h.Audit))
	return mux
}

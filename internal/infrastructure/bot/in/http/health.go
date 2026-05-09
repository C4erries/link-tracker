package httpin

import (
	"encoding/json"
	"errors"
	"net/http"
)

const healthPath = "/health"

type healthResponse struct {
	Status string `json:"status"`
}

func RegisterHealthRoute(mux *http.ServeMux) error {
	if mux == nil {
		return errors.New("serve mux is nil")
	}

	mux.HandleFunc(healthPath, serveHealth)

	return nil
}

func serveHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(healthResponse{Status: "ok"})
}

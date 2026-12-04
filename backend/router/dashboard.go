package router

import (
	"net/http"
	"time"
)

func (a *App) dashboard(w http.ResponseWriter, _ *http.Request) {
	environments, err := a.store.ListEnvironments()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	agents, err := a.store.ListAgents()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	targets, err := a.store.ListNginxTargets()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	enabledEnvironments := 0
	for _, env := range environments {
		if env.Enabled {
			enabledEnvironments++
		}
	}
	enabledTargets := 0
	for _, target := range targets {
		if target.Enabled {
			enabledTargets++
		}
	}
	onlineAgents := 0
	for _, agent := range agents {
		if a.agents.Online(agent.ID) {
			onlineAgents++
		}
	}
	cutoff := time.Now().UTC().Add(-24 * time.Hour).Format(time.RFC3339)
	operations, success, failed, err := a.store.OperationStats24h(cutoff)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	activeChanges, err := a.store.CountActiveNginxChanges()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	recent, err := a.store.RecentOperations(8)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	trend, err := a.store.OperationTrend(14)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	recentAudits, err := a.store.ListAudit(8)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	successRate := 0
	if total := success + failed; total > 0 {
		successRate = success * 100 / total
	}
	writeOK(w, map[string]any{
		"environments": map[string]int{"total": len(environments), "enabled": enabledEnvironments},
		"agents":       map[string]int{"total": len(agents), "online": onlineAgents},
		"nginxTargets": map[string]int{"total": len(targets), "enabled": enabledTargets},
		"operations24h": map[string]int{
			"operations": operations, "success": success, "failed": failed, "successRate": successRate,
		},
		"activeNginxChanges": activeChanges,
		"operationTrend":     trend,
		"recentOperations":   recent,
		"recentAudits":       recentAudits,
	})
}

package app

import "net/http"

func (a *App) handleCPAMCConfig(w http.ResponseWriter, r *http.Request) error {
	if err := requireMethod(r, http.MethodGet); err != nil {
		return err
	}
	if _, err := a.permissionUser(r.Context(), r, permissionSettingsManage); err != nil {
		return err
	}
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"cpamc_url": cfg.CPAMCURL})
	return nil
}

func (a *App) handleUserDefaults(w http.ResponseWriter, r *http.Request) error {
	if err := requireMethod(r, http.MethodGet); err != nil {
		return err
	}
	if _, err := a.permissionUser(r.Context(), r, permissionUsersManage); err != nil {
		return err
	}
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"new_user_quota_unlimited":  cfg.NewUserQuota.Unlimited,
		"new_user_quota_daily_usd":  cfg.NewUserQuota.DailyUSD,
		"new_user_quota_weekly_usd": cfg.NewUserQuota.WeeklyUSD,
	})
	return nil
}

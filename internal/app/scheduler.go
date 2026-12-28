package app

import (
	"context"
	"time"

	"github.com/magalab/fly/internal/config"
	"github.com/magalab/fly/internal/sync/webdav"
)

// StartScheduler launches a lightweight background loop for periodic subscription
// refresh and automatic WebDAV sync based on AppSettings intervals.
func (s *Service) StartScheduler(onEvent func(msg string)) {
	s.StopScheduler()

	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.stopSched = cancel
	s.mu.Unlock()

	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		var lastSubCheck, lastSyncCheck time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				st := s.Store.Settings()

				if st.AutoUpdateSubHours > 0 {
					interval := time.Duration(st.AutoUpdateSubHours) * time.Hour
					if lastSubCheck.IsZero() || now.Sub(lastSubCheck) >= interval {
						lastSubCheck = now
						s.autoRefreshRemoteProfiles(ctx, interval, onEvent)
					}
				}

				if st.AutoSyncWebDAVMins > 0 && st.WebDAVURL != "" {
					interval := time.Duration(st.AutoSyncWebDAVMins) * time.Minute
					if lastSyncCheck.IsZero() || now.Sub(lastSyncCheck) >= interval {
						lastSyncCheck = now
						syncCtx, syncCancel := context.WithTimeout(ctx, 30*time.Second)
						res, err := s.SyncWebDAV(syncCtx, webdav.StrategyAuto)
						syncCancel()
						if err == nil && res.Action != webdav.ActionNoop && onEvent != nil {
							onEvent("自动同步: " + res.Message)
						}
					}
				}
			}
		}
	}()
}

// StopScheduler terminates the background scheduler if running.
func (s *Service) StopScheduler() {
	s.mu.Lock()
	cancel := s.stopSched
	s.stopSched = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Service) autoRefreshRemoteProfiles(ctx context.Context, minAge time.Duration, onEvent func(string)) {
	for _, p := range s.Store.List() {
		if p.Type != config.ProfileRemote || p.Source == "" {
			continue
		}
		if time.Since(p.LastUpdated) < minAge {
			continue
		}
		reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		updated, err := s.RefreshSubscription(reqCtx, p.ID)
		cancel()
		if err == nil && onEvent != nil {
			onEvent("已自动更新订阅: " + updated.Name)
		}
	}
}

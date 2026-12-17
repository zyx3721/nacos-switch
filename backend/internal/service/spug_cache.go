package service

import (
	"context"
	"fmt"
	"time"

	"nacos-switch-backend/internal/spug"
)

type spugDataEntry struct {
	value     any
	expiresAt time.Time
}

func (s *SpugService) dataKey(kind string) string {
	s.mu.Lock()
	key := s.cacheKey
	s.mu.Unlock()
	if key == "" {
		key = "default"
	}
	return key + "|" + kind
}

func (s *SpugService) cacheTTL() time.Duration {
	cfg, err := s.store.GetSpugConfig()
	if err != nil {
		return time.Minute
	}
	minutes := cfg.CacheMinutes
	if minutes <= 0 {
		minutes = 60
	}
	return time.Duration(minutes) * time.Minute
}

func (s *SpugService) getData(key string) (any, bool) {
	s.dataMu.Lock()
	defer s.dataMu.Unlock()
	entry, ok := s.data[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		delete(s.data, key)
		return nil, false
	}
	return entry.value, true
}

func (s *SpugService) setData(key string, value any) {
	ttl := s.cacheTTL()
	s.dataMu.Lock()
	if s.data == nil {
		s.data = make(map[string]spugDataEntry)
	}
	s.data[key] = spugDataEntry{value: value, expiresAt: time.Now().Add(ttl)}
	s.dataMu.Unlock()
}

func (s *SpugService) clearData() {
	s.dataMu.Lock()
	s.data = nil
	s.dataMu.Unlock()
}

func (s *SpugService) cachedApps(ctx context.Context, client *spug.Client) ([]spug.App, error) {
	key := s.dataKey("apps")
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.App); ok {
			return items, nil
		}
	}
	items, err := client.ListApps(ctx)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedHosts(ctx context.Context, client *spug.Client) ([]spug.Host, error) {
	key := s.dataKey("hosts")
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.Host); ok {
			return items, nil
		}
	}
	items, err := client.ListHosts(ctx)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedEnvironments(ctx context.Context, client *spug.Client) ([]spug.Environment, error) {
	key := s.dataKey("environments")
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.Environment); ok {
			return items, nil
		}
	}
	items, err := client.ListEnvironments(ctx)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedDeployList(ctx context.Context, client *spug.Client, appID int64) ([]spug.Deploy, error) {
	key := s.dataKey(fmt.Sprintf("deploys:%d", appID))
	if value, ok := s.getData(key); ok {
		if items, ok := value.([]spug.Deploy); ok {
			return items, nil
		}
	}
	items, err := s.deployList(ctx, client, appID)
	if err != nil {
		return nil, err
	}
	s.setData(key, items)
	return items, nil
}

func (s *SpugService) cachedVersions(ctx context.Context, client *spug.Client, deployID int64) (spug.Versions, error) {
	key := s.dataKey(fmt.Sprintf("versions:%d", deployID))
	if value, ok := s.getData(key); ok {
		if versions, ok := value.(spug.Versions); ok {
			return versions, nil
		}
	}
	versions, err := client.ListVersions(ctx, deployID)
	if err != nil {
		return spug.Versions{}, err
	}
	s.setData(key, versions)
	return versions, nil
}

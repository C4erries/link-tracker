package cache

import "context"

// NoopCache used when cache.enabled = false.
type NoopCache struct{}

func (NoopCache) Get(_ context.Context, _ string) (string, bool, error) {
	return "", false, nil
}

func (NoopCache) Put(_ context.Context, _, _ string) error {
	return nil
}

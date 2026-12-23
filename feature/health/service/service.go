package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"pkgsilo/feature/health/repository"
)

// checkTimeout bounds each component check, so a hanging dependency is reported as unhealthy
// instead of stalling the health check.
const checkTimeout = 2 * time.Second

// HealthService checks the health of pkgsilo.
type HealthService interface {
	// Check checks every component. A failing component is a result, not an error.
	Check(ctx context.Context) Health
}

type healthService struct {
	repo    repository.HealthRepository
	storage repository.StorageRepository
}

// NewHealthService returns a HealthService that reaches the database through repo and the storage of the files
// through storage.
func NewHealthService(repo repository.HealthRepository, storage repository.StorageRepository) HealthService {
	return &healthService{repo: repo, storage: storage}
}

func (s *healthService) Check(ctx context.Context) Health {
	var database, storage Component
	// At the same time, so that several hanging components take no longer than one.
	var wg sync.WaitGroup
	wg.Go(func() { database = checkComponent(ctx, "database", s.repo.Ping) })
	wg.Go(func() { storage = checkComponent(ctx, "storage", s.storage.Check) })
	wg.Wait()

	health := Health{Status: StatusHealthy, Components: []Component{database, storage}}
	for _, c := range health.Components {
		if c.Status != StatusHealthy {
			health.Status = StatusUnhealthy
		}
	}

	return health
}

// checkComponent returns the health of the component name, which is healthy unless check fails within checkTimeout.
func checkComponent(ctx context.Context, name string, check func(context.Context) error) Component {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	if err := check(ctx); err != nil {
		return Component{Name: name, Status: StatusUnhealthy, Cause: fmt.Errorf("check %s: %w", name, err)}
	}

	return Component{Name: name, Status: StatusHealthy}
}

// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of the
// License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

package recommendations

import (
	"context"
	"time"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/gp"
	"go.uber.org/zap"
)

// loadTimeout bounds one background snapshot run. It is longer than any
// HTTP request timeout on purpose: a slow scan keeps going after the request
// that started it gives up, and the next request gets the result.
const loadTimeout = 10 * time.Minute

// Service caches the last recommendation snapshot. The catalog scan runs at
// most once at a time; while a snapshot is older than the TTL, callers get
// the old one at once and a refresh runs in the background. Only the first
// call (or a forced refresh) waits for the scan.
type Service struct {
	cfg   config.RecommendationsConfig
	log   *zap.SugaredLogger
	cache *gp.SnapshotCache[*gp.RecommendationSnapshot]
}

func NewService(cfg config.RecommendationsConfig, log *zap.SugaredLogger) *Service {
	return newService(cfg, log, gp.GetRecommendations)
}

func newService(cfg config.RecommendationsConfig, log *zap.SugaredLogger, load func(context.Context, config.RecommendationsConfig) (*gp.RecommendationSnapshot, error)) *Service {
	s := &Service{cfg: cfg, log: log}
	s.cache = gp.NewSnapshotCache(cfg.CacheTTL, loadTimeout, func(ctx context.Context) (*gp.RecommendationSnapshot, error) {
		snapshot, err := load(ctx, cfg)
		if err != nil {
			s.log.Warnf("recommendations snapshot failed: %v", err)
			return nil, err
		}
		s.log.Debugf("recommendations snapshot generated in %dms with %d items", snapshot.DurationMs, len(snapshot.Recommendations))
		return snapshot, nil
	})
	return s
}

// Config returns the thresholds the service was created with.
func (s *Service) Config() config.RecommendationsConfig {
	return s.cfg
}

// Get returns the cached snapshot, or waits for the first one. force waits
// for a new snapshot. The second return value reports whether the result
// came from the cache.
func (s *Service) Get(ctx context.Context, force bool) (*gp.RecommendationSnapshot, bool, error) {
	result, err := s.cache.Get(ctx, force)
	if err != nil {
		return nil, false, err
	}
	return result.Value, result.FromCache, nil
}

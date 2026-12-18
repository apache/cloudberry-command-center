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
	"sync"
	"time"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/gp"
	"go.uber.org/zap"
)

// Service caches the last recommendation snapshot. The expensive catalog
// scan runs on demand and is not repeated until the configured TTL expires or
// the caller asks for a forced refresh.
type Service struct {
	cfg      config.RecommendationsConfig
	log      *zap.SugaredLogger
	mu       sync.Mutex
	snapshot *gp.RecommendationSnapshot
	expires  time.Time
}

func NewService(cfg config.RecommendationsConfig, log *zap.SugaredLogger) *Service {
	return &Service{cfg: cfg, log: log}
}

// Get returns a cached snapshot when one is still valid. The second return
// value reports whether the result came from the cache.
func (s *Service) Get(ctx context.Context, force bool) (*gp.RecommendationSnapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if !force && s.snapshot != nil && now.Before(s.expires) {
		return s.snapshot, true, nil
	}
	snapshot, err := gp.GetRecommendations(ctx, s.cfg)
	if err != nil {
		return nil, false, err
	}
	s.snapshot = snapshot
	s.expires = time.Now().Add(s.cfg.CacheTTL)
	s.log.Debugf("recommendations snapshot generated in %dms with %d items", snapshot.DurationMs, len(snapshot.Recommendations))
	return snapshot, false, nil
}

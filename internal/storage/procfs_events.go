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

package storage

import (
	"sync"
	"time"
)

// SubscribeUpdates returns a small notification channel for newly registered
// procfs snapshots. The returned cancel function is safe to call more than once.
func (p *ProcfsStorage) SubscribeUpdates() (<-chan time.Time, func()) {
	channel := make(chan time.Time, 1)
	p.eventsMx.Lock()
	if p.subscribers == nil {
		p.subscribers = make(map[chan time.Time]struct{})
	}
	p.subscribers[channel] = struct{}{}
	p.eventsMx.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			p.eventsMx.Lock()
			if _, ok := p.subscribers[channel]; ok {
				delete(p.subscribers, channel)
				close(channel)
			}
			p.eventsMx.Unlock()
		})
	}
	return channel, cancel
}

func (p *ProcfsStorage) publishUpdate(statTime time.Time) {
	p.eventsMx.Lock()
	defer p.eventsMx.Unlock()
	for channel := range p.subscribers {
		select {
		case channel <- statTime:
		default:
			// A slow SSE client already has one pending event; the next
			// successful snapshot will notify it again.
		}
	}
}

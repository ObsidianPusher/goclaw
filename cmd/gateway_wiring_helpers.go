package cmd

import (
	"sort"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

// registerToolAliases registers tool aliases in a deterministic order.
// Determinism keeps startup logs and future debug output stable.
func registerToolAliases(reg *tools.Registry, aliases map[string]string) {
	if reg == nil || len(aliases) == 0 {
		return
	}
	keys := make([]string, 0, len(aliases))
	for alias := range aliases {
		keys = append(keys, alias)
	}
	sort.Strings(keys)
	for _, alias := range keys {
		reg.RegisterAlias(alias, aliases[alias])
	}
}

func bindPathAllowableTools(reg *tools.Registry, toolNames []string, prefixes ...string) {
	if reg == nil || len(toolNames) == 0 || len(prefixes) == 0 {
		return
	}
	for _, name := range toolNames {
		if t, ok := reg.Get(name); ok {
			if pa, ok := t.(tools.PathAllowable); ok {
				pa.AllowPaths(prefixes...)
			}
		}
	}
}

func bindConfigPermStoreTools(reg *tools.Registry, toolNames []string, permStore store.ConfigPermissionStore) {
	if reg == nil || permStore == nil || len(toolNames) == 0 {
		return
	}
	for _, name := range toolNames {
		if t, ok := reg.Get(name); ok {
			if cpa, ok := t.(tools.ConfigPermAware); ok {
				cpa.SetConfigPermStore(permStore)
			}
		}
	}
}

func bindMemoryStoreTools(reg *tools.Registry, toolNames []string, memStore store.MemoryStore) {
	if reg == nil || memStore == nil || len(toolNames) == 0 {
		return
	}
	for _, name := range toolNames {
		if t, ok := reg.Get(name); ok {
			if ms, ok := t.(tools.MemoryStoreAware); ok {
				ms.SetMemoryStore(memStore)
			}
		}
	}
}

func bindSessionAndBusTools(reg *tools.Registry, toolNames []string, sessions store.SessionStore, msgBus *bus.MessageBus) {
	if reg == nil || len(toolNames) == 0 {
		return
	}
	for _, name := range toolNames {
		if t, ok := reg.Get(name); ok {
			if sa, ok := t.(tools.SessionStoreAware); ok && sessions != nil {
				sa.SetSessionStore(sessions)
			}
			if ba, ok := t.(tools.BusAware); ok && msgBus != nil {
				ba.SetMessageBus(msgBus)
			}
		}
	}
}

func bindInterceptorTools(reg *tools.Registry, toolNames []string, contextIntc *tools.ContextFileInterceptor, memoryIntc *tools.MemoryInterceptor) {
	if reg == nil || len(toolNames) == 0 {
		return
	}
	for _, name := range toolNames {
		if t, ok := reg.Get(name); ok {
			if ia, ok := t.(tools.InterceptorAware); ok {
				if contextIntc != nil {
					ia.SetContextFileInterceptor(contextIntc)
				}
				if memoryIntc != nil {
					ia.SetMemoryInterceptor(memoryIntc)
				}
			}
		}
	}
}

func subscribeCacheInvalidation(msgBus *bus.MessageBus, subscriberID, kind string, fn func(payload bus.CacheInvalidatePayload, evt bus.Event)) {
	if msgBus == nil || fn == nil {
		return
	}
	msgBus.Subscribe(subscriberID, func(evt bus.Event) {
		if evt.Name != protocol.EventCacheInvalidate {
			return
		}
		payload, ok := evt.Payload.(bus.CacheInvalidatePayload)
		if !ok || payload.Kind != kind {
			return
		}
		fn(payload, evt)
	})
}

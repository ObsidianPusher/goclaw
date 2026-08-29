package cmd

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/agent"
	"github.com/nextlevelbuilder/goclaw/internal/audio"
	"github.com/nextlevelbuilder/goclaw/internal/backup"
	"github.com/nextlevelbuilder/goclaw/internal/bgalert"
	"github.com/nextlevelbuilder/goclaw/internal/bootstrap"
	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/cache"
	"github.com/nextlevelbuilder/goclaw/internal/channels"
	"github.com/nextlevelbuilder/goclaw/internal/channels/discord"
	"github.com/nextlevelbuilder/goclaw/internal/channels/facebook"
	"github.com/nextlevelbuilder/goclaw/internal/channels/feishu"
	"github.com/nextlevelbuilder/goclaw/internal/channels/pancake"
	slackchannel "github.com/nextlevelbuilder/goclaw/internal/channels/slack"
	"github.com/nextlevelbuilder/goclaw/internal/channels/telegram"
	"github.com/nextlevelbuilder/goclaw/internal/channels/whatsapp"
	"github.com/nextlevelbuilder/goclaw/internal/channels/zalo"
	zalopersonal "github.com/nextlevelbuilder/goclaw/internal/channels/zalo/personal"
	"github.com/nextlevelbuilder/goclaw/internal/config"
	"github.com/nextlevelbuilder/goclaw/internal/consolidation"
	"github.com/nextlevelbuilder/goclaw/internal/eventbus"
	"github.com/nextlevelbuilder/goclaw/internal/gateway"
	"github.com/nextlevelbuilder/goclaw/internal/gateway/methods"
	httpapi "github.com/nextlevelbuilder/goclaw/internal/http"
	kg "github.com/nextlevelbuilder/goclaw/internal/knowledgegraph"
	mcpbridge "github.com/nextlevelbuilder/goclaw/internal/mcp"
	"github.com/nextlevelbuilder/goclaw/internal/media"
	"github.com/nextlevelbuilder/goclaw/internal/permissions"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/scheduler"
	"github.com/nextlevelbuilder/goclaw/internal/skills"
	"github.com/nextlevelbuilder/goclaw/internal/store"
	"github.com/nextlevelbuilder/goclaw/internal/tools"
	"github.com/nextlevelbuilder/goclaw/internal/tracing"
	"github.com/nextlevelbuilder/goclaw/internal/vault"
	"github.com/nextlevelbuilder/goclaw/pkg/browser"
	"github.com/nextlevelbuilder/goclaw/pkg/protocol"
)

type gatewayRuntime struct {
	boot *gatewayBootstrap

	cfg       *config.Config
	cfgPath   string
	logTee    *gateway.LogTee
	modelReg  providers.ModelRegistry
	providers *providers.Registry
	workspace string
	dataDir   string

	msgBus          *bus.MessageBus
	domainBus       eventbus.DomainEventBus
	stores          *store.Stores
	traceCollector  *tracing.Collector
	snapshotWorker  *tracing.SnapshotWorker
	toolsReg        *tools.Registry
	execApprovalMgr *tools.ExecApprovalManager
	mcpMgr          *mcpbridge.Manager
	browserMgr      *browser.Manager
	webFetchTool    *tools.WebFetchTool
	ttsTool         *tools.TtsTool
	audioMgr        *audio.Manager
	systemBackupSch *backup.SystemBackupScheduler
	permPE          *permissions.PolicyEngine
	toolPE          *tools.PolicyEngine
	agentCfg        config.AgentDefaults
	redisClient     any
	skillsLoader    *skills.Loader
	hasMemory       bool
	enrichProgress  *vault.EnrichProgress
	enrichWorker    *vault.EnrichWorker
	agentRouter     *agent.Router
	server          *gateway.Server
	contextFileIntc *tools.ContextFileInterceptor
	mcpPool         *mcpbridge.Pool
	mediaStore      *media.Store
	deps            *gatewayDeps
	quotaChecker    *channels.QuotaChecker
	auditCh         chan bus.AuditEventPayload
	sigCh           chan os.Signal
}

func newGatewayRuntime(boot *gatewayBootstrap) *gatewayRuntime {
	return &gatewayRuntime{
		boot:      boot,
		cfg:       boot.cfg,
		cfgPath:   boot.cfgPath,
		logTee:    boot.logTee,
		modelReg:  boot.modelReg,
		providers: boot.providers,
		workspace: boot.workspace,
		dataDir:   boot.dataDir,
	}
}

func (rt *gatewayRuntime) run() {
	rt.initCore()
	defer rt.cleanupCore()

	rt.initKnowledgeAndSkills()
	rt.initServerAndHandlers()
	rt.initLifecycle()
}

func (rt *gatewayRuntime) initCore() {
	rt.msgBus = bus.New()

	rt.domainBus = eventbus.NewDomainEventBus(eventbus.Config{
		QueueSize:   1000,
		WorkerCount: 2,
	})
	rt.domainBus.Start(context.Background())

	rt.stores, rt.traceCollector, rt.snapshotWorker = setupStoresAndTracing(rt.cfg, rt.dataDir, rt.msgBus)
	seedSystemConfigs(rt.stores.SystemConfigs, rt.stores.Tenants, rt.cfg)
	if rt.stores.SystemConfigs != nil {
		if sysConfigs, err := rt.stores.SystemConfigs.List(store.WithTenantID(context.Background(), store.MasterTenantID)); err == nil && len(sysConfigs) > 0 {
			rt.cfg.ApplySystemConfigs(sysConfigs)
			slog.Info("system_configs applied to in-memory config", "keys", len(sysConfigs))
		}
	}

	if rt.stores.Agents != nil {
		if n, err := rt.stores.Agents.ResetStuckSummoning(context.Background()); err != nil {
			slog.Warn("agents.reset_stuck_summoning_failed", "err", err)
		} else if n > 0 {
			slog.Info("agents.reset_stuck_summoning", "count", n)
		}
	}

	rt.toolsReg, rt.execApprovalMgr, rt.mcpMgr, rt.browserMgr, rt.webFetchTool, rt.ttsTool, rt.audioMgr, rt.permPE, rt.toolPE, rt.dataDir, rt.agentCfg = setupToolRegistry(rt.cfg, rt.stores, rt.workspace, rt.providers)

	rt.redisClient = initRedisClient(rt.cfg)
}

func (rt *gatewayRuntime) cleanupCore() {
	if rt.systemBackupSch != nil {
		rt.systemBackupSch.Stop()
	}
	if rt.redisClient != nil {
		shutdownRedis(rt.redisClient)
	}
	if rt.browserMgr != nil {
		rt.browserMgr.Close()
	}
	if rt.mcpMgr != nil {
		rt.mcpMgr.Stop()
	}
	if rt.snapshotWorker != nil {
		rt.snapshotWorker.Stop()
	}
	if rt.traceCollector != nil {
		rt.traceCollector.Stop()
	}
	if rt.domainBus != nil {
		if err := rt.domainBus.Drain(10 * time.Second); err != nil {
			slog.Warn("domain event bus drain timeout", "error", err)
		}
	}
}

func (rt *gatewayRuntime) initKnowledgeAndSkills() {
	if rt.stores.Providers != nil {
		dbGatewayAddr := loopbackAddr(rt.cfg.Gateway.Host, rt.cfg.Gateway.Port)
		registerProvidersFromDB(rt.providers, rt.stores.Providers, rt.stores.ConfigSecrets, dbGatewayAddr, rt.cfg.Gateway.Token, rt.stores.MCP, rt.cfg, rt.modelReg)
	}
	slog.Info("model registry initialized", "anthropic_models", len(rt.modelReg.Catalog("anthropic")), "openai_models", len(rt.modelReg.Catalog("openai")))

	if rt.cfg.Sessions.Scope != "" && rt.cfg.Sessions.Scope != "per-sender" {
		slog.Warn("sessions.scope config is deprecated and ignored — fixed to per-sender", "configured", rt.cfg.Sessions.Scope)
	}
	if rt.cfg.Sessions.DmScope != "" && rt.cfg.Sessions.DmScope != "per-channel-peer" {
		slog.Warn("sessions.dm_scope config is deprecated and ignored — fixed to per-channel-peer", "configured", rt.cfg.Sessions.DmScope)
	}

	bgProvider, bgModel := resolveBackgroundProvider(rt.cfg, rt.providers)
	kgAutoIngest := kg.NewUnifiedKGIngest(rt.stores.KnowledgeGraph, rt.stores.BuiltinTools, rt.stores.SystemConfigs, rt.providers)
	if rt.stores.Episodic != nil {
		if bgProvider != nil {
			cleanupConsolidation := consolidation.Register(consolidation.ConsolidationDeps{
				EpisodicStore:   rt.stores.Episodic,
				MemoryStore:     rt.stores.Memory,
				KGStore:         rt.stores.KnowledgeGraph,
				SessionStore:    rt.stores.Sessions,
				EventBus:        rt.domainBus,
				SystemConfigs:   rt.stores.SystemConfigs,
				Registry:        rt.providers,
				AutoIngest:      kgAutoIngest,
				AlertDeps:       bgalert.AlertDeps{SystemConfigs: rt.stores.SystemConfigs, MsgBus: rt.msgBus},
				AgentStore:      rt.stores.Agents,
				DreamingEnabled: false,
			})
			defer cleanupConsolidation()
			slog.Info("consolidation pipeline registered", "provider", bgProvider.Name(), "model", bgModel)
		} else {
			slog.Warn("consolidation pipeline skipped: no provider available")
		}
	}

	if rt.stores.Vault != nil && rt.providers != nil {
		cleanupVaultEnrich, ep, ew := vault.RegisterEnrichWorker(vault.EnrichWorkerDeps{
			VaultStore:    rt.stores.Vault,
			KGStore:       rt.stores.KnowledgeGraph,
			BuiltinTools:  rt.stores.BuiltinTools,
			SystemConfigs: rt.stores.SystemConfigs,
			Registry:      rt.providers,
			EventBus:      rt.domainBus,
			MsgBus:        rt.msgBus,
			TeamStore:     rt.stores.Teams,
			AlertDeps:     bgalert.AlertDeps{SystemConfigs: rt.stores.SystemConfigs, MsgBus: rt.msgBus},
		})
		rt.enrichProgress = ep
		rt.enrichWorker = ew
		defer cleanupVaultEnrich()
		slog.Info("vault enrichment worker registered (per-tenant provider resolution)")
	}

	loadBootstrapFiles(rt.stores, rt.workspace, rt.agentCfg)
	if count, err := bootstrap.BackfillCapabilities(context.Background(), rt.stores.DB); err != nil {
		slog.Warn("bootstrap: capabilities backfill failed", "error", err)
	} else if count > 0 {
		slog.Info("bootstrap: capabilities backfill complete", "agents", count)
	}

	rt.skillsLoader, _ = setupSkillsSystem(rt.cfg, rt.workspace, rt.dataDir, rt.stores, rt.toolsReg, rt.providers, rt.msgBus)
	rt.hasMemory = wireExtraTools(rt.stores, rt.toolsReg, rt.msgBus, rt.workspace, rt.dataDir, rt.cfg, rt.agentCfg)
}

func (rt *gatewayRuntime) initServerAndHandlers() {
	rt.agentRouter = agent.NewRouter()
	if rt.traceCollector != nil {
		rt.agentRouter.SetTraceCollector(rt.traceCollector)
	}
	slog.Info("agents will be resolved lazily from database")

	rt.server = gateway.NewServer(rt.cfg, rt.msgBus, rt.agentRouter, rt.stores.Sessions, rt.toolsReg)
	rt.server.SetVersion(Version)
	rt.server.SetDB(rt.stores.DB)
	rt.server.SetPolicyEngine(rt.permPE)
	rt.server.SetPairingService(rt.stores.Pairing)
	rt.server.SetMessageBus(rt.msgBus)
	rt.server.SetOAuthHandler(httpapi.NewOAuthHandler(rt.stores.Providers, rt.stores.ConfigSecrets, rt.providers, rt.msgBus))

	if rt.stores.Agents != nil {
		rt.server.SetAgentStore(rt.stores.Agents)
	}

	rt.contextFileIntc, rt.mcpPool, rt.mediaStore = wireExtras(rt.stores, rt.agentRouter, rt.providers, rt.modelReg, rt.msgBus, rt.stores.Sessions, rt.toolsReg, rt.toolPE, rt.skillsLoader, rt.hasMemory, rt.traceCollector, rt.workspace, rt.cfg.Gateway.InjectionAction, rt.cfg, rt.redisClient, rt.domainBus)

	rt.deps = &gatewayDeps{
		cfg:              rt.cfg,
		server:           rt.server,
		msgBus:           rt.msgBus,
		stores:           rt.stores,
		providerRegistry: rt.providers,
		agentRouter:      rt.agentRouter,
		toolsReg:         rt.toolsReg,
		skillsLoader:     rt.skillsLoader,
		enrichProgress:   rt.enrichProgress,
		enrichWorker:     rt.enrichWorker,
		workspace:        rt.workspace,
		dataDir:          rt.dataDir,
		domainBus:        rt.domainBus,
		audioMgr:         rt.audioMgr,
	}

	gatewayAddr := loopbackAddr(rt.cfg.Gateway.Host, rt.cfg.Gateway.Port)
	var mcpToolLister httpapi.MCPToolLister
	if rt.mcpMgr != nil {
		mcpToolLister = rt.mcpMgr
	}
	httpapi.InitGatewayToken(rt.cfg.Gateway.Token)
	exportTokenStore := httpapi.InitExportTokenStore()
	defer exportTokenStore.Stop()

	agentsH, skillsH, tracesH, usersH, mcpH, channelInstancesH, providersH, builtinToolsH, pendingMessagesH, teamEventsH, secureCLIH, secureCLIGrantH, mcpUserCredsH := wireHTTP(rt.stores, rt.cfg.Agents.Defaults.Workspace, rt.dataDir, rt.cfg.ResolvedBundledSkillsDir(), rt.msgBus, rt.toolsReg, rt.providers, rt.modelReg, rt.permPE.IsOwner, gatewayAddr, mcpToolLister, rt.cfg.Runtime.Debug)
	if agentsH != nil {
		agentsH.SetPreviewDeps(rt.toolsReg, rt.skillsLoader)
		var skillAccess store.SkillAccessStore
		if rt.stores.Skills != nil {
			skillAccess, _ = rt.stores.Skills.(store.SkillAccessStore)
		}
		agentsH.SetPreviewStores(rt.stores.Teams, rt.stores.AgentLinks, skillAccess)
		syncCtx := store.WithCrossTenant(context.Background())
		if updated, err := agentsH.SyncWorkspaceRoot(syncCtx, rt.cfg.WorkspacePath()); err != nil {
			slog.Warn("agents.workspace_sync_on_startup_failed", "error", err)
		} else if updated > 0 {
			slog.Info("agents.workspace_sync_on_startup", "updated", updated, "workspace", rt.cfg.WorkspacePath())
		}
	}

	wakeH := httpapi.NewWakeHandler(rt.agentRouter)
	rt.deps.wireHTTPHandlersOnServer(
		httpHandlers{
			agents:           agentsH,
			skills:           skillsH,
			traces:           tracesH,
			users:            usersH,
			mcp:              mcpH,
			channelInstances: channelInstancesH,
			providers:        providersH,
			builtinTools:     builtinToolsH,
			pendingMessages:  pendingMessagesH,
			teamEvents:       teamEventsH,
			secureCLI:        secureCLIH,
			secureCLIGrant:   secureCLIGrantH,
			mcpUserCreds:     mcpUserCredsH,
		},
		wakeH,
		rt.mcpPool,
		rt.mediaStore,
	)

	rt.server.SetBackupHandler(httpapi.NewBackupHandler(rt.cfg, systemDatabaseDSN(rt.cfg, rt.dataDir), Version, rt.permPE.IsOwner))
	rt.server.SetRestoreHandler(httpapi.NewRestoreHandler(rt.cfg, systemDatabaseDSN(rt.cfg, rt.dataDir), rt.permPE.IsOwner))
	rt.server.SetBackupS3Handler(httpapi.NewBackupS3Handler(rt.cfg, systemDatabaseDSN(rt.cfg, rt.dataDir), Version, rt.stores.ConfigSecrets, rt.permPE.IsOwner))
	if rt.stores.Tenants != nil {
		rt.server.SetTenantBackupHandler(httpapi.NewTenantBackupHandler(rt.stores.DB, rt.cfg, rt.stores.Tenants, Version, rt.permPE.IsOwner))
	}

	rt.server.SetLogTee(rt.logTee)
	pairingMethods, cfgPermsMethods := registerAllMethods(rt.server, rt.agentRouter, rt.stores.Sessions, rt.stores.Pairing, rt.cfg, rt.cfgPath, rt.workspace, rt.dataDir, rt.msgBus, rt.execApprovalMgr, rt.stores.Agents, rt.stores.Skills, rt.stores.ConfigSecrets, rt.stores.Teams, rt.contextFileIntc, rt.logTee, rt.stores.ConfigPermissions, rt.stores.SystemConfigs, rt.stores.Tenants, rt.stores.SkillTenantCfgs, rt.audioMgr)
	pairingMethods.SetBroadcaster(rt.server.BroadcastEvent)

	type pairingRequestNotifier interface {
		SetOnRequest(func(code, senderID, channel, chatID string))
	}
	if ps, ok := rt.stores.Pairing.(pairingRequestNotifier); ok {
		ps.SetOnRequest(func(code, senderID, channel, chatID string) {
			rt.server.BroadcastEvent(*protocol.NewEvent(protocol.EventDevicePairReq, map[string]any{
				"code": code, "sender_id": senderID, "channel": channel, "chat_id": chatID,
			}))
		})
	}

	rt.deps.channelMgr = channels.NewManager(rt.msgBus)
	cfgPermsMethods.SetMemberResolver(rt.deps.channelMgr)
	if channelInstancesH != nil {
		channelInstancesH.SetMemberResolver(rt.deps.channelMgr)
	}

	if t, ok := rt.toolsReg.Get("message"); ok {
		if cs, ok := t.(tools.ChannelSenderAware); ok {
			cs.SetChannelSender(rt.deps.channelMgr.SendToChannel)
		}
		if tc, ok := t.(tools.ChannelTenantCheckerAware); ok {
			tc.SetChannelTenantChecker(rt.deps.channelMgr.ChannelTenantID)
		}
	}
	if t, ok := rt.toolsReg.Get("list_group_members"); ok {
		if gl, ok := t.(tools.GroupMemberListerAware); ok {
			gl.SetGroupMemberLister(rt.deps.channelMgr.ListGroupMembers)
		}
	}

	var instanceLoader *channels.InstanceLoader
	if rt.stores.ChannelInstances != nil {
		instanceLoader = channels.NewInstanceLoader(rt.stores.ChannelInstances, rt.stores.Agents, rt.deps.channelMgr, rt.msgBus, rt.stores.Pairing)
		instanceLoader.SetProviderRegistry(rt.providers)
		instanceLoader.SetPendingCompactionConfig(rt.cfg.Channels.PendingCompaction)
		instanceLoader.SetSystemConfigs(rt.stores.SystemConfigs)
		instanceLoader.RegisterFactory(channels.TypeTelegram, telegram.FactoryWithStoresAndAudio(rt.stores.Agents, rt.stores.ConfigPermissions, rt.stores.Teams, rt.stores.SubagentTasks, rt.stores.PendingMessages, rt.audioMgr))
		instanceLoader.RegisterFactory(channels.TypeDiscord, discord.FactoryWithStoresAndAudio(rt.stores.Agents, rt.stores.ConfigPermissions, rt.stores.PendingMessages, rt.audioMgr))
		instanceLoader.RegisterFactory(channels.TypeFeishu, feishu.FactoryWithPendingStoreAndAudio(rt.stores.PendingMessages, rt.audioMgr))
		instanceLoader.RegisterFactory(channels.TypeZaloOA, zalo.Factory)
		instanceLoader.RegisterFactory(channels.TypeZaloPersonal, zalopersonal.FactoryWithPendingStore(rt.stores.PendingMessages))
		instanceLoader.RegisterFactory(channels.TypeWhatsApp, whatsapp.FactoryWithDBAudio(rt.stores.DB, rt.stores.PendingMessages, "sqlite3", rt.audioMgr, rt.stores.BuiltinTools))
		instanceLoader.RegisterFactory(channels.TypeSlack, slackchannel.FactoryWithPendingStore(rt.stores.PendingMessages))
		instanceLoader.RegisterFactory(channels.TypeFacebook, facebook.Factory)
		instanceLoader.RegisterFactory(channels.TypePancake, pancake.Factory)
		if err := instanceLoader.LoadAll(context.Background()); err != nil {
			slog.Error("failed to load channel instances from DB", "error", err)
		}
	}

	registerConfigChannels(rt.cfg, rt.deps.channelMgr, rt.msgBus, rt.stores, instanceLoader, rt.audioMgr)
	wireChannelRPCMethods(rt.server, rt.stores, rt.deps.channelMgr, rt.agentRouter, rt.msgBus, rt.workspace)
	wireChannelEventSubscribers(rt.msgBus, rt.server, rt.stores, rt.deps.channelMgr, instanceLoader, pairingMethods, rt.cfg)

	rt.auditCh = rt.deps.wireAuditSubscriber()
	rt.deps.wireEventSubscribers()
}

func (rt *gatewayRuntime) initLifecycle() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	rt.server.StartUpdateChecker(ctx)

	rt.sigCh = make(chan os.Signal, 1)
	signal.Notify(rt.sigCh, syscall.SIGINT, syscall.SIGTERM)

	if skillsWatcher, err := skills.NewWatcher(rt.skillsLoader); err != nil {
		slog.Warn("skills watcher unavailable", "error", err)
	} else {
		if err := skillsWatcher.Start(ctx); err != nil {
			slog.Warn("skills watcher start failed", "error", err)
		} else {
			defer skillsWatcher.Stop()
		}
	}

	if err := rt.deps.channelMgr.StartAll(ctx); err != nil {
		slog.Error("failed to start channels", "error", err)
	}

	rt.systemBackupSch = backup.NewSystemBackupScheduler(rt.cfg, systemDatabaseDSN(rt.cfg, rt.dataDir), Version, nil)
	rt.systemBackupSch.Start(ctx)

	sched := scheduler.NewScheduler(
		toSchedulerLaneConfigs(rt.cfg.ResolvedSchedulerLaneConfigs()),
		scheduler.DefaultQueueConfig(),
		makeSchedulerRunFunc(rt.agentRouter, rt.cfg),
	)
	defer sched.Stop()

	rt.deps.wireChannelStreamingSubscriber()
	wireSlowToolNotifySubscriber(rt.msgBus)

	consumerTeamStore := rt.stores.Teams

	config.MergeChannelGroupQuotas(rt.cfg)
	if rt.cfg.Gateway.Quota != nil && rt.cfg.Gateway.Quota.Enabled {
		rt.quotaChecker = channels.NewQuotaChecker(rt.stores.DB, *rt.cfg.Gateway.Quota)
		defer rt.quotaChecker.Stop()
		slog.Info("channel quota enabled",
			"default_hour", rt.cfg.Gateway.Quota.Default.Hour,
			"default_day", rt.cfg.Gateway.Quota.Default.Day,
			"default_week", rt.cfg.Gateway.Quota.Default.Week,
		)
	}

	methods.NewQuotaMethods(rt.quotaChecker, rt.stores.DB).Register(rt.server.Router())
	if rt.stores.APIKeys != nil {
		methods.NewAPIKeysMethods(rt.stores.APIKeys).Register(rt.server.Router())
	}

	if rt.stores.Tenants != nil {
		methods.NewTenantsMethods(rt.stores.Tenants, rt.msgBus, rt.workspace).Register(rt.server.Router())
		rt.server.SetTenantsHandler(httpapi.NewTenantsHandler(rt.stores.Tenants, rt.msgBus, rt.workspace))
		rt.server.Router().SetTenantStore(rt.stores.Tenants)
		permCache := cache.NewPermissionCache()
		rt.deps.permCache = permCache
		rt.msgBus.Subscribe("permission-cache", func(e bus.Event) {
			if p, ok := e.Payload.(bus.CacheInvalidatePayload); ok {
				permCache.HandleInvalidation(p)
			}
		})
		rt.server.Router().SetPermissionCache(permCache)
		httpapi.InitTenantStore(rt.stores.Tenants, rt.msgBus)
		httpapi.InitOwnerIDs(rt.cfg.Gateway.OwnerIDs)
	}

	rt.deps.runLifecycle(ctx, cancel, lifecycleDeps{
		sched:             sched,
		quotaChecker:      rt.quotaChecker,
		webFetchTool:      rt.webFetchTool,
		ttsTool:           rt.ttsTool,
		consumerTeamStore: consumerTeamStore,
		auditCh:           rt.auditCh,
		sigCh:             rt.sigCh,
	})
}

func runGateway() {
	boot, err := bootstrapGateway(resolveConfigPath(), verbose)
	if err != nil {
		slog.Error("failed to initialize gateway", "error", err)
		os.Exit(1)
	}
	newGatewayRuntime(boot).run()
}

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  IconActivity,
  IconAlertTriangle,
  IconArrowRight,
  IconBolt,
  IconCheck,
  IconChevronRight,
  IconCircleCheck,
  IconClipboard,
  IconCloudDownload,
  IconCode,
  IconCopy,
  IconDatabase,
  IconDots,
  IconEdit,
  IconEye,
  IconEyeOff,
  IconFilter,
  IconHistory,
  IconKey,
  IconLayoutDashboard,
  IconLoader2,
  IconLock,
  IconMenu2,
  IconNetwork,
  IconPlus,
  IconRefresh,
  IconRestore,
  IconRoute,
  IconSearch,
  IconServer,
  IconSettings,
  IconShieldCheck,
  IconTopologyComplex,
  IconTrash,
  IconX,
} from "@tabler/icons-react";
import { api } from "./api.js";
import { formatLatency, formatTime, maskSecret, selectedUpstream, statusTone } from "./lib.js";

const NAVIGATION = [
  { id: "dashboard", label: "总览", icon: IconLayoutDashboard },
  { id: "groups", label: "聚合组", icon: IconNetwork },
  { id: "upstreams", label: "上游节点", icon: IconServer },
  { id: "matrix", label: "路由矩阵", icon: IconRoute },
  { id: "topology", label: "流量拓扑", icon: IconTopologyComplex },
  { id: "credentials", label: "访问凭据", icon: IconKey },
  { id: "access", label: "IP 访问控制", icon: IconShieldCheck },
  { id: "revisions", label: "配置记录", icon: IconHistory },
  { id: "settings", label: "系统设置", icon: IconSettings },
];

const PAGE_META = {
  dashboard: ["运行总览", "健康状态、延迟与最近变更"],
  groups: ["聚合组", "管理 SOCKS5 入口和自动选路"],
  upstreams: ["上游节点", "Shadowsocks 与 SOCKS5 出口"],
  matrix: ["路由矩阵", "查看聚合组与候选上游的关系"],
  topology: ["流量拓扑", "实时查看入口、聚合组和出口路径"],
  credentials: ["访问凭据", "复制可用的 SOCKS5 连接"],
  access: ["IP 访问控制", "维护来源白名单、黑名单与直连域名"],
  revisions: ["配置记录", "验证、应用和回滚历史"],
  settings: ["系统设置", "数据平面与配置导出"],
};

const EMPTY_STATE = {
  summary: { healthy_upstreams: 0, enabled_upstreams: 0, enabled_groups: 0, p50_latency_ms: 0, recent_failures: 0 },
  upstreams: [],
  groups: [],
  access_rules: [],
  direct_domains: [],
  events: [],
  revisions: [],
  system: {},
};

export function App() {
  const [page, setPage] = useState("dashboard");
  const [state, setState] = useState(EMPTY_STATE);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [modal, setModal] = useState(null);
  const [confirm, setConfirm] = useState(null);
  const [toast, setToast] = useState(null);
  const [mobileOpen, setMobileOpen] = useState(false);

  const refresh = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    try {
      const next = await api.state();
      setState(next);
      setError("");
    } catch (requestError) {
      setError(requestError.message);
    } finally {
      if (!quiet) setLoading(false);
    }
  }, []);

  useEffect(() => {
    refresh();
    const timer = window.setInterval(() => refresh(true), 30000);
    return () => window.clearInterval(timer);
  }, [refresh]);

  useEffect(() => {
    if (!toast) return undefined;
    const timer = window.setTimeout(() => setToast(null), 3200);
    return () => window.clearTimeout(timer);
  }, [toast]);

  const run = async (key, action, message) => {
    setBusy(key);
    try {
      const result = await action();
      await refresh(true);
      if (message) setToast({ tone: "success", message });
      return result;
    } catch (requestError) {
      setToast({ tone: "danger", message: requestError.message });
      return null;
    } finally {
      setBusy("");
    }
  };

  const navigate = (nextPage) => {
    setPage(nextPage);
    setMobileOpen(false);
    window.scrollTo({ top: 0, behavior: "smooth" });
  };

  const applyConfig = () => run("apply", api.apply, state.system?.dry_run ? "演练配置已生成" : "配置已验证并应用");
  const latestRollback = state.revisions.find((item) => item.status === "applied");

  const removeUpstream = (item) => setConfirm({
    title: "删除上游节点",
    message: `将删除 ${item.name}，并从所有聚合组中移除。`,
    actionLabel: "删除",
    danger: true,
    onConfirm: () => run(`delete-upstream-${item.id}`, () => api.deleteUpstream(item.id), "上游节点已删除"),
  });
  const removeGroup = (item) => setConfirm({
    title: "删除聚合组",
    message: `将关闭 ${item.name} 对应的 SOCKS5 入口。`,
    actionLabel: "删除",
    danger: true,
    onConfirm: () => run(`delete-group-${item.id}`, () => api.deleteGroup(item.id), "聚合组已删除"),
  });
  const rollback = (revision) => setConfirm({
    title: "回滚配置",
    message: `将配置恢复到 v${revision.version}，恢复前仍会重新校验。`,
    actionLabel: "回滚",
    onConfirm: () => run(`rollback-${revision.id}`, () => api.rollback(revision.id), `已回滚到 v${revision.version}`),
  });

  const pageProps = {
    state,
    busy,
    run,
    setModal,
    removeUpstream,
    removeGroup,
    rollback,
    setToast,
    navigate,
  };

  return (
    <div className="app-shell">
      <Sidebar page={page} onNavigate={navigate} open={mobileOpen} onClose={() => setMobileOpen(false)} state={state} />
      <main className="app-main">
        <Header
          page={page}
          state={state}
          busy={busy}
          onMenu={() => setMobileOpen(true)}
          onRefresh={() => refresh()}
          onApply={applyConfig}
          onRollback={() => latestRollback && rollback(latestRollback)}
        />
        <div className="page-body">
          {loading ? <LoadingState /> : error ? <ErrorState message={error} onRetry={() => refresh()} /> : (
            <>
              {page === "dashboard" && <Dashboard {...pageProps} />}
              {page === "groups" && <GroupsPage {...pageProps} />}
              {page === "upstreams" && <UpstreamsPage {...pageProps} />}
              {page === "matrix" && <MatrixPage {...pageProps} />}
              {page === "topology" && <TopologyPage {...pageProps} />}
              {page === "credentials" && <CredentialsPage {...pageProps} />}
              {page === "access" && <AccessPage {...pageProps} />}
              {page === "revisions" && <RevisionsPage {...pageProps} />}
              {page === "settings" && <SettingsPage {...pageProps} />}
            </>
          )}
        </div>
      </main>
      {modal?.type === "upstream" && <UpstreamModal item={modal.item} busy={busy} onClose={() => setModal(null)} onSave={async (value) => {
        const result = await run("save-upstream", () => modal.item ? api.updateUpstream(modal.item.id, value) : api.createUpstream(value), modal.item ? "上游节点已更新" : "上游节点已创建");
        if (result) setModal(null);
      }} />}
      {modal?.type === "group" && <GroupModal item={modal.item} upstreams={state.upstreams} busy={busy} onClose={() => setModal(null)} onSave={async (value) => {
        const result = await run("save-group", () => modal.item ? api.updateGroup(modal.item.id, value) : api.createGroup(value), modal.item ? "聚合组已更新" : "聚合组已创建");
        if (result) setModal(null);
      }} />}
      {confirm && <ConfirmDialog value={confirm} busy={busy} onClose={() => setConfirm(null)} onConfirm={async () => {
        await confirm.onConfirm();
        setConfirm(null);
      }} />}
      {toast && <Toast {...toast} onClose={() => setToast(null)} />}
    </div>
  );
}

function Sidebar({ page, onNavigate, open, onClose, state }) {
  return (
    <>
      <aside className={`sidebar ${open ? "is-open" : ""}`}>
        <div className="brand"><span className="brand-mark"><IconRoute size={18} /></span><span>Soso</span><button className="icon-button sidebar-close" onClick={onClose} title="关闭导航"><IconX size={18} /></button></div>
        <div className="nav-label">Workspace</div>
        <nav className="nav-list" aria-label="主导航">
          {NAVIGATION.slice(0, 7).map((item) => <NavItem key={item.id} item={item} active={page === item.id} onClick={() => onNavigate(item.id)} badge={item.id === "groups" ? state.groups.length : item.id === "upstreams" ? state.upstreams.length : null} />)}
        </nav>
        <div className="nav-label">System</div>
        <nav className="nav-list" aria-label="系统导航">
          {NAVIGATION.slice(7).map((item) => <NavItem key={item.id} item={item} active={page === item.id} onClick={() => onNavigate(item.id)} />)}
        </nav>
        <div className="data-plane"><span className="status-dot success" /> <span>{state.system?.dry_run ? "演练模式" : "数据平面正常"}</span></div>
      </aside>
      {open && <button className="sidebar-scrim" aria-label="关闭导航" onClick={onClose} />}
    </>
  );
}

function NavItem({ item, active, onClick, badge }) {
  const Icon = item.icon;
  return <button className={`nav-item ${active ? "active" : ""}`} onClick={onClick}><Icon size={18} stroke={1.8} /><span>{item.label}</span>{badge !== null && badge !== undefined && <span className="nav-badge">{badge}</span>}</button>;
}

function Header({ page, state, busy, onMenu, onRefresh, onApply, onRollback }) {
  const [title, subtitle] = PAGE_META[page];
  return <header className="topbar">
    <button className="icon-button menu-button" onClick={onMenu} title="打开导航"><IconMenu2 size={20} /></button>
    <div className="page-title"><h1>{title}</h1><p>{subtitle}</p></div>
    <div className="header-actions">
      <button className="icon-button refresh-button" onClick={onRefresh} title="刷新数据"><IconRefresh size={18} /></button>
      <button className="button secondary hide-mobile" onClick={onRollback} disabled={!state.revisions.length || !!busy}><IconRestore size={16} />回滚</button>
      <button className="button primary" onClick={onApply} disabled={!!busy}>{busy === "apply" ? <IconLoader2 className="spin" size={16} /> : <IconBolt size={16} />}{state.system?.dry_run ? "生成配置" : "应用配置"}</button>
    </div>
  </header>;
}

function Dashboard({ state, busy, run, setModal, navigate, setToast }) {
  const allHealthy = state.summary.enabled_upstreams > 0 && state.summary.healthy_upstreams === state.summary.enabled_upstreams;
  return <div className="stack-lg">
    <div className={`status-banner ${allHealthy ? "success" : "warning"}`}>
      {allHealthy ? <IconCircleCheck size={19} /> : <IconAlertTriangle size={19} />}
      <strong>{allHealthy ? "所有聚合出口运行正常" : "部分上游需要检查"}</strong>
      <span>{state.summary.healthy_upstreams} / {state.summary.enabled_upstreams} 个上游可用，自动选路已启用</span>
      <button className="text-button" onClick={() => navigate("upstreams")}>查看节点<IconChevronRight size={15} /></button>
    </div>
    <div className="metric-strip">
      <Metric label="可用上游" value={`${state.summary.healthy_upstreams} / ${state.summary.enabled_upstreams}`} note={allHealthy ? "正常" : "需处理"} />
      <Metric label="聚合出口" value={state.summary.enabled_groups} note="运行中" />
      <Metric label="P50 延迟" value={state.summary.p50_latency_ms ? `${state.summary.p50_latency_ms} ms` : "--"} note="实时探测" />
      <Metric label="连续失败" value={state.summary.recent_failures} note={state.summary.recent_failures ? "待恢复" : "无异常"} />
    </div>
    <div className="dashboard-grid">
      <section className="panel">
        <PanelHeader title="聚合出口" actions={<><IconButton title="新建聚合组" onClick={() => setModal({ type: "group" })}><IconPlus size={17} /></IconButton><IconButton title="更多" onClick={() => navigate("groups")}><IconDots size={17} /></IconButton></>} />
        {state.groups.length ? <div className="table-wrap"><table><thead><tr><th>名称 / 监听端口</th><th>模式</th><th>当前上游</th><th>延迟</th><th>状态</th><th /></tr></thead><tbody>{state.groups.slice(0, 5).map((group) => {
          const selected = selectedUpstream(group, state.upstreams);
          return <tr key={group.id}><td><strong>{group.name}</strong><small>{group.listen_host}:{group.listen_port} · SOCKS5</small></td><td>{group.mode === "latency" ? "最低延迟" : "自动故障转移"}</td><td>{selected?.name || "无可用上游"}</td><td className="mono">{selected ? formatLatency(selected.latency_ms, !!selected.last_checked || selected.healthy) : "--"}</td><td><StatusPill tone={statusTone(!!selected?.healthy, group.enabled)}>{!group.enabled ? "已停用" : selected?.healthy ? "在线" : "检测中"}</StatusPill></td><td><IconButton title="复制 SOCKS5 链接" onClick={() => copy(group.link, setToast)}><IconCopy size={16} /></IconButton></td></tr>;
        })}</tbody></table></div> : <EmptyState icon={IconNetwork} title="尚未创建聚合组" action="新建聚合组" onAction={() => setModal({ type: "group" })} />}
      </section>
      <aside className="panel event-panel">
        <PanelHeader title="最近事件" actions={<IconActivity size={17} />} />
        <EventList events={state.events.slice(0, 5)} />
      </aside>
    </div>
    <section className="panel upstream-overview">
      <PanelHeader title="上游健康状态" actions={<button className="text-button" onClick={() => navigate("upstreams")}>管理节点<IconChevronRight size={15} /></button>} />
      <div className="health-rows">{state.upstreams.slice(0, 6).map((item) => <div className="health-row" key={item.id}><div className={`health-icon ${statusTone(item.healthy, item.enabled)}`}><IconServer size={17} /></div><div><strong>{item.name}</strong><small>{item.type === "shadowsocks" ? "Shadowsocks" : "SOCKS5"} · {item.host}:{item.port}</small></div><div className="health-meta"><strong>{formatLatency(item.latency_ms, !!item.last_checked)}</strong><small>{item.failure_count ? `${item.failure_count} 次失败` : "连接正常"}</small></div><button className="button compact secondary" disabled={busy === `check-${item.id}`} onClick={() => run(`check-${item.id}`, () => api.checkUpstream(item.id), `${item.name} 检查完成`)}>{busy === `check-${item.id}` ? <IconLoader2 className="spin" size={15} /> : <IconRefresh size={15} />}检查</button></div>)}</div>
    </section>
  </div>;
}

function Metric({ label, value, note }) {
  return <div className="metric"><span>{label}</span><div><strong>{value}</strong><small>{note}</small></div></div>;
}

function GroupsPage({ state, busy, setModal, removeGroup, setToast }) {
  const [query, setQuery] = useState("");
  const filtered = state.groups.filter((item) => item.name.toLowerCase().includes(query.toLowerCase()));
  return <section className="panel page-panel">
    <Toolbar query={query} setQuery={setQuery} placeholder="搜索聚合组" primary="新建聚合组" onPrimary={() => setModal({ type: "group" })} />
    {filtered.length ? <div className="table-wrap"><table><thead><tr><th>名称</th><th>监听地址</th><th>选择策略</th><th>候选上游</th><th>SOCKS5 地址</th><th>状态</th><th /></tr></thead><tbody>{filtered.map((group) => {
      const selected = selectedUpstream(group, state.upstreams);
      return <tr key={group.id}><td><strong>{group.name}</strong><small>{group.advertised_host || "未设置公开地址"}</small></td><td className="mono">{group.listen_host}:{group.listen_port}</td><td>{group.mode === "latency" ? "最低延迟" : "故障转移"}</td><td>{group.upstream_ids.length} 个<small>{selected ? `当前 ${selected.name}` : "无可用节点"}</small></td><td><button className="copy-field" onClick={() => copy(group.link, setToast)}><span>{group.link}</span><IconCopy size={15} /></button></td><td><StatusPill tone={group.enabled ? "success" : "neutral"}>{group.enabled ? "启用" : "停用"}</StatusPill></td><td><RowActions onEdit={() => setModal({ type: "group", item: group })} onDelete={() => removeGroup(group)} /></td></tr>;
    })}</tbody></table></div> : <EmptyState icon={IconNetwork} title={state.groups.length ? "没有匹配的聚合组" : "尚未创建聚合组"} action="新建聚合组" onAction={() => setModal({ type: "group" })} />}
  </section>;
}

function UpstreamsPage({ state, busy, run, setModal, removeUpstream }) {
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("all");
  const filtered = state.upstreams.filter((item) => item.name.toLowerCase().includes(query.toLowerCase()) && (status === "all" || (status === "healthy" ? item.healthy : !item.healthy)));
  return <section className="panel page-panel">
    <Toolbar query={query} setQuery={setQuery} placeholder="搜索节点" primary="添加上游" onPrimary={() => setModal({ type: "upstream" })} extra={<Segmented value={status} onChange={setStatus} items={[['all','全部'],['healthy','在线'],['issue','异常']]} />} />
    {filtered.length ? <div className="table-wrap"><table><thead><tr><th>节点</th><th>协议</th><th>服务器</th><th>延迟</th><th>连续失败</th><th>最后检查</th><th>状态</th><th /></tr></thead><tbody>{filtered.map((item) => <tr key={item.id}><td><strong>{item.name}</strong></td><td>{item.type === "shadowsocks" ? "Shadowsocks" : "SOCKS5"}<small>{item.type === "shadowsocks" ? item.method : item.username || "无认证"}</small></td><td className="mono">{item.host}:{item.port}</td><td className="mono">{formatLatency(item.latency_ms, !!item.last_checked)}</td><td>{item.failure_count}</td><td>{formatTime(item.last_checked)}</td><td><StatusPill tone={statusTone(item.healthy, item.enabled)}>{!item.enabled ? "已停用" : item.healthy ? "在线" : "异常"}</StatusPill></td><td><div className="row-actions"><IconButton title="立即检查" disabled={busy === `check-${item.id}`} onClick={() => run(`check-${item.id}`, () => api.checkUpstream(item.id), `${item.name} 检查完成`)}>{busy === `check-${item.id}` ? <IconLoader2 className="spin" size={16} /> : <IconRefresh size={16} />}</IconButton><RowActions onEdit={() => setModal({ type: "upstream", item })} onDelete={() => removeUpstream(item)} /></div></td></tr>)}</tbody></table></div> : <EmptyState icon={IconServer} title={state.upstreams.length ? "没有匹配的节点" : "尚未添加上游节点"} action="添加上游" onAction={() => setModal({ type: "upstream" })} />}
  </section>;
}

function MatrixPage({ state, setModal }) {
  const enabled = state.upstreams.filter((item) => item.enabled);
  if (!state.groups.length || !enabled.length) return <section className="panel"><EmptyState icon={IconRoute} title="需要至少一个聚合组和一个上游节点" /></section>;
  return <div className="stack-lg">
    <div className="page-intro"><div><h2>上游选择矩阵</h2><p>实时成员关系与上游状态</p></div><div className="legend"><span><i className="legend-dot selected" />组内健康</span><span><i className="legend-dot degraded" />组内异常</span><span><i className="legend-dot" />未加入</span></div></div>
    <section className="panel matrix-panel"><div className="matrix-scroll"><div className="matrix-grid" style={{ '--matrix-columns': enabled.length }}><div className="matrix-head matrix-corner">聚合出口</div>{enabled.map((upstream) => <div className="matrix-head" key={upstream.id}><strong>{upstream.name}</strong><small><span className={`status-dot ${upstream.healthy ? "success" : "warning"}`} />{formatLatency(upstream.latency_ms, !!upstream.last_checked)}</small></div>)}{state.groups.map((group) => <MatrixRow key={group.id} group={group} upstreams={enabled} onOpen={() => setModal({ type: "group", item: group })} />)}</div></div></section>
    <div className="policy-strip"><div><IconActivity size={18} /><span>检查间隔</span><strong>{state.groups[0]?.interval_seconds || 30} 秒</strong></div><div><IconRoute size={18} /><span>自动选路</span><strong>{state.groups.filter((item) => item.enabled).length} 组启用</strong></div><div><IconShieldCheck size={18} /><span>来源规则</span><strong>{state.access_rules.length} 条</strong></div></div>
  </div>;
}

function MatrixRow({ group, upstreams, onOpen }) {
  const selected = selectedUpstream(group, upstreams);
  return <><button className="matrix-label" onClick={onOpen}><strong>{group.name}</strong><small>:{group.listen_port} · {group.mode === "latency" ? "最低延迟" : "故障转移"}</small></button>{upstreams.map((upstream) => {
    const included = group.upstream_ids.includes(upstream.id);
    const tone = included ? upstream.healthy ? "selected" : "degraded" : "";
    return <button key={upstream.id} className={`matrix-cell ${tone}`} onClick={onOpen}><span>{included ? selected?.id === upstream.id ? "当前选择" : "候选" : "未加入"}</span><strong>{included ? formatLatency(upstream.latency_ms, !!upstream.last_checked) : "--"}</strong>{included && selected?.id === upstream.id && <IconCheck size={17} />}</button>;
  })}</>;
}

function TopologyPage({ state, setModal }) {
  if (!state.groups.length) return <section className="panel"><EmptyState icon={IconTopologyComplex} title="创建聚合组后显示流量路径" action="新建聚合组" onAction={() => setModal({ type: "group" })} /></section>;
  return <div className="topology-layout">
    <section className="panel topology-canvas"><PanelHeader title="活动路径" actions={<span className="live-label"><span className="status-dot success" />实时</span>} />
      <div className="topology-flow">
        <div className="topology-column"><div className="column-label">允许来源</div>{state.access_rules.filter((item) => item.kind === "allow").slice(0, 4).map((item) => <TopologyNode key={item.id} icon={IconShieldCheck} title={item.note || item.cidr} meta={item.cidr} />)}{!state.access_rules.some((item) => item.kind === "allow") && <TopologyNode icon={IconShieldCheck} title="任意来源" meta="未配置白名单" />}</div>
        <IconArrowRight className="flow-arrow" size={28} />
        <div className="topology-column"><div className="column-label">聚合出口</div>{state.groups.filter((item) => item.enabled).map((group) => <TopologyNode key={group.id} icon={IconNetwork} title={group.name} meta={`SOCKS5 · :${group.listen_port}`} active onClick={() => setModal({ type: "group", item: group })} />)}</div>
        <IconArrowRight className="flow-arrow" size={28} />
        <div className="topology-column"><div className="column-label">活动上游</div>{uniqueSelected(state.groups, state.upstreams).map((item) => <TopologyNode key={item.id} icon={IconServer} title={item.name} meta={`${item.type === "shadowsocks" ? "SS" : "SOCKS5"} · ${formatLatency(item.latency_ms, !!item.last_checked)}`} active={item.healthy} />)}</div>
      </div>
    </section>
    <aside className="panel topology-inspector"><PanelHeader title="路径检查器" /><div className="inspector-summary"><span>在线聚合组</span><strong>{state.summary.enabled_groups}</strong><StatusPill tone={state.summary.recent_failures ? "warning" : "success"}>{state.summary.recent_failures ? "存在异常" : "运行正常"}</StatusPill></div><div className="inspector-list"><InspectorRow label="TCP 上游" value={`${state.summary.healthy_upstreams}/${state.summary.enabled_upstreams}`} /><InspectorRow label="P50 延迟" value={state.summary.p50_latency_ms ? `${state.summary.p50_latency_ms} ms` : "--"} /><InspectorRow label="白名单" value={`${state.access_rules.filter((item) => item.kind === "allow").length} 条`} /><InspectorRow label="黑名单" value={`${state.access_rules.filter((item) => item.kind === "deny").length} 条`} /></div><EventList events={state.events.slice(0, 3)} compact /></aside>
  </div>;
}

function TopologyNode({ icon: Icon, title, meta, active, onClick }) {
  const Tag = onClick ? "button" : "div";
  return <Tag className={`topology-node ${active ? "active" : ""}`} onClick={onClick}><span className="node-icon"><Icon size={17} /></span><span><strong>{title}</strong><small>{meta}</small></span>{onClick && <IconChevronRight size={16} />}</Tag>;
}

function CredentialsPage({ state, setToast, setModal }) {
  const [visible, setVisible] = useState(new Set());
  const toggle = (id) => setVisible((current) => { const next = new Set(current); next.has(id) ? next.delete(id) : next.add(id); return next; });
  return <div className="stack-lg">
    <div className="page-intro"><div><h2>SOCKS5 访问凭据</h2><p>{state.groups.length} 个可用入口</p></div><button className="button primary" onClick={() => setModal({ type: "group" })}><IconPlus size={16} />新建入口</button></div>
    <div className="credential-list">{state.groups.map((group) => <article className="credential-row" key={group.id}><div className="credential-title"><span className="credential-icon"><IconKey size={19} /></span><div><strong>{group.name}</strong><small>{group.advertised_host || group.listen_host}:{group.listen_port}</small></div></div><div className="credential-fields"><label><span>用户名</span><code>{group.username}</code></label><label><span>密码</span><code>{visible.has(group.id) ? group.password : maskSecret(group.password)}</code></label></div><div className="credential-actions"><IconButton title={visible.has(group.id) ? "隐藏密码" : "显示密码"} onClick={() => toggle(group.id)}>{visible.has(group.id) ? <IconEyeOff size={17} /> : <IconEye size={17} />}</IconButton><button className="button secondary" onClick={() => copy(group.link, setToast)}><IconClipboard size={16} />复制链接</button></div></article>)}</div>
    {!state.groups.length && <section className="panel"><EmptyState icon={IconKey} title="尚无可用凭据" action="新建聚合组" onAction={() => setModal({ type: "group" })} /></section>}
  </div>;
}

function AccessPage({ state, busy, run }) {
  const [rules, setRules] = useState(state.access_rules);
  const [domains, setDomains] = useState(state.direct_domains.join("\n"));
  const [kind, setKind] = useState("allow");
  const [cidr, setCidr] = useState("");
  const [note, setNote] = useState("");
  useEffect(() => { setRules(state.access_rules); setDomains(state.direct_domains.join("\n")); }, [state.access_rules, state.direct_domains]);
  const add = () => {
    if (!cidr.trim()) return;
    setRules((items) => [...items, { id: `draft-${Date.now()}`, kind, cidr: cidr.trim(), note: note.trim() }]);
    setCidr(""); setNote("");
  };
  const save = () => run("save-access", () => api.saveAccess(rules.map(({ kind: ruleKind, cidr: ruleCidr, note: ruleNote }) => ({ kind: ruleKind, cidr: ruleCidr, note: ruleNote })), domains.split(/[\n,]/).map((item) => item.trim()).filter(Boolean)), "访问规则已保存");
  return <div className="access-layout">
    <section className="panel"><PanelHeader title="来源 IP 规则" actions={<button className="button primary compact" onClick={save} disabled={!!busy}>{busy === "save-access" ? <IconLoader2 className="spin" size={15} /> : <IconCheck size={15} />}保存</button>} />
      <div className="rule-form"><select value={kind} onChange={(event) => setKind(event.target.value)} aria-label="规则类型"><option value="allow">白名单</option><option value="deny">黑名单</option></select><input value={cidr} onChange={(event) => setCidr(event.target.value)} placeholder="198.51.100.7/32" aria-label="CIDR" /><input value={note} onChange={(event) => setNote(event.target.value)} placeholder="备注" aria-label="备注" /><button className="button secondary" onClick={add}><IconPlus size={16} />添加</button></div>
      <div className="rule-list">{rules.map((rule) => <div className="rule-row" key={rule.id}><StatusPill tone={rule.kind === "allow" ? "success" : "danger"}>{rule.kind === "allow" ? "白名单" : "黑名单"}</StatusPill><code>{rule.cidr}</code><span>{rule.note || "无备注"}</span><IconButton title="删除规则" onClick={() => setRules((items) => items.filter((item) => item.id !== rule.id))}><IconTrash size={16} /></IconButton></div>)}{!rules.length && <div className="inline-empty">未配置来源限制</div>}</div>
    </section>
    <section className="panel"><PanelHeader title="直连域名" actions={<IconCode size={17} />} /><div className="form-section"><label className="field"><span>域名列表</span><textarea rows="10" value={domains} onChange={(event) => setDomains(event.target.value)} placeholder="cli.reastral.com" /></label><p className="field-note">匹配策略：服务器直连出口</p><button className="button secondary" onClick={save} disabled={!!busy}><IconCheck size={16} />保存域名</button></div></section>
  </div>;
}

function RevisionsPage({ state, busy, run, rollback }) {
  return <section className="panel page-panel"><div className="toolbar"><div className="toolbar-title"><strong>配置版本</strong><span>{state.revisions.length} 条记录</span></div><div className="toolbar-actions"><button className="button secondary" disabled={!!busy} onClick={() => run("validate", api.validate, "配置校验通过")}><IconCircleCheck size={16} />验证当前配置</button></div></div>
    {state.revisions.length ? <div className="table-wrap"><table><thead><tr><th>版本</th><th>状态</th><th>创建时间</th><th>错误</th><th /></tr></thead><tbody>{state.revisions.map((revision) => <tr key={revision.id}><td><strong>v{revision.version}</strong></td><td><StatusPill tone={revision.status === "applied" ? "success" : revision.status === "failed" ? "danger" : "warning"}>{revision.status === "applied" ? "已应用" : revision.status === "failed" ? "失败" : "处理中"}</StatusPill></td><td>{formatTime(revision.created_at)}</td><td>{revision.error || "--"}</td><td><button className="button compact secondary" disabled={!!busy || revision.status === "failed"} onClick={() => rollback(revision)}><IconRestore size={15} />回滚到此版本</button></td></tr>)}</tbody></table></div> : <EmptyState icon={IconHistory} title="尚未应用配置" />}
  </section>;
}

function SettingsPage({ state, busy, run }) {
  return <div className="settings-grid">
    <section className="panel"><PanelHeader title="数据平面" actions={<IconDatabase size={17} />} /><div className="settings-list"><InspectorRow label="运行模式" value={state.system?.dry_run ? "演练" : "生产"} /><InspectorRow label="配置校验" value={state.system?.validation === "sing-box" ? "sing-box check" : "结构校验"} /><InspectorRow label="启用入口" value={`${state.summary.enabled_groups} 个`} /><InspectorRow label="健康上游" value={`${state.summary.healthy_upstreams}/${state.summary.enabled_upstreams}`} /></div><div className="settings-actions"><button className="button secondary" disabled={!!busy} onClick={() => run("validate", api.validate, "配置校验通过")}><IconCircleCheck size={16} />验证配置</button><a className="button secondary" href="/api/config/export" download><IconCloudDownload size={16} />导出 JSON</a></div></section>
    <section className="panel"><PanelHeader title="安全状态" actions={<IconLock size={17} />} /><div className="settings-list"><InspectorRow label="SOCKS5 认证" value={state.groups.every((item) => item.username && item.password) ? "全部启用" : "需检查"} /><InspectorRow label="来源白名单" value={`${state.access_rules.filter((item) => item.kind === "allow").length} 条`} /><InspectorRow label="来源黑名单" value={`${state.access_rules.filter((item) => item.kind === "deny").length} 条`} /><InspectorRow label="IPv4-only DNS" value="已启用" /></div></section>
  </div>;
}

function UpstreamModal({ item, busy, onClose, onSave }) {
  const [form, setForm] = useState(() => ({ name: item?.name || "", type: item?.type || "shadowsocks", host: item?.host || "", port: item?.port || 0, username: item?.username || "", password: item?.password || "", method: item?.method || "aes-128-gcm", enabled: item?.enabled ?? true }));
  const update = (key, value) => setForm((current) => ({ ...current, [key]: value }));
  return <Modal title={item ? "编辑上游节点" : "添加上游节点"} onClose={onClose} footer={<><button className="button secondary" onClick={onClose}>取消</button><button className="button primary" disabled={!!busy || !form.name || !form.host || !form.port} onClick={() => onSave({ ...form, port: Number(form.port) })}>{busy === "save-upstream" && <IconLoader2 className="spin" size={16} />}保存</button></>}>
    <div className="form-grid"><Field label="名称"><input value={form.name} onChange={(event) => update("name", event.target.value)} placeholder="USVPS-SS" /></Field><Field label="协议"><select value={form.type} onChange={(event) => update("type", event.target.value)}><option value="shadowsocks">Shadowsocks</option><option value="socks5">SOCKS5</option></select></Field><Field label="服务器"><input value={form.host} onChange={(event) => update("host", event.target.value)} placeholder="203.0.113.10" /></Field><Field label="端口"><input type="number" min="1" max="65535" value={form.port || ""} onChange={(event) => update("port", event.target.value)} placeholder="30003" /></Field>{form.type === "shadowsocks" ? <><Field label="加密方法"><select value={form.method} onChange={(event) => update("method", event.target.value)}><option value="aes-128-gcm">aes-128-gcm</option><option value="aes-256-gcm">aes-256-gcm</option><option value="chacha20-ietf-poly1305">chacha20-ietf-poly1305</option></select></Field><Field label="密码"><SecretInput value={form.password} onChange={(value) => update("password", value)} onGenerate={() => update("password", randomSecret())} /></Field></> : <><Field label="用户名"><input value={form.username} onChange={(event) => update("username", event.target.value)} placeholder="可留空" /></Field><Field label="密码"><SecretInput value={form.password} onChange={(value) => update("password", value)} onGenerate={() => update("password", randomSecret())} /></Field></>}</div><Toggle checked={form.enabled} onChange={(value) => update("enabled", value)} label="启用该上游" />
  </Modal>;
}

function GroupModal({ item, upstreams, busy, onClose, onSave }) {
  const [form, setForm] = useState(() => ({ name: item?.name || "", listen_host: item?.listen_host || "0.0.0.0", listen_port: item?.listen_port || 31888, advertised_host: item?.advertised_host || "", username: item?.username || "", password: item?.password || randomSecret(16), mode: item?.mode || "failover", health_url: item?.health_url || "https://www.gstatic.com/generate_204", interval_seconds: item?.interval_seconds || 30, tolerance_ms: item?.tolerance_ms || 80, enabled: item?.enabled ?? true, upstream_ids: item?.upstream_ids || [] }));
  const update = (key, value) => setForm((current) => ({ ...current, [key]: value }));
  const toggleUpstream = (id) => update("upstream_ids", form.upstream_ids.includes(id) ? form.upstream_ids.filter((value) => value !== id) : [...form.upstream_ids, id]);
  return <Modal size="large" title={item ? "编辑聚合组" : "新建聚合组"} onClose={onClose} footer={<><button className="button secondary" onClick={onClose}>取消</button><button className="button primary" disabled={!!busy || !form.name || !form.listen_port || !form.username || !form.password || !form.upstream_ids.length} onClick={() => onSave({ ...form, listen_port: Number(form.listen_port), interval_seconds: Number(form.interval_seconds), tolerance_ms: Number(form.tolerance_ms) })}>{busy === "save-group" && <IconLoader2 className="spin" size={16} />}保存</button></>}>
    <div className="form-grid"><Field label="名称"><input value={form.name} onChange={(event) => update("name", event.target.value)} placeholder="house-primary" /></Field><Field label="策略"><select value={form.mode} onChange={(event) => update("mode", event.target.value)}><option value="failover">自动故障转移</option><option value="latency">最低延迟</option></select></Field><Field label="监听地址"><input value={form.listen_host} onChange={(event) => update("listen_host", event.target.value)} /></Field><Field label="监听端口"><input type="number" min="1" max="65535" value={form.listen_port} onChange={(event) => update("listen_port", event.target.value)} /></Field><Field label="公开地址"><input value={form.advertised_host} onChange={(event) => update("advertised_host", event.target.value)} placeholder="proxy.example.com" /></Field><Field label="检查间隔"><div className="input-suffix"><input type="number" min="10" value={form.interval_seconds} onChange={(event) => update("interval_seconds", event.target.value)} /><span>秒</span></div></Field><Field label="SOCKS5 用户名"><input value={form.username} onChange={(event) => update("username", event.target.value)} /></Field><Field label="SOCKS5 密码"><SecretInput value={form.password} onChange={(value) => update("password", value)} onGenerate={() => update("password", randomSecret())} /></Field><Field label="健康检查 URL" wide><input value={form.health_url} onChange={(event) => update("health_url", event.target.value)} /></Field></div>
    <div className="form-section compact-section"><span className="section-label">候选上游</span><div className="upstream-picker">{upstreams.map((upstream) => <label className={`picker-item ${form.upstream_ids.includes(upstream.id) ? "selected" : ""}`} key={upstream.id}><input type="checkbox" checked={form.upstream_ids.includes(upstream.id)} onChange={() => toggleUpstream(upstream.id)} /><span className={`status-dot ${upstream.healthy ? "success" : "warning"}`} /><span><strong>{upstream.name}</strong><small>{upstream.type === "shadowsocks" ? "Shadowsocks" : "SOCKS5"} · {formatLatency(upstream.latency_ms, !!upstream.last_checked)}</small></span></label>)}</div></div><Toggle checked={form.enabled} onChange={(value) => update("enabled", value)} label="启用该聚合组" />
  </Modal>;
}

function Modal({ title, children, footer, onClose, size = "normal" }) {
  useEffect(() => { const onKey = (event) => event.key === "Escape" && onClose(); window.addEventListener("keydown", onKey); return () => window.removeEventListener("keydown", onKey); }, [onClose]);
  return <div className="modal-layer" role="presentation"><button className="modal-backdrop" aria-label="关闭" onClick={onClose} /><section className={`modal ${size === "large" ? "modal-large" : ""}`} role="dialog" aria-modal="true" aria-label={title}><header><h2>{title}</h2><IconButton title="关闭" onClick={onClose}><IconX size={18} /></IconButton></header><div className="modal-body">{children}</div><footer>{footer}</footer></section></div>;
}

function ConfirmDialog({ value, busy, onClose, onConfirm }) {
  return <Modal title={value.title} onClose={onClose} footer={<><button className="button secondary" onClick={onClose}>取消</button><button className={`button ${value.danger ? "danger" : "primary"}`} disabled={!!busy} onClick={onConfirm}>{busy && <IconLoader2 className="spin" size={16} />}{value.actionLabel}</button></>}><div className="confirm-content"><span className={`confirm-icon ${value.danger ? "danger" : "warning"}`}>{value.danger ? <IconTrash size={22} /> : <IconRestore size={22} />}</span><p>{value.message}</p></div></Modal>;
}

function PanelHeader({ title, actions }) { return <div className="panel-header"><h2>{title}</h2>{actions && <div className="panel-actions">{actions}</div>}</div>; }
function IconButton({ title, children, className = "", ...props }) { return <button className={`icon-button ${className}`} title={title} aria-label={title} {...props}>{children}</button>; }
function StatusPill({ tone = "neutral", children }) { return <span className={`status-pill ${tone}`}><span className={`status-dot ${tone}`} />{children}</span>; }
function Field({ label, children, wide }) { return <label className={`field ${wide ? "field-wide" : ""}`}><span>{label}</span>{children}</label>; }
function Toggle({ checked, onChange, label }) { return <label className="toggle-row"><span>{label}</span><input type="checkbox" checked={checked} onChange={(event) => onChange(event.target.checked)} /><i /></label>; }

function SecretInput({ value, onChange, onGenerate }) {
  const [visible, setVisible] = useState(false);
  return <div className="secret-input"><input type={visible ? "text" : "password"} value={value} onChange={(event) => onChange(event.target.value)} /><IconButton title={visible ? "隐藏密码" : "显示密码"} type="button" onClick={() => setVisible((current) => !current)}>{visible ? <IconEyeOff size={16} /> : <IconEye size={16} />}</IconButton><button type="button" className="generate-button" onClick={onGenerate}>生成</button></div>;
}

function RowActions({ onEdit, onDelete }) { return <div className="row-actions"><IconButton title="编辑" onClick={onEdit}><IconEdit size={16} /></IconButton><IconButton title="删除" className="danger-ghost" onClick={onDelete}><IconTrash size={16} /></IconButton></div>; }

function Toolbar({ query, setQuery, placeholder, primary, onPrimary, extra }) { return <div className="toolbar"><div className="search-field"><IconSearch size={17} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={placeholder} /></div><div className="toolbar-actions">{extra}<button className="button primary" onClick={onPrimary}><IconPlus size={16} />{primary}</button></div></div>; }
function Segmented({ value, onChange, items }) { return <div className="segmented">{items.map(([id, label]) => <button key={id} className={value === id ? "active" : ""} onClick={() => onChange(id)}>{label}</button>)}</div>; }

function EventList({ events, compact = false }) { return <div className={`event-list ${compact ? "compact" : ""}`}>{events.length ? events.map((event) => <div className="event-item" key={event.id}><span className={`event-icon ${event.level}`}><EventIcon event={event} /></span><div><div><strong>{event.message}</strong><time>{formatTime(event.created_at)}</time></div><small>{event.type === "apply" ? "配置变更" : event.type === "health" ? "健康检查" : event.type === "access" ? "访问控制" : "系统事件"}</small></div></div>) : <div className="inline-empty">暂无事件</div>}</div>; }
function EventIcon({ event }) { if (event.level === "error") return <IconAlertTriangle size={16} />; if (event.type === "apply") return <IconBolt size={16} />; return <IconActivity size={16} />; }
function InspectorRow({ label, value }) { return <div className="inspector-row"><span>{label}</span><strong>{value}</strong></div>; }

function EmptyState({ icon: Icon, title, action, onAction }) { return <div className="empty-state"><span><Icon size={24} /></span><strong>{title}</strong>{action && <button className="button secondary compact" onClick={onAction}><IconPlus size={15} />{action}</button>}</div>; }
function LoadingState() { return <div className="loading-state"><IconLoader2 className="spin" size={24} /><strong>正在加载运行状态</strong></div>; }
function ErrorState({ message, onRetry }) { return <div className="error-state"><IconAlertTriangle size={24} /><strong>无法读取服务状态</strong><p>{message}</p><button className="button secondary" onClick={onRetry}><IconRefresh size={16} />重试</button></div>; }
function Toast({ tone, message, onClose }) { return <div className={`toast ${tone}`} role="status">{tone === "success" ? <IconCircleCheck size={18} /> : <IconAlertTriangle size={18} />}<span>{message}</span><IconButton title="关闭" onClick={onClose}><IconX size={16} /></IconButton></div>; }

function uniqueSelected(groups, upstreams) {
  const map = new Map();
  groups.forEach((group) => { const selected = selectedUpstream(group, upstreams); if (selected) map.set(selected.id, selected); });
  return [...map.values()];
}

function randomSecret(length = 20) {
  const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789";
  const bytes = crypto.getRandomValues(new Uint8Array(length));
  return Array.from(bytes, (value) => alphabet[value % alphabet.length]).join("");
}

async function copy(value, setToast) {
  try {
    await navigator.clipboard.writeText(value);
    setToast({ tone: "success", message: "已复制到剪贴板" });
  } catch {
    setToast({ tone: "danger", message: "复制失败" });
  }
}

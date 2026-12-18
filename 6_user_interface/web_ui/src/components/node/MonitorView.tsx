/**
 * @file MonitorView.tsx
 * @brief Bảng Giám sát Đồng thuận, P2P, Node Tĩnh & Bàn tay vô hình (Danger Zone)
 * @details
 *   - Hiển thị State Root thật từ khối mới nhất (loại bỏ toàn bộ chuỗi giả/hardcoded).
 *   - Thay thế toàn bộ window.alert() bằng onNotify Toast / thông báo nội tuyến.
 *   - Tuân thủ Shadowless Depth, cỡ chữ >= 11px, Approval Gate 01900 nghiêm ngặt.
 */

import React, { useState, useEffect } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import {
  Shield,
  Activity,
  Globe,
  Database,
  Cpu,
  Zap,
  Share2,
  BarChart3,
  Terminal,
  Lock,
  Layers,
  AlertTriangle,
  RotateCcw,
  CheckCircle2,
  X,
} from 'lucide-react';
import { useLanguage } from '../../LanguageContext';
import api, { type NodeStatus, type BlockHeader, type StaticPeer } from '../../api';
import { formatDifficulty } from '../../utils';

interface MonitorViewProps {
  status: NodeStatus | null;
  latestBlock?: BlockHeader | null;
  onNotify?: (msg: string, type?: 'info' | 'success' | 'error' | 'finality') => void;
}

const MonitorStatCard = ({
  icon: Icon,
  label,
  value,
  subValue,
  colorClass,
  bgClass,
}: {
  icon: any;
  label: string;
  value: string | number;
  subValue?: string;
  colorClass: string;
  bgClass: string;
}) => (
  <div className="vanguard-glass p-5 flex flex-col gap-3">
    <div className="flex items-center justify-between">
      <div className={`w-10 h-10 rounded-xl flex items-center justify-center border ${bgClass} ${colorClass}`}>
        <Icon size={19} />
      </div>
      {subValue && (
        <span className={`text-[11px] font-mono font-bold uppercase ${colorClass}`}>
          {subValue}
        </span>
      )}
    </div>

    <div className="flex flex-col">
      <span className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
        {label}
      </span>
      <span className="text-2xl font-mono font-extrabold text-white tabular-nums mt-0.5 truncate">
        {value}
      </span>
    </div>
  </div>
);

const MonitorView: React.FC<MonitorViewProps> = ({ status, latestBlock = null, onNotify }) => {
  const { t, lang } = useLanguage();
  const [showPurgeModal, setShowPurgeModal] = useState(false);
  const [purgeCode, setPurgeCode] = useState('');
  const [isPurging, setIsPurging] = useState(false);

  // Bàn tay vô hình (Social Consensus Override)
  const [resetMode, setResetMode] = useState<'blocks' | 'height' | 'hash'>('blocks');
  const [blocksToRemove, setBlocksToRemove] = useState('');
  const [targetHeightVal, setTargetHeightVal] = useState('');
  const [targetHashVal, setTargetHashVal] = useState('');
  const [showResetModal, setShowResetModal] = useState(false);
  const [resetCode, setResetCode] = useState('');
  const [resetConfirmed, setResetConfirmed] = useState(false);
  const [isResetting, setIsResetting] = useState(false);
  const [resetResult, setResetResult] = useState<{ success: boolean; message: string } | null>(null);

  // Node Tĩnh & Chế độ cách ly
  const [staticPeers, setStaticPeers] = useState<StaticPeer[]>([]);
  const [isolationMode, setIsolationMode] = useState<number>(1);
  const [newPeerName, setNewPeerName] = useState('');
  const [newPeerAddress, setNewPeerAddress] = useState('');
  const [newPeerPriority, setNewPeerPriority] = useState<number>(1);
  const [isSavingConfig, setIsSavingConfig] = useState(false);
  const [configMessage, setConfigMessage] = useState('');

  const notify = (msg: string, type: 'info' | 'success' | 'error' | 'finality' = 'info') => {
    if (onNotify) onNotify(msg, type);
  };

  useEffect(() => {
    const fetchStaticPeers = async () => {
      try {
        const data = await api.getStaticPeers();
        if (data.success) {
          setStaticPeers(data.static_peers || []);
          setIsolationMode(data.isolation_mode || 1);
        }
      } catch (err) {
        console.error('Lỗi lấy thông tin static peers:', err);
      }
    };
    fetchStaticPeers();
  }, []);

  const extractPeerIdFromMultiaddr = (addr: string): string => {
    const parts = addr.split('/p2p/');
    if (parts.length > 1) {
      return parts[parts.length - 1].trim();
    }
    return '';
  };

  const handleAddStaticPeer = () => {
    if (!newPeerName.trim() || !newPeerAddress.trim()) {
      notify(
        lang === 'vi' ? 'Vui lòng nhập tên và địa chỉ node tĩnh!' : 'Please enter node name and address!',
        'error'
      );
      return;
    }
    const pid = extractPeerIdFromMultiaddr(newPeerAddress);
    if (!pid) {
      notify(
        lang === 'vi'
          ? 'Địa chỉ node tĩnh phải chứa định dạng /p2p/PeerID'
          : 'Static peer address must contain /p2p/PeerID format',
        'error'
      );
      return;
    }
    const newPeer: StaticPeer = {
      id: pid,
      address: newPeerAddress.trim(),
      priority: newPeerPriority,
      name: newPeerName.trim(),
    };
    setStaticPeers((prev) => [...prev, newPeer]);
    setNewPeerName('');
    setNewPeerAddress('');
    setNewPeerPriority(1);
    notify(lang === 'vi' ? 'Đã thêm node vào danh sách (nhớ bấm Lưu cấu hình).' : 'Peer added to list (remember to Save).', 'info');
  };

  const handleRemoveStaticPeer = (idx: number) => {
    setStaticPeers((prev) => prev.filter((_, i) => i !== idx));
  };

  const handleSaveConfig = async () => {
    setIsSavingConfig(true);
    setConfigMessage('');
    try {
      await api.updateStaticPeers(staticPeers);
      await api.setIsolationMode(isolationMode);
      const okMsg = t.static_peers_update_success || 'Đã lưu cấu hình thành công!';
      setConfigMessage(okMsg);
      notify(okMsg, 'success');
      setTimeout(() => setConfigMessage(''), 4000);
    } catch (err: any) {
      const errMsg = (lang === 'vi' ? 'Lỗi lưu cấu hình: ' : 'Error saving config: ') + err.message;
      setConfigMessage(errMsg);
      notify(errMsg, 'error');
    } finally {
      setIsSavingConfig(false);
    }
  };

  const handleEmergencyReset = async () => {
    if (!status) return;

    let numBlocks = 0;
    let targetH = 0;
    let targetHash = '';

    if (resetMode === 'blocks') {
      numBlocks = parseInt(blocksToRemove, 10);
      if (!numBlocks || numBlocks <= 0) return;
    } else if (resetMode === 'height') {
      targetH = parseInt(targetHeightVal, 10);
      if (!targetH || targetH <= 0 || targetH >= status.highest_height) {
        notify('Chiều cao đích không hợp lệ!', 'error');
        return;
      }
      numBlocks = status.highest_height - targetH;
    } else {
      targetHash = targetHashVal.trim();
      if (!targetHash || targetHash.length < 64) {
        notify('Mã băm Target Hash không hợp lệ (cần ít nhất 64 ký tự hex)!', 'error');
        return;
      }
    }

    if (resetCode !== '01900') {
      notify(t.purge_error_code ? t.purge_error_code.replace('{0}', '01900') : 'Mã xác nhận sai!', 'error');
      return;
    }
    if (!resetConfirmed) return;

    setIsResetting(true);
    setResetResult(null);
    try {
      const result = await api.emergencyReset(numBlocks, '01900', targetH, targetHash);
      setResetResult({ success: true, message: result.message });
      notify(result.message || 'Đã thực thi đảo ngược chuỗi thành công.', 'success');
      setShowResetModal(false);
      setResetCode('');
      setResetConfirmed(false);
      setBlocksToRemove('');
      setTargetHeightVal('');
      setTargetHashVal('');
    } catch (e: any) {
      setResetResult({ success: false, message: e.message });
      notify(e.message, 'error');
    } finally {
      setIsResetting(false);
    }
  };

  const handlePurge = async () => {
    if (purgeCode !== '01900') {
      notify(
        t.purge_error_code ? t.purge_error_code.replace('{0}', '01900') : 'Mã xác nhận sai! Vui lòng nhập đúng 01900.',
        'error'
      );
      return;
    }

    setIsPurging(true);
    try {
      const response = await api.purgeData('01900');
      notify(t.purge_success || response.message, 'success');
      setShowPurgeModal(false);
      setPurgeCode('');
      setTimeout(() => {
        window.location.reload();
      }, 2500);
    } catch (e: any) {
      notify(`${lang === 'vi' ? 'Lỗi xóa dữ liệu' : 'Purge error'}: ${e.message}`, 'error');
      setIsPurging(false);
    }
  };

  if (!status) {
    return (
      <div className="vanguard-glass py-16 items-center justify-center text-center gap-3">
        <Activity size={36} className="text-accent-blue animate-spin" />
        <span className="text-xs font-bold uppercase tracking-widest text-text-secondary">
          Đang tải dữ liệu giám sát từ Node Core...
        </span>
      </div>
    );
  }

  const formatBytes = (bytes: number) => {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return `${parseFloat((bytes / Math.pow(k, i)).toFixed(2))} ${sizes[i]}`;
  };

  const syncPercent =
    status.sync.target > 0 ? Math.min(100, (status.sync.current / status.sync.target) * 100) : 100;
  const protocolVersion =
    status.highest_height >= 38500 ? 'SCL_V2.0_YONA_HASH' : 'SCL_V1.0_BLAKE3';
  const realStateRoot =
    latestBlock?.state_root && latestBlock.state_root.length > 0
      ? latestBlock.state_root
      : status.highest_height > 0
      ? 'Đang chờ đồng bộ Header mới nhất...'
      : '0000000000000000000000000000000000000000000000000000000000000000';

  const isResetInputInvalid =
    resetMode === 'blocks'
      ? !blocksToRemove || parseInt(blocksToRemove, 10) <= 0
      : resetMode === 'height'
      ? !targetHeightVal ||
        isNaN(parseInt(targetHeightVal, 10)) ||
        parseInt(targetHeightVal, 10) <= 0 ||
        parseInt(targetHeightVal, 10) >= status.highest_height
      : !targetHashVal || targetHashVal.trim().length < 64;

  const sortedStaticPeers = [...staticPeers].sort((a, b) => a.priority - b.priority);

  return (
    <div className="flex flex-col gap-5 w-full pb-10">
      {/* TOP HEADER */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3.5">
          <div className="w-11 h-11 rounded-xl bg-accent-blue/15 border border-accent-blue/25 flex items-center justify-center text-accent-blue">
            <Shield size={22} />
          </div>
          <div className="flex flex-col">
            <h2 className="text-xl font-extrabold text-white uppercase tracking-tight">
              {t.sidebar_monitor}
            </h2>
            <span className="text-xs font-mono text-text-secondary">
              NODE_TELEMETRY • {protocolVersion}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-3">
          <div className="px-3.5 py-2 rounded-xl bg-bg-secondary border border-white/8 flex flex-col">
            <span className="text-[11px] font-semibold text-text-muted uppercase">CONSENSUS</span>
            <span className="text-xs font-mono font-bold text-accent-amber">
              {status.consensus || 'VNT_POW_FINALITY'}
            </span>
          </div>
          <div className="px-3.5 py-2 rounded-xl bg-bg-secondary border border-white/8 flex flex-col">
            <span className="text-[11px] font-semibold text-text-muted uppercase">PROTOCOL</span>
            <span className="text-xs font-mono font-bold text-white">{protocolVersion}</span>
          </div>
        </div>
      </div>

      {/* 4 STAT CARDS (Dữ liệu thật 100%) */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        <MonitorStatCard
          icon={Activity}
          label="Độ khó mạng lưới"
          value={status.difficulty ? formatDifficulty(status.difficulty) : '0'}
          subValue="LWMA-120"
          colorClass="text-accent-amber"
          bgClass="bg-accent-amber/12 border-accent-amber/25"
        />
        <MonitorStatCard
          icon={Layers}
          label="Phiên bản sổ cái"
          value={`#${status.highest_height.toLocaleString()}`}
          subValue="CANONICAL"
          colorClass="text-accent-blue"
          bgClass="bg-accent-blue/12 border-accent-blue/25"
        />
        <MonitorStatCard
          icon={Globe}
          label="Kết nối P2P"
          value={status.peers.count}
          subValue="PEERS"
          colorClass="text-accent-green"
          bgClass="bg-accent-green/12 border-accent-green/25"
        />
        <MonitorStatCard
          icon={Zap}
          label="Thời gian khối TB"
          value={`${(status.avg_block_time || 0).toFixed(1)}s`}
          subValue="TARGET 75s"
          colorClass="text-purple-400"
          bgClass="bg-purple-500/12 border-purple-500/25"
        />
      </div>

      {/* SYNC MATRIX + P2P BANDWIDTH */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        {/* Sync & Ledger Integrity */}
        <div className="xl:col-span-8 vanguard-glass justify-between gap-6">
          <div className="flex flex-wrap items-center justify-between gap-3 pb-4 border-b border-white/8">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 rounded-xl bg-accent-blue/15 border border-accent-blue/25 flex items-center justify-center text-accent-blue">
                <Database size={19} />
              </div>
              <div className="flex flex-col">
                <span className="text-sm font-extrabold uppercase tracking-wide text-white">
                  Ma trận đồng bộ sổ cái
                </span>
                <span className="text-[11px] font-mono text-text-secondary">
                  LEDGER_INTEGRITY_MONITOR
                </span>
              </div>
            </div>

            <div className="flex items-center gap-2.5">
              <button
                type="button"
                onClick={() => setShowPurgeModal(true)}
                className="min-h-[38px] px-4 py-1.5 bg-accent-red/12 border border-accent-red/30 rounded-full flex items-center gap-2 hover:bg-accent-red/20 transition-colors text-xs font-bold uppercase text-accent-red cursor-pointer"
              >
                <Database size={13} />
                <span>{t.purge_data_btn || 'Re-Sync'}</span>
              </button>
              <span className="status-pill bg-bg-tertiary border border-white/10 text-white">
                <span
                  className={`w-2 h-2 rounded-full ${
                    status.sync.state === 'SYNCED' || status.sync.state === 'STREAMING'
                      ? 'bg-accent-green'
                      : 'bg-accent-blue'
                  }`}
                />
                {status.sync.state}
              </span>
            </div>
          </div>

          <div className="flex flex-col gap-5">
            <div className="flex flex-col gap-2.5">
              <div className="flex justify-between items-end">
                <div>
                  <span className="text-3xl font-mono font-extrabold text-white tabular-nums">
                    {syncPercent.toFixed(2)}%
                  </span>
                  <span className="block text-[11px] font-bold text-accent-blue uppercase tracking-wider mt-0.5">
                    SYNC COMPLETION
                  </span>
                </div>
                <div className="text-right">
                  <span className="text-sm font-mono font-bold text-white tabular-nums">
                    #{status.sync.current.toLocaleString()} / #{status.sync.target.toLocaleString()}
                  </span>
                  <span className="block text-[11px] text-text-muted uppercase">
                    BLOCK HEIGHT PROGRESS
                  </span>
                </div>
              </div>
              <div className="h-3 w-full bg-bg-primary rounded-full border border-white/8 overflow-hidden">
                <div
                  className="h-full bg-accent-blue transition-all duration-500"
                  style={{ width: `${syncPercent}%` }}
                />
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div className="p-4 vanguard-stats-card flex flex-col gap-1">
                <span className="text-[11px] font-bold text-text-secondary uppercase">
                  FINALIZED HEIGHT
                </span>
                <span className="text-lg font-mono font-bold text-white tabular-nums">
                  #{status.finalized.toLocaleString()}
                </span>
              </div>
              <div className="p-4 vanguard-stats-card flex flex-col gap-1">
                <span className="text-[11px] font-bold text-text-secondary uppercase">
                  MEMPOOL DEPTH
                </span>
                <span className="text-lg font-mono font-bold text-accent-amber tabular-nums">
                  {status.pending_tx_count} TXs
                </span>
              </div>
              <div className="p-4 vanguard-stats-card flex flex-col gap-1">
                <span className="text-[11px] font-bold text-text-secondary uppercase">
                  BLOCK REWARD
                </span>
                <span className="text-lg font-mono font-bold text-accent-green tabular-nums">
                  {(status.block_reward || 0).toLocaleString(undefined, {
                    minimumFractionDigits: 4,
                    maximumFractionDigits: 6,
                  })}{' '}
                  GO
                </span>
              </div>
            </div>
          </div>

          {/* State Root thật từ Latest Block */}
          <div className="p-4 bg-bg-tertiary border border-white/8 rounded-xl flex items-start gap-3">
            <Lock size={17} className="text-accent-blue shrink-0 mt-0.5" />
            <div className="flex flex-col min-w-0">
              <span className="text-[11px] font-bold text-accent-blue uppercase tracking-wider">
                CANONICAL STATE ROOT {latestBlock ? `(#${latestBlock.height})` : ''}
              </span>
              <span className="text-xs font-mono text-white/90 break-all mt-0.5">
                {realStateRoot}
              </span>
            </div>
          </div>
        </div>

        {/* P2P Bandwidth & Core Resource */}
        <div className="xl:col-span-4 vanguard-glass justify-between gap-5">
          <div className="flex items-center gap-3 pb-4 border-b border-white/8">
            <div className="w-10 h-10 rounded-xl bg-accent-green/15 border border-accent-green/25 flex items-center justify-center text-accent-green">
              <Share2 size={19} />
            </div>
            <div className="flex flex-col">
              <span className="text-sm font-extrabold uppercase tracking-wide text-white">
                Băng thông P2P
              </span>
              <span className="text-[11px] font-mono text-text-secondary">
                NETWORK_THROUGHPUT
              </span>
            </div>
          </div>

          <div className="flex flex-col gap-3">
            <div className="p-4 vanguard-stats-card flex flex-col gap-1.5">
              <div className="flex justify-between items-center">
                <span className="text-[11px] font-bold text-text-secondary uppercase">
                  SENT (ĐÃ GỬI)
                </span>
                <BarChart3 size={14} className="text-accent-blue" />
              </div>
              <div className="flex items-baseline gap-2">
                <span className="text-2xl font-mono font-bold text-white tabular-nums">
                  {formatBytes(status.bandwidth.sent)}
                </span>
                <span className="text-[11px] font-mono font-bold text-accent-blue">UP</span>
              </div>
            </div>

            <div className="p-4 vanguard-stats-card flex flex-col gap-1.5">
              <div className="flex justify-between items-center">
                <span className="text-[11px] font-bold text-text-secondary uppercase">
                  RECV (ĐÃ NHẬN)
                </span>
                <BarChart3 size={14} className="text-accent-green rotate-180" />
              </div>
              <div className="flex items-baseline gap-2">
                <span className="text-2xl font-mono font-bold text-white tabular-nums">
                  {formatBytes(status.bandwidth.recv)}
                </span>
                <span className="text-[11px] font-mono font-bold text-accent-green">DOWN</span>
              </div>
            </div>

            <div className="p-4 bg-accent-blue/8 border border-accent-blue/20 rounded-xl flex flex-col gap-2.5">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-2 text-xs font-bold text-white uppercase">
                  <Cpu size={15} className="text-accent-blue" />
                  CPU / CORE LOAD
                </span>
                <span className="text-xs font-mono font-bold text-accent-blue tabular-nums">
                  {status.cpu_intensity}%
                </span>
              </div>
              <div className="h-1.5 bg-bg-primary rounded-full overflow-hidden">
                <div className="h-full bg-accent-blue" style={{ width: `${status.cpu_intensity}%` }} />
              </div>
            </div>
          </div>

          <div className="p-3.5 bg-bg-primary border border-white/8 rounded-xl font-mono text-xs text-text-secondary flex items-center gap-2.5">
            <Terminal size={14} className="text-accent-blue shrink-0" />
            <span className="truncate">
              PEERS: {status.peers.count} | MODE: {(status.node_mode || 'verify-only').toUpperCase()}
            </span>
          </div>
        </div>
      </div>

      {/* STATIC PEERS & ISOLATION MODE */}
      <div className="vanguard-glass gap-5">
        <div className="flex items-center gap-3.5 pb-4 border-b border-white/8">
          <div className="w-10 h-10 rounded-xl bg-accent-blue/15 border border-accent-blue/25 flex items-center justify-center text-accent-blue">
            <Globe size={20} />
          </div>
          <div className="flex flex-col">
            <h3 className="text-base font-extrabold text-white uppercase tracking-tight">
              {t.static_peers_panel_title}
            </h3>
            <span className="text-xs text-text-secondary">{t.static_peers_panel_subtitle}</span>
          </div>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-6">
          <div className="lg:col-span-5 flex flex-col gap-3">
            <span className="tactical-label">{t.isolation_mode_label}</span>
            <div className="flex flex-col gap-2.5">
              {[
                { mode: 1, label: t.isolation_mode_anchor, desc: t.isolation_mode_anchor_desc },
                { mode: 2, label: t.isolation_mode_trust, desc: t.isolation_mode_trust_desc },
                { mode: 3, label: t.isolation_mode_strict, desc: t.isolation_mode_strict_desc },
              ].map((item) => (
                <label
                  key={item.mode}
                  onClick={() => setIsolationMode(item.mode)}
                  className={`p-3.5 rounded-xl border transition-colors cursor-pointer flex flex-col gap-1 ${
                    isolationMode === item.mode
                      ? 'bg-accent-blue/10 border-accent-blue/40'
                      : 'bg-bg-tertiary border-white/8 hover:border-white/15'
                  }`}
                >
                  <span className="text-xs font-bold text-white flex items-center gap-2">
                    <input
                      type="radio"
                      name="isolation_mode"
                      checked={isolationMode === item.mode}
                      onChange={() => {}}
                      className="accent-accent-blue"
                    />
                    {item.label}
                  </span>
                  <span className="text-xs text-text-secondary leading-relaxed pl-5">
                    {item.desc}
                  </span>
                </label>
              ))}
            </div>
          </div>

          <div className="lg:col-span-7 flex flex-col gap-4">
            <span className="tactical-label">{t.static_peers_list_title}</span>

            <div className="max-h-[220px] overflow-y-auto custom-scrollbar pr-1 flex flex-col gap-2">
              {sortedStaticPeers.length === 0 ? (
                <div className="p-4 bg-bg-tertiary border border-dashed border-white/12 rounded-xl text-center text-xs text-text-muted">
                  {lang === 'vi' ? 'Chưa có Node tĩnh nào được thiết lập' : 'No static peers configured'}
                </div>
              ) : (
                sortedStaticPeers.map((peer, idx) => (
                  <div
                    key={`${peer.id}-${idx}`}
                    className="p-3 bg-bg-tertiary border border-white/8 rounded-xl flex items-center justify-between gap-3"
                  >
                    <div className="flex flex-col gap-0.5 min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-xs font-bold text-white truncate">{peer.name}</span>
                        <span className="text-[11px] font-mono font-bold text-accent-blue bg-accent-blue/12 px-2 py-0.5 rounded-full">
                          P{peer.priority}
                        </span>
                      </div>
                      <span className="text-xs font-mono text-text-secondary truncate">
                        {peer.address}
                      </span>
                    </div>
                    <button
                      type="button"
                      onClick={() => handleRemoveStaticPeer(idx)}
                      className="min-h-[36px] px-3 py-1.5 text-xs font-bold text-accent-red bg-accent-red/10 hover:bg-accent-red/20 rounded-lg border border-accent-red/20 cursor-pointer shrink-0"
                    >
                      {lang === 'vi' ? 'Xóa' : 'Delete'}
                    </button>
                  </div>
                ))
              )}
            </div>

            <div className="p-4 bg-bg-tertiary border border-white/8 rounded-xl flex flex-col gap-3">
              <div className="grid grid-cols-1 sm:grid-cols-12 gap-2.5">
                <input
                  type="text"
                  placeholder={t.static_peer_name}
                  value={newPeerName}
                  onChange={(e) => setNewPeerName(e.target.value)}
                  className="sm:col-span-4 min-h-[42px] bg-bg-primary border border-white/10 rounded-xl px-3 text-xs text-white focus:border-accent-blue outline-none placeholder:text-text-muted"
                />
                <input
                  type="text"
                  placeholder={`${t.static_peer_address} (/ip4/.../p2p/...)`}
                  value={newPeerAddress}
                  onChange={(e) => setNewPeerAddress(e.target.value)}
                  className="sm:col-span-6 min-h-[42px] bg-bg-primary border border-white/10 rounded-xl px-3 text-xs font-mono text-white focus:border-accent-blue outline-none placeholder:text-text-muted"
                />
                <select
                  value={newPeerPriority}
                  onChange={(e) => setNewPeerPriority(parseInt(e.target.value, 10))}
                  className="sm:col-span-2 min-h-[42px] bg-bg-primary border border-white/10 rounded-xl px-3 text-xs font-bold text-white focus:border-accent-blue outline-none cursor-pointer"
                >
                  {[1, 2, 3, 4, 5].map((p) => (
                    <option key={p} value={p} className="bg-bg-secondary text-white">
                      P{p}
                    </option>
                  ))}
                </select>
              </div>

              <button
                type="button"
                onClick={handleAddStaticPeer}
                className="btn-pill w-full bg-bg-secondary border border-white/12 text-white hover:bg-white/10"
              >
                {t.static_peer_add_btn}
              </button>
            </div>
          </div>
        </div>

        <div className="pt-4 border-t border-white/8 flex flex-wrap items-center justify-between gap-3">
          <span className="text-xs font-semibold text-accent-green">{configMessage}</span>
          <button
            type="button"
            onClick={handleSaveConfig}
            disabled={isSavingConfig}
            className={`btn-pill ${
              isSavingConfig
                ? 'bg-white/5 text-white/30 cursor-not-allowed'
                : 'bg-accent-blue text-white hover:bg-blue-500'
            }`}
          >
            {isSavingConfig ? 'Đang lưu...' : t.static_peer_save_btn}
          </button>
        </div>
      </div>

      {/* DANGER ZONE: BÀN TAY VÔ HÌNH (SOCIAL CONSENSUS OVERRIDE) */}
      <div className="vanguard-glass border-accent-red/35 p-0 overflow-hidden">
        <div className="bg-accent-red/10 p-5 border-b border-accent-red/20 flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3.5">
            <div className="w-11 h-11 rounded-xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center text-accent-red">
              <AlertTriangle size={22} />
            </div>
            <div className="flex flex-col">
              <h3 className="text-base font-extrabold text-accent-red uppercase tracking-tight">
                {t.danger_zone_title}
              </h3>
              <span className="text-xs font-mono text-red-300/80">
                {t.danger_zone_subtitle} • SOCIAL_CONSENSUS_OVERRIDE
              </span>
            </div>
          </div>

          <div className="flex items-center gap-4">
            <div className="text-right">
              <span className="text-[11px] font-semibold text-text-secondary uppercase block">
                {t.danger_current_height}
              </span>
              <span className="text-sm font-mono font-bold text-white tabular-nums">
                #{status.highest_height}
              </span>
            </div>
            <div className="w-[1px] h-8 bg-white/12" />
            <div className="text-right">
              <span className="text-[11px] font-semibold text-text-secondary uppercase block">
                {t.danger_finalized}
              </span>
              <span className="text-sm font-mono font-bold text-accent-amber tabular-nums">
                #{status.finalized}
              </span>
            </div>
          </div>
        </div>

        <div className="p-5 flex flex-col gap-4">
          <p className="text-xs text-text-secondary leading-relaxed max-w-3xl">
            {t.danger_zone_desc}
          </p>

          <div className="flex flex-wrap gap-2">
            {(
              [
                { id: 'blocks', vi: 'Theo số lượng khối', en: 'By block count' },
                { id: 'height', vi: 'Theo chiều cao đích', en: 'By target height' },
                { id: 'hash', vi: 'Theo mã băm', en: 'By target hash' },
              ] as const
            ).map((m) => (
              <button
                key={m.id}
                type="button"
                onClick={() => setResetMode(m.id)}
                className={`min-h-[38px] px-4 py-1.5 rounded-full text-xs font-bold border transition-colors cursor-pointer ${
                  resetMode === m.id
                    ? 'bg-accent-red/15 border-accent-red/45 text-accent-red'
                    : 'bg-bg-tertiary border-white/10 text-text-secondary hover:text-white'
                }`}
              >
                {lang === 'vi' ? m.vi : m.en}
              </button>
            ))}
          </div>

          <div className="flex flex-wrap items-end gap-3">
            <div className="flex-1 min-w-[240px] max-w-md">
              <label className="text-[11px] font-bold text-text-secondary uppercase tracking-wider mb-1.5 block">
                {resetMode === 'blocks'
                  ? t.danger_blocks_input || 'Số khối muốn lùi'
                  : resetMode === 'height'
                  ? lang === 'vi'
                    ? 'Chiều cao đích quay về'
                    : 'Target Height'
                  : lang === 'vi'
                  ? 'Mã băm nhánh đúng'
                  : 'Target Hash'}
              </label>

              {resetMode === 'blocks' && (
                <input
                  type="number"
                  min="1"
                  placeholder={t.danger_blocks_placeholder || 'Ví dụ: 5'}
                  value={blocksToRemove}
                  onChange={(e) => setBlocksToRemove(e.target.value)}
                  className="w-full min-h-[44px] bg-bg-tertiary border border-accent-red/25 rounded-xl px-4 text-sm font-mono font-bold text-white focus:border-accent-red outline-none"
                />
              )}
              {resetMode === 'height' && (
                <input
                  type="number"
                  min="0"
                  max={status.highest_height - 1}
                  placeholder={`Ví dụ: ${Math.max(0, status.highest_height - 5)}`}
                  value={targetHeightVal}
                  onChange={(e) => setTargetHeightVal(e.target.value)}
                  className="w-full min-h-[44px] bg-bg-tertiary border border-accent-red/25 rounded-xl px-4 text-sm font-mono font-bold text-white focus:border-accent-red outline-none"
                />
              )}
              {resetMode === 'hash' && (
                <input
                  type="text"
                  placeholder="Nhập mã băm 64 ký tự hex..."
                  value={targetHashVal}
                  onChange={(e) => setTargetHashVal(e.target.value)}
                  className="w-full min-h-[44px] bg-bg-tertiary border border-accent-red/25 rounded-xl px-4 text-xs font-mono text-white focus:border-accent-red outline-none"
                />
              )}
            </div>

            <button
              type="button"
              onClick={() => {
                if (isResetInputInvalid) {
                  notify(
                    lang === 'vi'
                      ? 'Vui lòng nhập tham số lùi khối hợp lệ!'
                      : 'Please enter a valid rollback target!',
                    'error'
                  );
                  return;
                }
                setShowResetModal(true);
                setResetCode('');
                setResetConfirmed(false);
                setResetResult(null);
              }}
              disabled={isResetInputInvalid}
              className={`btn-pill ${
                isResetInputInvalid
                  ? 'bg-white/5 text-white/25 border border-white/8 cursor-not-allowed'
                  : 'bg-accent-red text-white hover:bg-red-600'
              }`}
            >
              <RotateCcw size={15} />
              <span>{t.danger_reset_btn}</span>
            </button>
          </div>

          <AnimatePresence>
            {resetResult && (
              <motion.div
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                className={`p-3.5 rounded-xl border flex items-center gap-3 ${
                  resetResult.success
                    ? 'bg-accent-green/10 border-accent-green/30 text-accent-green'
                    : 'bg-accent-red/10 border-accent-red/30 text-accent-red'
                }`}
              >
                {resetResult.success ? <CheckCircle2 size={18} /> : <AlertTriangle size={18} />}
                <span className="text-xs font-semibold">{resetResult.message}</span>
              </motion.div>
            )}
          </AnimatePresence>
        </div>
      </div>

      {/* APPROVAL GATE MODAL: PURGE DATA (01900) */}
      {showPurgeModal && (
        <div className="fixed inset-0 z-[3000] flex items-center justify-center bg-black/75 liquid-glass p-4">
          <div className="w-full max-w-md bg-bg-secondary p-6 flex flex-col gap-5 border border-accent-red/35 rounded-2xl">
            <div className="flex items-start justify-between">
              <div className="flex items-center gap-3">
                <div className="w-11 h-11 rounded-xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center text-accent-red">
                  <Database size={20} />
                </div>
                <div>
                  <h3 className="text-base font-extrabold uppercase text-accent-red">
                    {t.purge_modal_title}
                  </h3>
                  <span className="text-[11px] font-mono text-text-secondary">
                    APPROVAL_GATE • 01900
                  </span>
                </div>
              </div>
              <button
                type="button"
                onClick={() => {
                  setShowPurgeModal(false);
                  setPurgeCode('');
                }}
                className="w-9 h-9 rounded-lg flex items-center justify-center text-text-secondary hover:text-white hover:bg-white/5 cursor-pointer"
              >
                <X size={18} />
              </button>
            </div>

            <p className="text-xs text-text-secondary leading-relaxed">
              {t.purge_modal_desc
                ? t.purge_modal_desc.replace('{0}', '01900')
                : 'Hành động này sẽ xóa dữ liệu cục bộ để đồng bộ lại. Nhập 01900 để xác nhận.'}
            </p>

            <input
              type="text"
              placeholder={
                t.purge_input_placeholder
                  ? t.purge_input_placeholder.replace('{0}', '01900')
                  : 'Nhập mã 01900'
              }
              value={purgeCode}
              onChange={(e) => setPurgeCode(e.target.value)}
              className="w-full min-h-[46px] bg-bg-tertiary border border-white/12 rounded-xl px-4 text-center text-base font-mono font-bold tracking-[0.35em] text-accent-red focus:border-accent-red outline-none"
            />

            <div className="grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => {
                  setShowPurgeModal(false);
                  setPurgeCode('');
                }}
                className="btn-pill bg-bg-tertiary border border-white/12 text-white hover:bg-white/10"
              >
                {t.purge_cancel_btn}
              </button>
              <button
                type="button"
                onClick={handlePurge}
                disabled={isPurging || purgeCode !== '01900'}
                className={`btn-pill ${
                  isPurging || purgeCode !== '01900'
                    ? 'bg-white/5 text-white/25 border border-white/8 cursor-not-allowed'
                    : 'bg-accent-red text-white hover:bg-red-600'
                }`}
              >
                {isPurging ? (lang === 'vi' ? 'Đang xóa...' : 'Purging...') : t.purge_confirm_btn || 'Xóa ngay'}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* APPROVAL GATE MODAL: EMERGENCY RESET */}
      <AnimatePresence>
        {showResetModal && (
          <div className="fixed inset-0 z-[3000] flex items-center justify-center bg-black/80 liquid-glass p-4">
            <motion.div
              initial={{ scale: 0.96, opacity: 0 }}
              animate={{ scale: 1, opacity: 1 }}
              exit={{ scale: 0.96, opacity: 0 }}
              transition={{ duration: 0.16 }}
              className="w-full max-w-lg bg-bg-secondary flex flex-col border border-accent-red/40 rounded-2xl overflow-hidden"
            >
              <div className="bg-accent-red/12 p-5 border-b border-accent-red/20 flex items-center justify-between">
                <div className="flex items-center gap-3">
                  <div className="w-11 h-11 rounded-xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center text-accent-red">
                    <AlertTriangle size={22} />
                  </div>
                  <div>
                    <h3 className="text-base font-extrabold uppercase text-accent-red">
                      {t.danger_confirm_title}
                    </h3>
                    <span className="text-[11px] font-mono text-text-secondary">
                      IRREVERSIBLE_OPERATION
                    </span>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setShowResetModal(false);
                    setResetCode('');
                    setResetConfirmed(false);
                    setResetResult(null);
                  }}
                  className="w-9 h-9 rounded-lg flex items-center justify-center text-text-secondary hover:text-white hover:bg-white/5 cursor-pointer"
                >
                  <X size={18} />
                </button>
              </div>

              <div className="p-5 flex flex-col gap-4">
                <div className="p-3.5 bg-accent-red/8 border border-accent-red/20 rounded-xl text-xs text-white/85 leading-relaxed">
                  {resetMode === 'blocks'
                    ? (t.danger_confirm_desc || '')
                        .replace('{0}', blocksToRemove)
                        .replace('{1}', String(status.highest_height))
                        .replace('{2}', String(status.highest_height - parseInt(blocksToRemove || '0', 10)))
                    : resetMode === 'height'
                    ? lang === 'vi'
                      ? `Quay về chính xác khối #${targetHeightVal} (xóa ${status.highest_height - parseInt(targetHeightVal, 10)} khối), gỡ toàn bộ ban peer và làm sạch mempool.`
                      : `Revert precisely to block #${targetHeightVal} (removing ${status.highest_height - parseInt(targetHeightVal, 10)} blocks), clear bans, and purge mempool.`
                    : lang === 'vi'
                    ? `Xóa các khối cục bộ từ #${status.highest_height} về Fork Point khớp với mã băm ${targetHashVal}.`
                    : `Revert local blocks from #${status.highest_height} to the Fork Point matching hash ${targetHashVal}.`}
                </div>

                <div className="flex items-center justify-center gap-5 py-2 bg-bg-tertiary rounded-xl border border-white/8">
                  <div className="text-center">
                    <span className="text-[11px] font-bold text-accent-red block">HIỆN TẠI</span>
                    <span className="text-xl font-mono font-extrabold text-white">
                      #{status.highest_height}
                    </span>
                  </div>
                  <RotateCcw size={18} className="text-accent-red" />
                  <div className="text-center">
                    <span className="text-[11px] font-bold text-accent-green block">MỤC TIÊU</span>
                    <span className="text-base font-mono font-extrabold text-accent-green">
                      {resetMode === 'blocks'
                        ? `#${status.highest_height - parseInt(blocksToRemove || '0', 10)}`
                        : resetMode === 'height'
                        ? `#${targetHeightVal}`
                        : `${targetHashVal.slice(0, 12)}...`}
                    </span>
                  </div>
                </div>

                <label
                  htmlFor="reset-confirm-checkbox"
                  className="flex items-start gap-3 p-3 bg-bg-tertiary border border-white/8 rounded-xl cursor-pointer"
                >
                  <input
                    id="reset-confirm-checkbox"
                    type="checkbox"
                    checked={resetConfirmed}
                    onChange={(e) => setResetConfirmed(e.target.checked)}
                    className="mt-0.5 w-4 h-4 accent-red-500 cursor-pointer shrink-0"
                  />
                  <span className="text-xs text-white/80 leading-relaxed select-none">
                    {t.danger_confirm_warning}
                  </span>
                </label>

                <div className="flex flex-col gap-1.5">
                  <label className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
                    {t.danger_code_label} (01900)
                  </label>
                  <input
                    type="text"
                    placeholder="Nhập mã 01900"
                    value={resetCode}
                    onChange={(e) => setResetCode(e.target.value)}
                    className="w-full min-h-[46px] bg-bg-tertiary border border-accent-red/25 rounded-xl px-4 text-center text-base font-mono font-bold tracking-[0.35em] text-accent-red focus:border-accent-red outline-none"
                  />
                </div>

                {resetResult && !resetResult.success && (
                  <div className="p-3 bg-accent-red/12 border border-accent-red/30 rounded-xl flex items-start gap-2.5 text-xs text-red-200">
                    <AlertTriangle size={16} className="text-accent-red shrink-0 mt-0.5" />
                    <span>{resetResult.message}</span>
                  </div>
                )}

                <div className="grid grid-cols-2 gap-3 pt-1">
                  <button
                    type="button"
                    onClick={() => {
                      setShowResetModal(false);
                      setResetCode('');
                      setResetConfirmed(false);
                      setResetResult(null);
                    }}
                    className="btn-pill bg-bg-tertiary border border-white/12 text-white hover:bg-white/10"
                  >
                    {t.danger_cancel_btn}
                  </button>
                  <button
                    type="button"
                    onClick={handleEmergencyReset}
                    disabled={isResetting || resetCode !== '01900' || !resetConfirmed}
                    className={`btn-pill ${
                      isResetting || resetCode !== '01900' || !resetConfirmed
                        ? 'bg-white/5 text-white/25 border border-white/8 cursor-not-allowed'
                        : 'bg-accent-red text-white hover:bg-red-600'
                    }`}
                  >
                    {isResetting ? (
                      <>
                        <RotateCcw size={15} className="animate-spin" />
                        <span>{t.danger_processing}</span>
                      </>
                    ) : (
                      <>
                        <AlertTriangle size={15} />
                        <span>{t.danger_confirm_btn}</span>
                      </>
                    )}
                  </button>
                </div>
              </div>
            </motion.div>
          </div>
        )}
      </AnimatePresence>
    </div>
  );
};

export default MonitorView;

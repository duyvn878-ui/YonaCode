/**
 * @file MinerView.tsx
 * @brief Giao diện đào Full Node — YONACODE TACTICAL MATRIX V2.0 (Heavy UI)
 * @details
 *   - Chuyên sâu cho Full Node: Realtime Throughput, CPU/GPU/Hybrid selector, Core Stress Level, Transmission Terminal.
 *   - Không tích hợp các thành phần tạo/khôi phục ví nhẹ (Light Mining) để tuân thủ ranh giới UI.
 *   - 100% số liệu thật từ Backend Go/Rust, responsive không khóa cứng chiều cao.
 */

import React, { useState, useEffect, useRef } from 'react';
import {
  Pickaxe,
  Zap,
  Activity,
  AlertTriangle,
  ShieldCheck,
  Cpu,
  TrendingUp,
  Globe,
  Terminal,
} from 'lucide-react';
import { useLanguage } from '../../LanguageContext';
import api from '../../api';
import type { NodeStatus, MinerStatus, BlockHeader } from '../../api';
import { formatDifficulty, formatBtcZ } from '../../utils';

interface MinerViewProps {
  status: NodeStatus | null;
  minerStatus: MinerStatus | null;
  latestBlock?: BlockHeader | null;
  balance?: number;
  handleToggleMiner: () => Promise<void>;
  onNotify: (msg: string, type: 'info' | 'success' | 'error' | 'finality') => void;
  isStopping?: boolean;
}

interface TerminalEntry {
  id: string;
  time: string;
  tag: 'CORE' | 'DAA' | 'POW' | 'SYNC' | 'BLOCK';
  message: string;
}

const formatHashrate = (rate: number) => {
  if (rate >= 1e12) return { value: (rate / 1e12).toFixed(2), unit: 'TH/s' };
  if (rate >= 1e9) return { value: (rate / 1e9).toFixed(2), unit: 'GH/s' };
  if (rate >= 1e6) return { value: (rate / 1e6).toFixed(2), unit: 'MH/s' };
  if (rate >= 1e3) return { value: (rate / 1e3).toFixed(2), unit: 'KH/s' };
  return { value: rate.toLocaleString(), unit: 'H/s' };
};

const MinerView: React.FC<MinerViewProps> = ({
  status,
  minerStatus,
  latestBlock = null,
  balance = 0,
  handleToggleMiner,
  onNotify,
  isStopping = false,
}) => {
  const { t } = useLanguage();
  const [intensity, setIntensity] = useState(status?.cpu_intensity || 50);
  const [deviceMode, setDeviceMode] = useState<string>(() => {
    return status?.mining_device || localStorage.getItem('solo_mining_device') || 'gpu';
  });
  const [terminalLogs, setTerminalLogs] = useState<TerminalEntry[]>([]);
  const lastLoggedHeightRef = useRef<number>(-1);
  const lastMiningStateRef = useRef<boolean | null>(null);

  useEffect(() => {
    if (status?.cpu_intensity !== undefined) {
      setIntensity(status.cpu_intensity);
    }
  }, [status?.cpu_intensity]);

  // Đồng bộ thiết bị từ Backend mà không tự ý ép ghi đè sang API
  useEffect(() => {
    if (status?.mining_device) {
      setDeviceMode(status.mining_device);
      localStorage.setItem('solo_mining_device', status.mining_device);
    }
  }, [status?.mining_device]);

  const isMining = status?.node_mode === 'full-mining';
  const hashrate = status?.hashrate || minerStatus?.hashrate || 0;
  const { value: hashrateValue, unit: hashrateUnit } = formatHashrate(hashrate);
  const gracePeriodRemaining = Math.ceil(
    status?.grace_period_remaining || minerStatus?.grace_period_remaining || 0
  );
  const peerCount = status?.peers?.count ?? 0;
  const currentHeight = status?.highest_height ?? 0;
  const powAlgo = currentHeight >= 38500 ? 'YONA_HASH_V2' : 'BLAKE3_V1';

  // Ghi nhận dòng sự kiện thật vào Transmission Terminal khi có thay đổi khối / trạng thái đào
  useEffect(() => {
    const nowStr = new Date().toLocaleTimeString();

    if (terminalLogs.length === 0) {
      setTerminalLogs([
        {
          id: `init-core-${Date.now()}`,
          time: nowStr,
          tag: 'CORE',
          message: t.log_core_init,
        },
        {
          id: `init-daa-${Date.now()}`,
          time: nowStr,
          tag: 'DAA',
          message: `${t.log_daa_aligned} | ALGO=${powAlgo} | TARGET=75s`,
        },
      ]);
    }
  }, [t.log_core_init, t.log_daa_aligned, powAlgo, terminalLogs.length]);

  useEffect(() => {
    if (!status) return;
    const nowStr = new Date().toLocaleTimeString();

    if (lastMiningStateRef.current !== isMining) {
      lastMiningStateRef.current = isMining;
      const miningMsg = isMining
        ? deviceMode === 'gpu'
          ? t.log_pow_scanning_gpu
          : deviceMode === 'hybrid'
          ? t.log_pow_scanning_hybrid
          : t.log_pow_scanning_cpu
        : `Node đang ở chế độ xác minh (${status.sync?.state || 'IDLE'}) — Thợ đào tạm dừng.`;

      setTerminalLogs((prev) =>
        [
          ...prev,
          {
            id: `mine-${Date.now()}-${Math.random()}`,
            time: nowStr,
            tag: 'POW' as const,
            message: `${miningMsg} [${deviceMode.toUpperCase()} @ ${intensity}%]`,
          },
        ].slice(-30)
      );
    }
  }, [
    isMining,
    deviceMode,
    intensity,
    status,
    t.log_pow_scanning_gpu,
    t.log_pow_scanning_hybrid,
    t.log_pow_scanning_cpu,
  ]);

  useEffect(() => {
    if (!status || currentHeight <= 0 || currentHeight === lastLoggedHeightRef.current) return;
    lastLoggedHeightRef.current = currentHeight;
    const nowStr = new Date().toLocaleTimeString();
    const shortHash = latestBlock?.hash
      ? `${latestBlock.hash.slice(0, 12)}...${latestBlock.hash.slice(-8)}`
      : 'SYNCED';

    setTerminalLogs((prev) =>
      [
        ...prev,
        {
          id: `blk-${currentHeight}-${Date.now()}`,
          time: nowStr,
          tag: 'BLOCK' as const,
          message: `TIP=#${currentHeight.toLocaleString()} | HASH=${shortHash} | DIFF=${formatDifficulty(status.difficulty)} | PEERS=${peerCount}`,
        },
      ].slice(-30)
    );
  }, [currentHeight, latestBlock?.hash, status, peerCount]);

  const handleIntensityChange = async (val: number) => {
    setIntensity(val);
    try {
      await api.setCpuIntensity(val);
      onNotify(`Đã cập nhật mức tải lõi khai thác: ${val}%`, 'success');
    } catch (e) {
      onNotify(`Lỗi cập nhật mức tải: ${(e as Error).message}`, 'error');
    }
  };

  const handleDeviceChange = async (device: string) => {
    const prevDevice = deviceMode;
    setDeviceMode(device);
    localStorage.setItem('solo_mining_device', device);
    try {
      const res = await api.setMiningDevice(device);
      if (res.mining_device !== device) {
        setDeviceMode(res.mining_device);
        localStorage.setItem('solo_mining_device', res.mining_device);
      }
      onNotify(`Đã chuyển thiết bị khai thác sang: ${device.toUpperCase()}`, 'success');
    } catch (e) {
      setDeviceMode(prevDevice);
      localStorage.setItem('solo_mining_device', prevDevice);
      onNotify(`Lỗi đổi thiết bị: ${(e as Error).message}`, 'error');
    }
  };

  const isSyncing = status?.sync?.state === 'SYNCING' || status?.sync?.state === 'BOOTSTRAPPING';
  const syncProgress = (() => {
    if (!status?.sync) return 0;
    const isSnapshot = status.sync.state === 'BOOTSTRAPPING';
    if (isSnapshot && status.sync.snapshot_chunks_total && status.sync.snapshot_chunks_total > 0) {
      return ((status.sync.snapshot_chunks_loaded || 0) / status.sync.snapshot_chunks_total) * 100;
    }
    if (status.sync.executing) {
      return status.sync.target > 0 ? (status.sync.current / status.sync.target) * 100 : 0;
    }
    if (status.sync.downloading && status.sync.downloading > 0) {
      return status.sync.target > 0 ? (status.sync.downloading / status.sync.target) * 100 : 0;
    }
    return 0;
  })();

  return (
    <div className="flex flex-col gap-5 w-full pb-8">
      {/* TOP BENTO ROW: Control (4) + Realtime Throughput (5) + Hardware Optimizer (3) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5 items-stretch">
        {/* 1. System Mode & Toggle Control */}
        <div className="xl:col-span-4 vanguard-glass justify-between gap-5">
          <div className="flex flex-col gap-4">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-3">
                <div className="w-10 h-10 rounded-xl bg-accent-blue/15 border border-accent-blue/25 flex items-center justify-center text-accent-blue">
                  <Zap size={19} />
                </div>
                <div className="flex flex-col">
                  <span className="text-xs font-bold uppercase tracking-wider text-text-secondary">
                    {t.miner_status}
                  </span>
                  <span className="text-[11px] font-mono text-text-muted">SYSTEM_MODE</span>
                </div>
              </div>
              <span
                className={`status-pill border ${
                  isMining
                    ? 'bg-accent-green/12 border-accent-green/35 text-accent-green'
                    : isSyncing
                    ? 'bg-accent-blue/12 border-accent-blue/35 text-accent-blue'
                    : 'bg-bg-tertiary border-white/10 text-text-secondary'
                }`}
              >
                {isMining ? 'MINING' : isSyncing ? 'SYNCING' : 'STANDBY'}
              </span>
            </div>

            <div className="p-4 vanguard-stats-card flex flex-col gap-3">
              <span
                className={`text-lg font-extrabold tracking-tight ${
                  isMining ? 'text-accent-green' : 'text-accent-blue'
                }`}
              >
                {isMining
                  ? t.miner_mode_active
                  : isSyncing
                  ? 'SYNCING_DATA'
                  : t.verify_only}
              </span>

              {isSyncing && status?.sync && (
                <div className="flex flex-col gap-2">
                  <div className="flex justify-between text-xs font-mono">
                    <span className="text-accent-blue font-semibold">
                      {status.sync.state === 'BOOTSTRAPPING'
                        ? 'Snapshot Progress'
                        : status.sync.executing
                        ? 'Validating Blocks'
                        : 'Downloading Blocks'}
                    </span>
                    <span className="text-white tabular-nums">{syncProgress.toFixed(1)}%</span>
                  </div>
                  <div className="h-2 w-full bg-bg-primary rounded-full overflow-hidden border border-white/8">
                    <div
                      className="h-full bg-accent-blue transition-all duration-500"
                      style={{ width: `${Math.min(100, Math.max(0, syncProgress))}%` }}
                    />
                  </div>
                  <div className="flex justify-between text-[11px] font-mono text-text-muted tabular-nums">
                    <span>CUR: #{status.sync.current}</span>
                    <span>TARGET: #{status.sync.target}</span>
                  </div>
                </div>
              )}

              {!isMining && !isSyncing && (
                <p className="text-xs text-text-secondary leading-relaxed">
                  {t.no_mining}{' '}
                  <span className="text-accent-blue font-semibold">{t.sync_to_mine_hint}</span>
                </p>
              )}
            </div>
          </div>

          <div className="flex flex-col gap-4">
            {/* Primary Pill Action Button (>= 48px) */}
            <button
              type="button"
              onClick={!isStopping && gracePeriodRemaining === 0 ? handleToggleMiner : undefined}
              disabled={isStopping || gracePeriodRemaining > 0}
              className={`btn-pill w-full min-h-[48px] border ${
                isStopping || gracePeriodRemaining > 0
                  ? 'bg-bg-tertiary border-white/10 text-text-muted cursor-not-allowed'
                  : isMining
                  ? 'bg-accent-red/15 border-accent-red/40 hover:bg-accent-red/25 text-accent-red'
                  : 'bg-accent-green text-black border-accent-green hover:bg-emerald-400'
              }`}
            >
              {gracePeriodRemaining > 0 ? (
                <>
                  <Activity size={16} className="animate-spin" />
                  <span>SCANNING NETWORK ({gracePeriodRemaining}s)...</span>
                </>
              ) : (
                <>
                  <Pickaxe size={16} className={isStopping ? 'animate-spin' : ''} />
                  <span>
                    {isStopping
                      ? 'STOPPING...'
                      : isMining
                      ? t.mining_stop_btn
                      : t.mining_start_btn}
                  </span>
                </>
              )}
            </button>

            {/* Telemetry Summary */}
            <div className="p-4 vanguard-stats-card flex flex-col gap-2.5">
              <span className="text-[11px] font-bold uppercase text-text-muted tracking-wider">
                {t.telemetry_title}
              </span>
              <div className="flex items-center justify-between text-xs">
                <span className="flex items-center gap-2 text-text-secondary font-medium">
                  <Globe size={14} className="text-accent-blue" />
                  {t.telemetry_peers}
                </span>
                <span className="flex items-center gap-2 font-mono font-bold text-white tabular-nums">
                  {peerCount}
                  <span
                    className={`w-2 h-2 rounded-full ${
                      peerCount > 0 ? 'bg-accent-green' : 'bg-accent-amber'
                    }`}
                  />
                </span>
              </div>
              <div className="h-[1px] bg-white/8" />
              <div className="flex items-center justify-between text-xs">
                <span className="flex items-center gap-2 text-text-secondary font-medium">
                  <Activity size={14} className="text-accent-amber" />
                  {t.telemetry_diff}
                </span>
                <span className="px-2.5 py-0.5 rounded-full bg-accent-amber/12 border border-accent-amber/25 text-accent-amber font-mono font-bold text-[11px]">
                  {status?.difficulty ? formatDifficulty(status.difficulty) : '--'}
                </span>
              </div>
            </div>
          </div>
        </div>

        {/* 2. Realtime Hashrate Centerpiece */}
        <div className="xl:col-span-5 vanguard-glass items-center justify-center text-center gap-6 py-8">
          <div className="inline-flex items-center gap-2 px-4 py-1.5 rounded-full bg-bg-tertiary border border-white/10">
            <Activity size={15} className="text-accent-blue" />
            <span className="text-xs font-mono font-bold tracking-wider uppercase text-text-secondary">
              SYSTEM_THROUGHPUT_REALTIME
            </span>
          </div>

          <div className="flex flex-wrap items-baseline justify-center gap-3 px-2">
            <span className="text-5xl sm:text-6xl lg:text-7xl font-mono font-extrabold text-white tracking-tight tabular-nums leading-none">
              {hashrateValue}
            </span>
            <span className="text-xl sm:text-2xl font-mono font-bold text-accent-blue uppercase">
              {hashrateUnit}
            </span>
          </div>

          <div className="grid grid-cols-2 gap-4 w-full max-w-md pt-4 border-t border-white/8">
            <div className="p-3.5 rounded-xl bg-bg-tertiary border border-white/8 flex flex-col items-center gap-1">
              <span className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
                BLOCK REWARD
              </span>
              <div className="flex items-baseline gap-1.5">
                <span className="text-lg font-mono font-bold text-accent-amber tabular-nums">
                  {(status?.block_reward || 0).toLocaleString(undefined, {
                    minimumFractionDigits: 4,
                    maximumFractionDigits: 6,
                  })}
                </span>
                <span className="text-xs font-bold text-accent-amber">GO</span>
              </div>
            </div>

            <div className="p-3.5 rounded-xl bg-bg-tertiary border border-white/8 flex flex-col items-center gap-1">
              <span className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
                NETWORK DIFFICULTY
              </span>
              <span className="text-lg font-mono font-bold text-accent-green tabular-nums">
                {status?.difficulty ? formatDifficulty(status.difficulty) : '...'}
              </span>
            </div>
          </div>
        </div>

        {/* 3. Hardware Device & Core Stress Level */}
        <div className="xl:col-span-3 vanguard-glass justify-between gap-4">
          <div className="flex flex-col gap-4">
            <div className="flex items-center gap-3">
              <div className="w-10 h-10 rounded-xl bg-accent-amber/15 border border-accent-amber/25 flex items-center justify-center text-accent-amber shrink-0">
                <Cpu size={20} />
              </div>
              <div className="flex flex-col">
                <span className="text-xs font-bold uppercase tracking-wider text-white">
                  {t.miner_title}
                </span>
                <span className="text-[11px] font-mono text-accent-amber">
                  HARDWARE_OPTIMIZER
                </span>
              </div>
            </div>

            {/* Device Selector: CPU ONLY / GPU ONLY / HYBRID */}
            <div className="p-3.5 vanguard-stats-card flex flex-col gap-3">
              <span className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
                {t.mining_device}
              </span>
              <div className="grid grid-cols-3 gap-1.5 bg-bg-primary p-1 rounded-xl border border-white/8">
                {(['cpu', 'gpu', 'hybrid'] as const).map((dev) => {
                  const isDisabled = dev === 'cpu' || dev === 'hybrid';
                  const isActive = deviceMode === dev;
                  return (
                    <button
                      key={dev}
                      type="button"
                      disabled={isDisabled}
                      title={
                        isDisabled
                          ? t.cpu_locked_tooltip || 'Tính năng đào bằng CPU đang tạm khóa'
                          : ''
                      }
                      onClick={() => handleDeviceChange(dev)}
                      className={`min-h-[38px] px-1.5 text-[11px] font-bold uppercase rounded-lg transition-colors ${
                        isActive
                          ? 'bg-accent-blue text-white'
                          : isDisabled
                          ? 'text-text-muted/60 cursor-not-allowed line-through'
                          : 'text-text-secondary hover:text-white hover:bg-white/5 cursor-pointer'
                      }`}
                    >
                      {dev === 'cpu'
                        ? t.mining_device_cpu
                        : dev === 'gpu'
                        ? t.mining_device_gpu
                        : t.mining_device_hybrid}
                    </button>
                  );
                })}
              </div>
              <p className="text-xs text-amber-300/90 leading-relaxed bg-accent-amber/10 border border-accent-amber/20 p-2.5 rounded-xl">
                {t.gpu_nvidia_only}
              </p>
            </div>

            {/* Core Stress Level Slider */}
            <div className="p-4 vanguard-stats-card flex flex-col gap-3">
              <div className="flex justify-between items-baseline">
                <span className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
                  CORE_STRESS_LVL
                </span>
                <span className="text-2xl font-mono font-extrabold text-accent-amber tabular-nums">
                  {intensity}%
                </span>
              </div>

              <input
                type="range"
                min="1"
                max="100"
                value={intensity}
                onChange={(e) => setIntensity(parseInt(e.target.value, 10))}
                onMouseUp={(e) =>
                  handleIntensityChange(parseInt((e.target as HTMLInputElement).value, 10))
                }
                onTouchEnd={(e) =>
                  handleIntensityChange(parseInt((e.target as HTMLInputElement).value, 10))
                }
                className="w-full accent-accent-amber h-2 bg-bg-primary rounded-full cursor-pointer"
              />

              <div className="flex items-start gap-2.5 p-2.5 bg-accent-amber/10 rounded-xl border border-accent-amber/20 text-xs text-amber-200 leading-relaxed">
                <AlertTriangle size={15} className="text-accent-amber shrink-0 mt-0.5" />
                <span>{t.thermal_warning}</span>
              </div>
            </div>
          </div>

          {/* Consensus Engine Badge (Dữ liệu thật) */}
          <div className="p-3.5 rounded-xl bg-accent-blue/8 border border-accent-blue/20 flex items-center justify-between gap-2">
            <div className="flex flex-col">
              <span className="text-[11px] font-semibold text-text-secondary uppercase">
                POW ENGINE
              </span>
              <span className="text-xs font-mono font-bold text-white">{powAlgo} • LWMA-120</span>
            </div>
            <div className="w-9 h-9 rounded-lg bg-accent-green/15 text-accent-green flex items-center justify-center shrink-0">
              <ShieldCheck size={19} />
            </div>
          </div>
        </div>
      </div>

      {/* BOTTOM ROW: Transmission Terminal (8) + Reward & Recipient Entity (4) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        {/* Live Transmission Protocol Terminal */}
        <div className="xl:col-span-8 vanguard-glass gap-4">
          <div className="flex flex-wrap items-center justify-between gap-3 pb-3 border-b border-white/8">
            <div className="flex items-center gap-2.5">
              <Terminal size={17} className="text-accent-blue" />
              <span className="text-xs font-extrabold uppercase tracking-wider text-white">
                TRANSMISSION_PROTOCOL
              </span>
            </div>
            <div className="flex items-center gap-2 bg-bg-tertiary px-3 py-1 rounded-full border border-white/8 text-[11px] font-mono">
              <span className="w-2 h-2 rounded-full bg-accent-blue" />
              <span className="text-accent-blue font-bold">LIVE_TELEMETRY</span>
              <span className="text-text-muted">| SCL_CORE</span>
            </div>
          </div>

          <div className="bg-bg-primary rounded-xl p-4 font-mono text-xs leading-relaxed h-[260px] overflow-y-auto space-y-2.5 custom-scrollbar border border-white/8">
            {terminalLogs.map((entry) => {
              const tagColor =
                entry.tag === 'POW'
                  ? 'text-accent-green'
                  : entry.tag === 'DAA'
                  ? 'text-accent-amber'
                  : entry.tag === 'BLOCK'
                  ? 'text-purple-400'
                  : 'text-accent-blue';
              return (
                <div key={entry.id} className="flex items-start gap-3">
                  <span className="text-text-muted shrink-0 tabular-nums">{entry.time}</span>
                  <span className={`${tagColor} font-bold min-w-[64px] shrink-0`}>
                    [{entry.tag}]
                  </span>
                  <span className="text-white/85 break-words">{entry.message}</span>
                </div>
              );
            })}
            <div className="pt-2 text-text-muted text-[11px] border-t border-white/6">
              {t.log_waiting_peer}
            </div>
          </div>
        </div>

        {/* Reward & Active Recipient Card (Dữ liệu thật) */}
        <div className="xl:col-span-4 vanguard-glass justify-between gap-4">
          <div className="flex items-center gap-3 pb-3 border-b border-white/8">
            <div className="w-9 h-9 rounded-xl bg-accent-green/15 border border-accent-green/25 flex items-center justify-center text-accent-green">
              <TrendingUp size={18} />
            </div>
            <span className="text-xs font-extrabold uppercase tracking-wider text-white">
              WALLET BALANCE & RECIPIENT
            </span>
          </div>

          <div className="flex flex-col items-center justify-center py-3 text-center">
            <span className="text-4xl font-mono font-extrabold text-white tabular-nums">
              {formatBtcZ(balance)}
            </span>
            <span className="text-xs font-mono font-bold text-accent-blue uppercase tracking-wider mt-1">
              GO BALANCE (NODE WALLET)
            </span>
          </div>

          <div className="flex flex-col gap-3">
            <div className="flex justify-between items-center p-3.5 vanguard-stats-card text-xs">
              <span className="text-text-secondary font-semibold">NODE MODE</span>
              <span
                className={`font-mono font-bold ${
                  isMining ? 'text-accent-green' : 'text-accent-blue'
                }`}
              >
                {isMining ? 'FULL-MINING' : 'VERIFY-ONLY'}
              </span>
            </div>

            <div className="p-3.5 vanguard-stats-card flex flex-col gap-2">
              <div className="flex justify-between items-center">
                <span className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
                  {t.recipient_entity}
                </span>
                <ShieldCheck size={14} className="text-accent-blue" />
              </div>
              <span className="text-xs font-mono font-semibold text-accent-blue break-all bg-bg-primary p-2.5 rounded-lg border border-white/8">
                {minerStatus?.miner_address || 'Chưa thiết lập địa chỉ nhận thưởng'}
              </span>
            </div>
          </div>

          <div className="pt-3 border-t border-white/8 text-[11px] font-mono text-text-muted text-center uppercase tracking-wider">
            YONACODE TACTICAL MATRIX V2.0
          </div>
        </div>
      </div>
    </div>
  );
};

export default MinerView;

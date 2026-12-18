/**
 * @file UnifiedExplorerPanel.tsx
 * @brief Panel Khám phá Mạng lưới Bento 2x2 — Dữ liệu thật 100%, không hardcode
 */

import { Activity, Database, Globe, Zap, Hexagon } from 'lucide-react';
import type { NodeStatus, MinerStatus, Transaction, BlockHeader } from '../../api';
import { useLanguage } from '../../LanguageContext';

interface UnifiedExplorerPanelProps {
  status: NodeStatus | null;
  miner: MinerStatus | null;
  transactions: Transaction[];
  blocks: BlockHeader[];
  supply: number;
  onTransactionClick: (tx: Transaction) => void;
}

const ExplorerStatBlock = ({
  title,
  value,
  label,
  icon: Icon,
  colorClass,
  bgClass,
  chartData,
}: {
  title: string;
  value: string | number;
  label: string;
  icon: any;
  colorClass: string;
  bgClass: string;
  chartData?: number[];
}) => (
  <div className="p-5 bg-bg-tertiary border border-white/8 rounded-2xl flex flex-col justify-between gap-3 hover:border-white/15 transition-colors">
    <div className="flex items-center justify-between gap-2">
      <div
        className={`w-10 h-10 rounded-xl flex items-center justify-center border ${bgClass} ${colorClass} shrink-0`}
      >
        <Icon size={19} />
      </div>
      <span className="text-[11px] font-bold uppercase tracking-wider text-text-secondary text-right">
        {title}
      </span>
    </div>

    <div className="flex flex-col gap-1.5">
      <span className="text-xl sm:text-2xl font-mono font-bold text-white tabular-nums truncate">
        {value}
      </span>

      {chartData && chartData.length > 1 && (
        <div className="w-full h-9 overflow-hidden rounded-lg bg-bg-primary border border-white/8 p-1">
          <svg className="w-full h-full" viewBox="0 0 100 30" preserveAspectRatio="none">
            <defs>
              <linearGradient id={`grad-${title.replace(/\s+/g, '-')}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor="rgba(31, 139, 255, 0.35)" />
                <stop offset="100%" stopColor="rgba(31, 139, 255, 0.0)" />
              </linearGradient>
            </defs>
            {(() => {
              const max = Math.max(...chartData, 1);
              const min = Math.min(...chartData, 0);
              const points = chartData.map((val, idx) => {
                const x = (idx / (chartData.length - 1)) * 100;
                const y = max === min ? 15 : 28 - ((val - min) / (max - min)) * 26;
                return { x, y };
              });
              const pathData =
                `M 0 30 ` +
                points.map((p) => `L ${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(' ') +
                ` L 100 30 Z`;
              const lineData = points
                .map((p, idx) => (idx === 0 ? 'M' : 'L') + ` ${p.x.toFixed(1)} ${p.y.toFixed(1)}`)
                .join(' ');
              return (
                <>
                  <path d={pathData} fill={`url(#grad-${title.replace(/\s+/g, '-')})`} />
                  <path d={lineData} fill="none" stroke="#1f8bff" strokeWidth="1.5" />
                </>
              );
            })()}
          </svg>
        </div>
      )}

      <span className="text-[11px] font-medium text-text-muted uppercase tracking-wider truncate">
        {label}
      </span>
    </div>
  </div>
);

const UnifiedExplorerPanel: React.FC<UnifiedExplorerPanelProps> = ({
  status,
  blocks,
  supply,
}) => {
  const { t } = useLanguage();

  const hashrateNum = status?.network_hashrate || 0;
  const formatH = (h: number) => {
    if (h >= 1e12) return `${(h / 1e12).toFixed(2)} TH/s`;
    if (h >= 1e9) return `${(h / 1e9).toFixed(2)} GH/s`;
    if (h >= 1e6) return `${(h / 1e6).toFixed(2)} MH/s`;
    if (h >= 1e3) return `${(h / 1e3).toFixed(2)} KH/s`;
    return `${h.toFixed(0)} H/s`;
  };

  // Tính thời gian khối trung bình thực tế thay vì hiển thị giờ máy tính
  const avgBlockTime = status?.avg_block_time || 0;
  const latestBlockTs = blocks && blocks.length > 0 ? Number(blocks[0].timestamp) || 0 : 0;
  const elapsedSec =
    latestBlockTs > 0 ? Math.max(0, Math.floor(Date.now() / 1000) - latestBlockTs) : null;
  const blockTimeDisplay =
    avgBlockTime > 0 ? `~${avgBlockTime.toFixed(1)}s` : '75.0s (TARGET)';
  const blockTimeSub =
    elapsedSec !== null ? `LAST BLOCK: ${elapsedSec}s AGO` : t.l1_block_production || 'TARGET 75s / BLOCK';

  const currentHeight = status?.highest_height || 0;
  const algoLabel = currentHeight >= 38500 ? 'YONA_HASH (HF #38500)' : 'BLAKE3_DERIVE_KEY';

  return (
    <div className="glass-card flex flex-col gap-5">
      {/* Header */}
      <div className="flex items-center gap-3.5 pb-4 border-b border-white/8">
        <div className="w-10 h-10 rounded-xl bg-accent-blue/15 border border-accent-blue/25 flex items-center justify-center text-accent-blue shrink-0">
          <Globe size={20} />
        </div>
        <div className="flex flex-col">
          <h2 className="text-base font-extrabold text-white uppercase tracking-wide">
            {t.explorer}
          </h2>
          <span className="text-[11px] font-mono text-text-secondary">
            NETWORK_TELEMETRY_MATRIX
          </span>
        </div>
      </div>

      {/* Bento 2x2 HUD */}
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
        <ExplorerStatBlock
          title={t.mining_intel || 'NETWORK HASHRATE'}
          value={formatH(hashrateNum)}
          label={t.throughput_efficiency || 'ESTIMATED THROUGHPUT'}
          icon={Zap}
          colorClass="text-accent-blue"
          bgClass="bg-accent-blue/12 border-accent-blue/25"
          chartData={status?.network_hashrate_history}
        />

        <ExplorerStatBlock
          title={t.storage_label || 'TOTAL SUPPLY'}
          value={
            typeof supply === 'number'
              ? supply.toLocaleString('en-US', {
                  minimumFractionDigits: 2,
                  maximumFractionDigits: 2,
                })
              : supply
          }
          label={t.go_supply_l0 || 'CIRCULATING GO (MAX 20M)'}
          icon={Database}
          colorClass="text-accent-amber"
          bgClass="bg-accent-amber/12 border-accent-amber/25"
        />

        <ExplorerStatBlock
          title={t.network_intel || 'BLOCK HEIGHT'}
          value={
            currentHeight === 0 &&
            status?.sync?.state !== 'SYNCED' &&
            status?.sync?.state !== 'STREAMING'
              ? 'SCANNING...'
              : `#${currentHeight.toLocaleString()}`
          }
          label={
            status?.sync?.target && status.sync.target > currentHeight
              ? `TARGET #${status.sync.target.toLocaleString()}`
              : t.verified_block_stamp || 'CANONICAL TIP'
          }
          icon={Hexagon}
          colorClass="text-accent-green"
          bgClass="bg-accent-green/12 border-accent-green/25"
        />

        <ExplorerStatBlock
          title={t.block_time_label || 'BLOCK CADENCE'}
          value={blockTimeDisplay}
          label={blockTimeSub}
          icon={Activity}
          colorClass="text-purple-400"
          bgClass="bg-purple-500/12 border-purple-500/25"
        />
      </div>

      {/* Lịch sử biến động tốc độ băm toàn mạng */}
      {status?.network_hashrate_history && status.network_hashrate_history.length > 0 && (
        <div className="p-4 bg-bg-tertiary border border-white/8 rounded-2xl flex flex-col gap-3">
          <div className="flex items-center justify-between border-b border-white/8 pb-2.5">
            <span className="text-xs font-bold text-accent-blue uppercase tracking-wider">
              {t.network_hashrate_history_title}
            </span>
            <span className="text-[11px] font-mono text-text-muted">
              {status.network_hashrate_history.length} BLOCKS
            </span>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-3 gap-2 max-h-[150px] overflow-y-auto custom-scrollbar pr-1">
            {status.network_hashrate_history.map((rate, index) => {
              const blockHeight =
                currentHeight - (status.network_hashrate_history.length - 1 - index);
              if (blockHeight < 0) return null;
              return (
                <div
                  key={index}
                  className="flex flex-col p-2.5 bg-bg-secondary border border-white/8 rounded-xl border-l-2 border-l-accent-blue/60"
                >
                  <span className="text-[11px] text-text-muted font-mono">
                    #{blockHeight}
                  </span>
                  <span className="text-xs text-white font-mono font-bold tabular-nums mt-0.5">
                    {formatH(rate)}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* Top Miners */}
      {status?.top_miners && status.top_miners.length > 0 && (
        <div className="p-4 bg-bg-tertiary border border-white/8 rounded-2xl flex flex-col gap-3">
          <div className="flex flex-col gap-1 border-b border-white/8 pb-2.5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-bold text-accent-green uppercase tracking-wider">
                {t.top_miners_title}
              </span>
              <span className="text-[11px] font-mono text-text-muted">
                {status.top_miners.length} ACTIVE
              </span>
            </div>
            {t.top_miners_description && (
              <p className="text-xs text-text-secondary leading-relaxed">
                {t.top_miners_description}
              </p>
            )}
          </div>

          <div className="flex flex-col gap-1.5 max-h-[190px] overflow-y-auto custom-scrollbar pr-1">
            <div className="grid grid-cols-12 gap-2 text-[11px] font-semibold text-text-muted uppercase px-3 py-1">
              <span className="col-span-6">{t.wallet_address_label}</span>
              <span className="col-span-2 text-right">{t.blocks_mined_label}</span>
              <span className="col-span-2 text-right">{t.percentage_label}</span>
              <span className="col-span-2 text-right">{t.hashrate_label}</span>
            </div>

            {status.top_miners.map((m, idx) => (
              <div
                key={idx}
                className="grid grid-cols-12 gap-2 items-center px-3 py-2 bg-bg-secondary border border-white/6 rounded-xl"
              >
                <span className="col-span-6 font-mono text-xs text-white/90 truncate flex items-center gap-2">
                  <span className="w-5 h-5 rounded-md bg-accent-green/15 text-accent-green text-[11px] flex items-center justify-center font-bold shrink-0">
                    {idx + 1}
                  </span>
                  <span className="truncate">
                    {m.address.substring(0, 8)}...{m.address.substring(m.address.length - 6)}
                  </span>
                </span>
                <span className="col-span-2 text-right font-mono text-xs text-white font-semibold tabular-nums">
                  {m.blocks_mined}
                </span>
                <span className="col-span-2 text-right font-mono text-xs text-accent-green font-semibold tabular-nums">
                  {m.percentage.toFixed(1)}%
                </span>
                <span className="col-span-2 text-right font-mono text-xs text-text-secondary tabular-nums truncate">
                  {formatH(m.hashrate_est)}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Core Diagnostics — Dữ liệu thực, không còn SP1 giả */}
      <div className="mt-auto p-4 bg-bg-tertiary border border-white/8 rounded-2xl flex flex-col gap-3">
        <div className="flex items-center justify-between">
          <span className="text-xs font-bold text-text-secondary uppercase tracking-wider">
            CORE DIAGNOSTICS
          </span>
          <span className="inline-flex items-center gap-1.5 text-[11px] font-mono font-bold text-accent-blue">
            <span className="w-2 h-2 rounded-full bg-accent-blue" />
            FINALIZED #{status?.finalized ?? 0}
          </span>
        </div>

        <div className="grid grid-cols-2 gap-3 pt-1">
          <div className="p-3 rounded-xl bg-bg-secondary border border-white/6 flex flex-col gap-0.5">
            <span className="text-[11px] font-semibold text-text-muted uppercase">POW_ALGO</span>
            <span className="text-xs font-mono font-bold text-white truncate">{algoLabel}</span>
          </div>
          <div className="p-3 rounded-xl bg-bg-secondary border border-white/6 flex flex-col gap-0.5">
            <span className="text-[11px] font-semibold text-text-muted uppercase">DAA_ENGINE</span>
            <span className="text-xs font-mono font-bold text-accent-green">LWMA-120 (75s)</span>
          </div>
        </div>
      </div>
    </div>
  );
};

export default UnifiedExplorerPanel;

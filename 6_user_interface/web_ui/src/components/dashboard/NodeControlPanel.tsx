/**
 * @file NodeControlPanel.tsx
 * @brief Panel Điều khiển Node Full Node — Shadowless Depth & HiDPI Hashrate Telemetry
 */

import React, { useState, useEffect, useRef, useCallback } from 'react';
import { Shield, Pickaxe, Cpu, Zap, TrendingUp, Trash2, X, Database } from 'lucide-react';
import { useLanguage } from '../../LanguageContext';
import api, { type NodeStatus, type MinerStatus } from '../../api';
import LedgerImportModal from './LedgerImportModal';

interface NodeControlPanelProps {
  status: NodeStatus | null;
  miner: MinerStatus | null;
  onToggleMiner: () => void;
  onNotify: (msg: string, type: 'info' | 'success' | 'error' | 'finality') => void;
  isStopping?: boolean;
}

const NodeControlPanel: React.FC<NodeControlPanelProps> = ({
  status,
  miner,
  onToggleMiner,
  onNotify,
  isStopping = false,
}) => {
  const [nodeMode, setNodeMode] = useState<string>('verify-only');
  const [cpuIntensity, setCpuIntensity] = useState<number>(50);
  const [showPurgeModal, setShowPurgeModal] = useState(false);
  const [showImportModal, setShowImportModal] = useState(false);
  const [purgeCode, setPurgeCode] = useState('');
  const [isPurging, setIsPurging] = useState(false);

  const { lang, t } = useLanguage();
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    if (status?.node_mode) {
      setNodeMode(status.node_mode);
    }
    if (status?.cpu_intensity) {
      setCpuIntensity(status.cpu_intensity);
    }
  }, [status?.node_mode, status?.cpu_intensity]);

  const handleIntensityChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setCpuIntensity(parseInt(e.target.value, 10));
  };

  const handleIntensityCommit = async () => {
    try {
      await api.setCpuIntensity(cpuIntensity);
      onNotify(`${t.node_intel}: ${cpuIntensity}%`, 'success');
    } catch (e) {
      onNotify(`${t.node_intel} Failed: ${e}`, 'error');
    }
  };

  // Vẽ biểu đồ Hashrate sắc nét hỗ trợ màn hình HiDPI / Retina
  const drawHashrateChart = useCallback(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const rect = canvas.getBoundingClientRect();
    const cssW = Math.max(rect.width || 600, 240);
    const cssH = 120;

    if (canvas.width !== Math.floor(cssW * dpr) || canvas.height !== Math.floor(cssH * dpr)) {
      canvas.width = Math.floor(cssW * dpr);
      canvas.height = Math.floor(cssH * dpr);
    }

    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, cssW, cssH);

    const history = status?.hashrate_history || [];

    if (history.length < 2) {
      ctx.strokeStyle = 'rgba(255, 255, 255, 0.08)';
      ctx.beginPath();
      ctx.moveTo(12, cssH - 16);
      ctx.lineTo(cssW - 12, cssH - 16);
      ctx.stroke();

      ctx.fillStyle = 'rgba(156, 163, 175, 0.7)';
      ctx.font = '12px Inter, system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(t.collecting_hashrate, cssW / 2, cssH / 2);
      return;
    }

    const maxRate = Math.max(...history, 1);
    const padding = 12;
    const chartH = cssH - padding * 2;
    const chartW = cssW - padding * 2;
    const stepX = chartW / (history.length - 1);

    // Đường lưới ngang
    ctx.strokeStyle = 'rgba(255, 255, 255, 0.05)';
    ctx.lineWidth = 1;
    for (let i = 1; i <= 3; i++) {
      const y = padding + (chartH / 4) * i;
      ctx.beginPath();
      ctx.moveTo(padding, y);
      ctx.lineTo(cssW - padding, y);
      ctx.stroke();
    }

    // Vùng đổ màu nhẹ
    const gradient = ctx.createLinearGradient(0, padding, 0, cssH - padding);
    gradient.addColorStop(0, 'rgba(31, 139, 255, 0.22)');
    gradient.addColorStop(1, 'rgba(31, 139, 255, 0)');

    ctx.beginPath();
    ctx.moveTo(padding, cssH - padding);
    history.forEach((rate, i) => {
      const x = padding + i * stepX;
      const y = padding + chartH - (rate / maxRate) * chartH;
      ctx.lineTo(x, y);
    });
    ctx.lineTo(padding + (history.length - 1) * stepX, cssH - padding);
    ctx.closePath();
    ctx.fillStyle = gradient;
    ctx.fill();

    // Đường biểu đồ chính
    ctx.beginPath();
    ctx.strokeStyle = '#1f8bff';
    ctx.lineWidth = 2;
    ctx.lineJoin = 'round';
    ctx.lineCap = 'round';
    history.forEach((rate, i) => {
      const x = padding + i * stepX;
      const y = padding + chartH - (rate / maxRate) * chartH;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    });
    ctx.stroke();

    // Điểm dữ liệu mới nhất
    const lastI = history.length - 1;
    const lx = padding + lastI * stepX;
    const ly = padding + chartH - (history[lastI] / maxRate) * chartH;
    ctx.beginPath();
    ctx.arc(lx, ly, 4, 0, Math.PI * 2);
    ctx.fillStyle = '#1f8bff';
    ctx.fill();
    ctx.strokeStyle = '#ffffff';
    ctx.lineWidth = 1.5;
    ctx.stroke();
  }, [status?.hashrate_history, t.collecting_hashrate]);

  useEffect(() => {
    drawHashrateChart();
    window.addEventListener('resize', drawHashrateChart);
    return () => window.removeEventListener('resize', drawHashrateChart);
  }, [drawHashrateChart]);

  const handlePurge = async () => {
    if (purgeCode !== '01900') {
      onNotify(t.purge_error_code.replace('{0}', '01900'), 'error');
      return;
    }

    setIsPurging(true);
    try {
      const response = await api.purgeData('01900');
      onNotify(lang === 'vi' ? response.message : t.purge_success, 'success');
      setShowPurgeModal(false);
      setPurgeCode('');
      setTimeout(() => {
        window.location.reload();
      }, 3000);
    } catch (e: any) {
      onNotify(`${lang === 'vi' ? 'Lỗi xóa dữ liệu' : 'Purge error'}: ${e.message}`, 'error');
      setIsPurging(false);
    }
  };

  const hashrate = status?.hashrate || miner?.hashrate || 0;
  const isMining = status?.is_mining ?? miner?.is_mining ?? false;
  const isVerifyOnly = nodeMode === 'verify-only';
  const currentHeight = status?.highest_height || 0;
  const powAlgoLabel = currentHeight >= 38500 ? 'YONA_HASH_V2' : 'BLAKE3_POW_V1.0';

  const formatHashrate = (h: number): string => {
    if (h >= 1e15) return `${(h / 1e15).toFixed(2)} PH/s`;
    if (h >= 1e12) return `${(h / 1e12).toFixed(2)} TH/s`;
    if (h >= 1e9) return `${(h / 1e9).toFixed(2)} GH/s`;
    if (h >= 1e6) return `${(h / 1e6).toFixed(2)} MH/s`;
    if (h >= 1e3) return `${(h / 1e3).toFixed(2)} KH/s`;
    return `${h.toFixed(0)} H/s`;
  };

  return (
    <div className="glass-card flex flex-col gap-5">
      {/* Header */}
      <div className="flex items-center justify-between gap-3 pb-4 border-b border-white/8">
        <div className="flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-accent-blue/15 border border-accent-blue/25 flex items-center justify-center text-accent-blue shrink-0">
            <Shield size={18} />
          </div>
          <div className="flex flex-col">
            <span className="text-sm font-extrabold uppercase tracking-wide text-white">
              {t.miner_title}
            </span>
            <span className="text-[11px] font-mono text-text-secondary">
              {powAlgoLabel}
            </span>
          </div>
        </div>

        <span
          className={`status-pill border ${
            isMining
              ? 'bg-accent-green/12 border-accent-green/30 text-accent-green'
              : 'bg-bg-tertiary border-white/10 text-text-secondary'
          }`}
        >
          <span className={`w-2 h-2 rounded-full ${isMining ? 'bg-accent-green' : 'bg-text-muted'}`} />
          {isMining ? t.miner_active : t.miner_paused}
        </span>
      </div>

      {/* Node Actions */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
        <div className="min-h-[56px] px-4 py-3 bg-bg-tertiary border border-white/8 rounded-xl flex items-center justify-between">
          <span className="text-xs font-bold uppercase text-text-secondary">{t.full_node}</span>
          <span className="w-2.5 h-2.5 rounded-full bg-accent-green" />
        </div>

        <button
          type="button"
          onClick={onToggleMiner}
          disabled={isStopping}
          className={`btn-pill w-full border ${
            isStopping
              ? 'bg-bg-tertiary border-white/10 text-text-muted cursor-wait'
              : isMining
              ? 'bg-accent-green/15 border-accent-green/40 text-accent-green hover:bg-accent-green/20'
              : 'bg-accent-blue border-accent-blue text-white hover:bg-blue-500'
          }`}
        >
          <Pickaxe size={15} className={isStopping ? 'animate-spin' : ''} />
          <span className="truncate">
            {isStopping
              ? lang === 'vi'
                ? 'Đang dừng...'
                : 'Stopping...'
              : `${t.start_pow} [${isMining ? t.toggle_on : t.toggle_off}]`}
          </span>
        </button>

        <button
          type="button"
          onClick={() => setShowImportModal(true)}
          className="btn-pill w-full bg-accent-blue/12 border border-accent-blue/35 text-accent-blue hover:bg-accent-blue/20 hover:text-white"
        >
          <Database size={15} />
          <span className="truncate">
            {lang === 'vi' ? 'Nhập Dữ Liệu Sổ Cái' : 'Import Ledger Data'}
          </span>
        </button>

        <button
          type="button"
          onClick={() => setShowPurgeModal(true)}
          className="btn-pill w-full bg-bg-tertiary border border-white/10 text-text-secondary hover:text-accent-red hover:border-accent-red/35 hover:bg-accent-red/10"
        >
          <Trash2 size={15} />
          <span className="truncate">{t.purge_data_btn}</span>
        </button>
      </div>

      {/* Mode Description */}
      <div
        className={`p-3.5 rounded-xl border flex items-start gap-3 ${
          isVerifyOnly
            ? 'bg-accent-blue/8 border-accent-blue/20'
            : 'bg-accent-amber/8 border-accent-amber/20'
        }`}
      >
        <Cpu size={16} className={`mt-0.5 shrink-0 ${isVerifyOnly ? 'text-accent-blue' : 'text-accent-amber'}`} />
        <div className="flex flex-col gap-0.5">
          <span className={`text-xs font-bold uppercase tracking-wide ${isVerifyOnly ? 'text-accent-blue' : 'text-accent-amber'}`}>
            {isVerifyOnly ? t.eco_mode : t.max_mining_mode}
          </span>
          <p className="text-xs text-text-secondary leading-relaxed">
            {isVerifyOnly ? t.eco_mode_desc : t.max_mining_desc.replace('{0}', String(cpuIntensity))}
          </p>
        </div>
      </div>

      {/* Core Intensity Slider */}
      {!isVerifyOnly && (
        <div className="p-4 rounded-xl border bg-bg-tertiary border-accent-amber/20 flex flex-col gap-2.5">
          <div className="flex justify-between items-center">
            <div className="flex items-center gap-2 text-accent-amber">
              <Zap size={15} />
              <span className="text-xs font-bold uppercase tracking-wider">{t.cpu_intensity}</span>
            </div>
            <span className="text-sm font-mono font-bold text-accent-amber tabular-nums">
              {cpuIntensity}%
            </span>
          </div>
          <input
            type="range"
            min="1"
            max="100"
            step="1"
            value={cpuIntensity}
            onChange={handleIntensityChange}
            onMouseUp={handleIntensityCommit}
            onTouchEnd={handleIntensityCommit}
            className="w-full accent-accent-amber h-2 bg-white/10 rounded-full cursor-pointer"
          />
          <div className="flex justify-between text-[11px] text-text-muted font-semibold uppercase">
            <span>{t.standby_label}</span>
            <span>{t.overdrive_label}</span>
          </div>
        </div>
      )}

      {/* Hashrate Realtime Chart */}
      <div className="flex flex-col gap-3">
        <div className="flex justify-between items-center">
          <div className="flex items-center gap-2">
            <TrendingUp size={15} className={isMining ? 'text-accent-amber' : 'text-text-muted'} />
            <span className="text-xs font-bold uppercase tracking-wider text-text-secondary">
              {hashrate > 0 ? t.hashrate : t.searching_network}
            </span>
          </div>
          <span
            className={`text-sm font-mono font-bold tabular-nums ${
              isMining ? 'text-accent-amber' : 'text-text-secondary'
            }`}
          >
            {formatHashrate(hashrate)}
          </span>
        </div>

        <div className="p-2 bg-bg-primary border border-white/8 rounded-xl overflow-hidden">
          <canvas ref={canvasRef} className="w-full h-[120px] block" />
        </div>

        {/* Hashrate Stats */}
        <div className="grid grid-cols-3 gap-3">
          <div className="p-3 bg-bg-tertiary border border-white/8 rounded-xl">
            <span className="text-[11px] font-semibold text-text-secondary uppercase block mb-1">
              {t.hashrate}
            </span>
            <span
              className={`text-xs font-mono font-bold tabular-nums ${
                isMining ? 'text-accent-amber' : 'text-text-muted'
              }`}
            >
              {formatHashrate(hashrate)}
            </span>
          </div>
          <div className="p-3 bg-bg-tertiary border border-white/8 rounded-xl">
            <span className="text-[11px] font-semibold text-text-secondary uppercase block mb-1">
              {t.miner_status}
            </span>
            <span
              className={`text-xs font-bold ${isMining ? 'text-accent-green' : 'text-text-muted'}`}
            >
              {isMining ? t.miner_active : t.miner_paused}
            </span>
          </div>
          <div className="p-3 bg-bg-tertiary border border-white/8 rounded-xl">
            <span className="text-[11px] font-semibold text-text-secondary uppercase block mb-1">
              {t.power_label}
            </span>
            <span className="text-xs font-mono font-bold text-white tabular-nums">
              {isMining ? `${cpuIntensity}%` : '--'}
            </span>
          </div>
        </div>
      </div>

      {/* APPROVAL GATE MODAL: PURGE DATA (01900) */}
      {showPurgeModal && (
        <div className="fixed inset-0 z-[3000] flex items-center justify-center bg-black/75 liquid-glass p-4">
          <div className="w-full max-w-md bg-bg-secondary p-6 flex flex-col gap-5 border border-accent-red/35 rounded-2xl">
            <div className="flex items-start justify-between">
              <div className="flex items-center gap-3">
                <div className="w-11 h-11 rounded-xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center text-accent-red">
                  <Trash2 size={20} />
                </div>
                <div>
                  <h3 className="text-base font-extrabold uppercase text-accent-red">
                    {t.purge_modal_title}
                  </h3>
                  <span className="text-[11px] font-mono text-text-secondary">
                    CODE_REQUIRED: 01900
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
              {t.purge_modal_desc.split('{0}')[0]}
              <span className="text-accent-red font-mono font-bold">01900</span>
              {t.purge_modal_desc.split('{0}')[1]}
            </p>

            <input
              type="text"
              placeholder={t.purge_input_placeholder.replace('{0}', '01900')}
              value={purgeCode}
              onChange={(e) => setPurgeCode(e.target.value)}
              className="w-full min-h-[46px] bg-bg-tertiary border border-white/12 rounded-xl px-4 py-2.5 text-center text-base font-mono font-bold tracking-[0.35em] text-accent-red focus:border-accent-red outline-none"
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
                {isPurging ? (lang === 'vi' ? 'Đang xóa...' : 'Purging...') : t.purge_confirm_btn}
              </button>
            </div>
          </div>
        </div>
      )}
      {/* MANUAL LEDGER IMPORT & HOT-RELOAD MODAL */}
      <LedgerImportModal
        isOpen={showImportModal}
        onClose={() => setShowImportModal(false)}
        onNotify={onNotify}
      />
    </div>
  );
};

export default NodeControlPanel;

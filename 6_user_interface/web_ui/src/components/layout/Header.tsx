import React, { useState, useEffect, useRef } from 'react';
import { useLanguage } from '../../LanguageContext';
import {
  User,
  Bell,
  Settings,
  Trash2,
  Database,
  Power,
  Menu,
  Eye,
  CheckCircle2,
  AlertTriangle,
  Info,
  X,
} from 'lucide-react';
import { motion, AnimatePresence } from 'framer-motion';
import api from '../../api';

export interface NotificationItem {
  id: string;
  msg: string;
  type: 'info' | 'success' | 'error' | 'finality';
  timestamp: number;
}

interface HeaderProps {
  title: string;
  height: number;
  syncState?: string;
  syncProgress?: number;
  peerCount?: number;
  address?: string;
  isOffline?: boolean;
  targetHeight?: number;
  syncExecuting?: boolean;
  syncDownloading?: number;
  comfortMode?: boolean;
  onToggleComfortMode?: () => void;
  onOpenMobileMenu?: () => void;
  notifications?: NotificationItem[];
  onClearNotifications?: () => void;
  onNotify?: (msg: string, type?: 'info' | 'success' | 'error' | 'finality') => void;
}

const Header: React.FC<HeaderProps> = ({
  title,
  height,
  syncState = 'SYNCED',
  syncProgress = 0,
  peerCount = 0,
  address = '',
  isOffline = false,
  targetHeight = 0,
  syncExecuting = false,
  syncDownloading = 0,
  comfortMode = false,
  onToggleComfortMode,
  onOpenMobileMenu,
  notifications = [],
  onClearNotifications,
  onNotify,
}) => {
  const { t, lang, setLang } = useLanguage();
  const [isSettingsOpen, setIsSettingsOpen] = useState(false);
  const [isBellOpen, setIsBellOpen] = useState(false);
  const [showPurgeModal, setShowPurgeModal] = useState(false);
  const [showShutdownModal, setShowShutdownModal] = useState(false);
  const [purgeCode, setPurgeCode] = useState('');
  const [isPurging, setIsPurging] = useState(false);
  const [isShuttingDown, setIsShuttingDown] = useState(false);
  const [logLang, setLogLang] = useState<string>('vnm');

  useEffect(() => {
    api.getLogLang().then((res) => {
      if (res?.lang) setLogLang(res.lang);
    }).catch(() => {});
  }, []);

  const handleChangeLogLang = async (nextLang: 'vnm' | 'eng' | 'dual') => {
    try {
      const res = await api.setLogLang(nextLang);
      setLogLang(res.lang || nextLang);
      notify(
        nextLang === 'eng'
          ? 'System log language switched to English'
          : nextLang === 'dual'
          ? 'System log switched to Dual (VI + EN)'
          : 'Đã chuyển ngôn ngữ log sang Tiếng Việt',
        'success'
      );
    } catch {
      // Bỏ qua nếu node ngoại tuyến
    }
  };

  const settingsRef = useRef<HTMLDivElement>(null);
  const bellRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      const target = event.target as Node;
      if (settingsRef.current && !settingsRef.current.contains(target)) {
        setIsSettingsOpen(false);
      }
      if (bellRef.current && !bellRef.current.contains(target)) {
        setIsBellOpen(false);
      }
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  const notify = (msg: string, type: 'info' | 'success' | 'error' | 'finality' = 'info') => {
    if (onNotify) {
      onNotify(msg, type);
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
      notify(t.purge_success || response.message || 'Đã gửi lệnh xóa dữ liệu.', 'success');
      setShowPurgeModal(false);
      setIsSettingsOpen(false);
      setPurgeCode('');
      setTimeout(() => {
        window.location.reload();
      }, 2500);
    } catch (e: any) {
      notify(`${lang === 'vi' ? 'Lỗi xóa dữ liệu' : 'Purge error'}: ${e.message}`, 'error');
      setIsPurging(false);
    }
  };

  const handleShutdownConfirm = async () => {
    setIsShuttingDown(true);
    try {
      const response = await api.shutdownNode();
      notify(
        response.message || (lang === 'vi' ? 'Node đang thực hiện tắt an toàn...' : 'Node is shutting down safely...'),
        'info'
      );
      setShowShutdownModal(false);
      setIsSettingsOpen(false);
    } catch (e: any) {
      notify(`${lang === 'vi' ? 'Lỗi khi tắt Node' : 'Shutdown error'}: ${e.message}`, 'error');
    } finally {
      setIsShuttingDown(false);
    }
  };

  const isSynced = syncState === 'STREAMING' || syncState === 'SYNCED';
  const clampedProgress = Math.max(0, Math.min(100, syncProgress));
  const consensusLabel =
    syncState === 'SYNCING'
      ? syncExecuting
        ? `${clampedProgress.toFixed(1)}%`
        : syncDownloading > 0
        ? `DL ${clampedProgress.toFixed(1)}%`
        : 'LOADING'
      : syncState === 'BOOTSTRAPPING'
      ? clampedProgress > 0
        ? `SNAP ${clampedProgress.toFixed(1)}%`
        : 'BOOTSTRAPPING'
      : syncState.toUpperCase();

  return (
    <header className="glass-header w-full gap-4 flex-wrap">
      {/* Left: Mobile menu button + Section Title + Live Telemetry */}
      <div className="flex items-center gap-4 min-w-0 flex-wrap">
        {onOpenMobileMenu && (
          <button
            type="button"
            onClick={onOpenMobileMenu}
            aria-label="Mở menu điều hướng"
            className="lg:hidden w-11 h-11 rounded-xl bg-bg-tertiary border border-white/10 flex items-center justify-center text-white hover:bg-white/10 cursor-pointer shrink-0"
          >
            <Menu size={20} />
          </button>
        )}

        <div className="flex flex-col min-w-0">
          <h1 className="text-sm sm:text-base font-extrabold uppercase tracking-wider text-white leading-tight truncate">
            {title}
          </h1>
          <div className="flex items-center gap-2 mt-0.5">
            <span className="text-[11px] font-mono font-semibold text-accent-blue">
              {height >= 38500 ? 'YONA_HASH' : 'BLAKE3_V1'}
            </span>
            <span className="text-white/25">•</span>
            <span className="text-[11px] font-mono text-text-secondary">
              SCL_CORE
            </span>
          </div>
        </div>

        {/* Telemetry Strip — Ẩn bớt viền thừa, dùng font-mono tabular-nums thẳng sắc nét */}
        <div className="hidden md:flex items-center gap-3 pl-4 border-l border-white/8">
          {/* Block Height */}
          <div className="px-3 py-1.5 rounded-xl bg-bg-tertiary border border-white/8 flex flex-col">
            <span className="text-[11px] text-text-secondary font-semibold leading-none">
              {t.header_height}
            </span>
            <span className="text-xs font-mono font-bold text-accent-amber tabular-nums mt-1">
              #{height.toLocaleString()}
              {targetHeight > height ? ` / ${targetHeight.toLocaleString()}` : ''}
            </span>
          </div>

          {/* Consensus / Sync Progress */}
          <div className="px-3 py-1.5 rounded-xl bg-bg-tertiary border border-white/8 flex flex-col min-w-[120px] relative overflow-hidden">
            <span className="text-[11px] text-text-secondary font-semibold leading-none">
              {t.header_consensus}
            </span>
            <div className="flex items-center gap-1.5 mt-1">
              <span
                className={`w-2 h-2 rounded-full shrink-0 ${
                  isSynced ? 'bg-accent-green' : 'bg-accent-blue'
                }`}
              />
              <span
                className={`text-xs font-mono font-bold tabular-nums ${
                  isSynced ? 'text-accent-green' : 'text-accent-blue'
                }`}
              >
                {consensusLabel}
              </span>
            </div>
            {(syncState === 'SYNCING' || (syncState === 'BOOTSTRAPPING' && clampedProgress > 0)) && (
              <div className="absolute bottom-0 left-0 right-0 h-[2px] bg-white/10">
                <div
                  className="h-full bg-accent-blue transition-all duration-500"
                  style={{ width: `${clampedProgress}%` }}
                />
              </div>
            )}
          </div>

          {/* Peers */}
          <div className="px-3 py-1.5 rounded-xl bg-bg-tertiary border border-white/8 flex flex-col">
            <span className="text-[11px] text-text-secondary font-semibold leading-none">
              {t.header_network}
            </span>
            <div className="flex items-center gap-1.5 mt-1">
              <span
                className={`w-2 h-2 rounded-full shrink-0 ${
                  peerCount > 0 ? 'bg-accent-green' : isOffline ? 'bg-accent-red' : 'bg-accent-amber'
                }`}
              />
              <span
                className={`text-xs font-mono font-bold tabular-nums ${
                  peerCount > 0 ? 'text-accent-green' : isOffline ? 'text-accent-red' : 'text-accent-amber'
                }`}
              >
                {peerCount} {t.header_peers}
              </span>
            </div>
          </div>

          {/* Node Status Pill */}
          <div
            className={`px-3 py-2 rounded-full border text-[11px] font-bold uppercase tracking-wider flex items-center gap-2 ${
              isOffline
                ? 'bg-accent-red/10 border-accent-red/30 text-accent-red'
                : 'bg-accent-blue/10 border-accent-blue/25 text-accent-blue'
            }`}
          >
            <span className={`w-2 h-2 rounded-full ${isOffline ? 'bg-accent-red' : 'bg-accent-blue'}`} />
            <span>{isOffline ? 'OFFLINE' : 'ACTIVE'}</span>
          </div>
        </div>
      </div>

      {/* Right: Language Switcher + Bell Notifications + Settings + Identity */}
      <div className="flex items-center gap-2.5 ml-auto">
        {/* Language Switcher */}
        <div
          className="flex bg-bg-tertiary border border-white/8 rounded-full p-1 gap-0.5 items-center"
          role="group"
          aria-label="Ngôn ngữ"
        >
          {(['vi', 'zh', 'en'] as const).map((code) => (
            <button
              key={code}
              type="button"
              onClick={() => {
                setLang(code);
                if (code === 'vi' || code === 'en') {
                  api.setLogLang(code).then((res) => {
                    if (res?.lang) setLogLang(res.lang);
                  }).catch(() => {});
                }
              }}
              className={`min-w-[38px] h-9 px-2.5 text-[11px] uppercase font-bold rounded-full transition-colors cursor-pointer ${
                lang === code
                  ? 'bg-accent-blue text-white'
                  : 'text-text-secondary hover:text-white'
              }`}
            >
              {code === 'vi' ? 'VN' : code.toUpperCase()}
            </button>
          ))}
        </div>

        {/* Notifications Bell (Đã kết nối với lịch sử thông báo thực tế) */}
        <div className="relative" ref={bellRef}>
          <button
            type="button"
            onClick={() => {
              setIsBellOpen((v) => !v);
              setIsSettingsOpen(false);
            }}
            aria-label="Thông báo hệ thống"
            className={`relative w-11 h-11 rounded-full border flex items-center justify-center transition-colors cursor-pointer ${
              isBellOpen
                ? 'bg-accent-blue/15 border-accent-blue/40 text-accent-blue'
                : 'bg-bg-tertiary border-white/8 text-text-secondary hover:text-white hover:border-white/15'
            }`}
          >
            <Bell size={18} />
            {notifications.length > 0 && (
              <span className="absolute -top-0.5 -right-0.5 min-w-[18px] h-[18px] px-1 rounded-full bg-accent-blue text-white text-[10px] font-bold flex items-center justify-center font-mono">
                {notifications.length > 9 ? '9+' : notifications.length}
              </span>
            )}
          </button>

          <AnimatePresence>
            {isBellOpen && (
              <motion.div
                initial={{ opacity: 0, y: -6 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.15 }}
                className="absolute top-[115%] right-0 z-[99] liquid-glass border border-white/14 rounded-2xl p-3 w-[320px] max-w-[90vw] flex flex-col gap-2"
              >
                <div className="flex items-center justify-between px-2 pb-2 border-b border-white/8">
                  <span className="text-xs font-bold uppercase tracking-wider text-white">
                    {lang === 'vi' ? 'Nhật ký thông báo' : 'Notifications'}
                  </span>
                  {notifications.length > 0 && onClearNotifications && (
                    <button
                      type="button"
                      onClick={onClearNotifications}
                      className="text-[11px] font-semibold text-text-secondary hover:text-white cursor-pointer"
                    >
                      {lang === 'vi' ? 'Xóa tất cả' : 'Clear all'}
                    </button>
                  )}
                </div>

                <div className="max-h-[280px] overflow-y-auto custom-scrollbar flex flex-col gap-1.5">
                  {notifications.length === 0 ? (
                    <div className="py-6 text-center text-xs text-text-muted">
                      {lang === 'vi' ? 'Chưa có thông báo mới.' : 'No notifications yet.'}
                    </div>
                  ) : (
                    notifications.map((item) => (
                      <div
                        key={item.id}
                        className="p-2.5 rounded-xl bg-bg-tertiary border border-white/8 flex items-start gap-2.5"
                      >
                        {item.type === 'error' ? (
                          <AlertTriangle size={15} className="text-accent-red shrink-0 mt-0.5" />
                        ) : item.type === 'success' || item.type === 'finality' ? (
                          <CheckCircle2 size={15} className="text-accent-green shrink-0 mt-0.5" />
                        ) : (
                          <Info size={15} className="text-accent-blue shrink-0 mt-0.5" />
                        )}
                        <div className="flex flex-col min-w-0 flex-1">
                          <p className="text-xs text-white/90 leading-snug break-words">{item.msg}</p>
                          <span className="text-[11px] font-mono text-text-muted mt-1">
                            {new Date(item.timestamp).toLocaleTimeString()}
                          </span>
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </motion.div>
            )}
          </AnimatePresence>
        </div>

        {/* Settings Menu */}
        <div className="relative" ref={settingsRef}>
          <button
            type="button"
            onClick={() => {
              setIsSettingsOpen((v) => !v);
              setIsBellOpen(false);
            }}
            aria-label="Cài đặt Node"
            className={`w-11 h-11 rounded-full border flex items-center justify-center transition-colors cursor-pointer ${
              isSettingsOpen
                ? 'bg-accent-blue/15 border-accent-blue/40 text-accent-blue'
                : 'bg-bg-tertiary border-white/8 text-text-secondary hover:text-white hover:border-white/15'
            }`}
          >
            <Settings size={18} />
          </button>

          <AnimatePresence>
            {isSettingsOpen && (
              <motion.div
                initial={{ opacity: 0, y: -6 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0, y: -6 }}
                transition={{ duration: 0.15 }}
                className="absolute top-[115%] right-0 z-[99] liquid-glass border border-white/14 rounded-2xl p-2 min-w-[230px] flex flex-col gap-1"
              >
                {/* Comfort Mode Toggle (Neurodiversity Friendly) */}
                {onToggleComfortMode && (
                  <button
                    type="button"
                    onClick={onToggleComfortMode}
                    className="w-full min-h-[44px] px-3 py-2 rounded-xl flex items-center justify-between gap-2 hover:bg-white/5 text-white/90 text-left transition-colors text-xs font-semibold cursor-pointer"
                  >
                    <span className="flex items-center gap-2.5">
                      <Eye size={15} className={comfortMode ? 'text-accent-green' : 'text-text-secondary'} />
                      <span>{lang === 'vi' ? 'Chế độ dịu mắt' : 'Comfort Mode'}</span>
                    </span>
                    <span
                      className={`px-2 py-0.5 rounded-full text-[10px] font-bold uppercase ${
                        comfortMode
                          ? 'bg-accent-green/20 text-accent-green'
                          : 'bg-white/10 text-text-secondary'
                      }`}
                    >
                      {comfortMode ? 'ON' : 'OFF'}
                    </span>
                  </button>
                )}

                <div className="px-3 py-2 flex flex-col gap-1.5">
                  <span className="text-[10px] font-bold uppercase tracking-wider text-text-secondary">
                    {lang === 'vi' ? 'Ngôn ngữ Log Hệ thống' : 'System Log Language'}
                  </span>
                  <div className="grid grid-cols-3 gap-1 bg-bg-tertiary p-1 rounded-lg border border-white/8">
                    {[
                      { id: 'vnm' as const, label: 'VN' },
                      { id: 'eng' as const, label: 'EN' },
                      { id: 'dual' as const, label: 'VN+EN' },
                    ].map((opt) => (
                      <button
                        key={opt.id}
                        type="button"
                        onClick={() => handleChangeLogLang(opt.id)}
                        className={`h-8 rounded-md text-[10px] font-bold transition-colors cursor-pointer ${
                          logLang === opt.id
                            ? 'bg-accent-blue text-white'
                            : 'text-text-secondary hover:text-white'
                        }`}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="h-[1px] bg-white/8 my-1" />

                <button
                  type="button"
                  onClick={() => {
                    setIsSettingsOpen(false);
                    setShowPurgeModal(true);
                  }}
                  className="w-full min-h-[44px] px-3 py-2 rounded-xl flex items-center gap-2.5 hover:bg-accent-red/10 text-text-secondary hover:text-accent-red text-left transition-colors text-xs font-semibold cursor-pointer"
                >
                  <Trash2 size={15} />
                  <span>{t.purge_data_btn || 'Xóa dữ liệu cục bộ'}</span>
                </button>

                <button
                  type="button"
                  onClick={() => {
                    setIsSettingsOpen(false);
                    setShowShutdownModal(true);
                  }}
                  className="w-full min-h-[44px] px-3 py-2 rounded-xl flex items-center gap-2.5 hover:bg-accent-red/10 text-text-secondary hover:text-accent-red text-left transition-colors text-xs font-semibold cursor-pointer"
                >
                  <Power size={15} />
                  <span>{lang === 'vi' ? 'Tắt Node an toàn' : 'Shutdown Node'}</span>
                </button>
              </motion.div>
            )}
          </AnimatePresence>
        </div>

        {/* Active Identity Chip */}
        <div className="hidden sm:flex items-center gap-3 px-3.5 py-1.5 bg-bg-tertiary rounded-full border border-white/10">
          <div className="w-8 h-8 rounded-full bg-accent-blue flex items-center justify-center text-white shrink-0">
            <User size={16} />
          </div>
          <div className="flex flex-col pr-1">
            <span className="text-xs font-bold text-white leading-tight">
              {t.header_commander}
            </span>
            <span className="text-[11px] font-mono text-text-secondary leading-tight">
              {address ? `${address.slice(0, 6)}...${address.slice(-4)}` : t.header_admin_lvl}
            </span>
          </div>
        </div>
      </div>

      {/* APPROVAL GATE MODAL: PURGE DATA (01900) */}
      {showPurgeModal && (
        <div className="fixed inset-0 z-[3000] flex items-center justify-center bg-black/75 liquid-glass p-4">
          <div className="w-full max-w-md bg-bg-secondary p-6 flex flex-col gap-5 border border-accent-red/35 rounded-2xl">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="w-11 h-11 rounded-xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center text-accent-red shrink-0">
                  <Database size={22} />
                </div>
                <div>
                  <h3 className="text-base font-extrabold uppercase text-accent-red">
                    {t.purge_modal_title}
                  </h3>
                  <span className="text-[11px] font-mono text-text-secondary">
                    APPROVAL_GATE • CODE 01900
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
                : 'Hành động này sẽ xóa toàn bộ dữ liệu sổ cái cục bộ. Vui lòng nhập mã xác nhận 01900 để tiếp tục.'}
            </p>

            <input
              type="text"
              placeholder={t.purge_input_placeholder ? t.purge_input_placeholder.replace('{0}', '01900') : 'Nhập mã 01900'}
              value={purgeCode}
              onChange={(e) => setPurgeCode(e.target.value)}
              className="w-full min-h-[46px] bg-bg-tertiary border border-white/12 rounded-xl px-4 py-2.5 text-center text-base font-mono font-bold tracking-[0.35em] text-accent-red focus:border-accent-red outline-none"
            />

            <div className="grid grid-cols-2 gap-3 pt-1">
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
                {isPurging
                  ? lang === 'vi'
                    ? 'Đang xóa...'
                    : 'Purging...'
                  : t.purge_confirm_btn || 'Xóa ngay'}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* APPROVAL GATE MODAL: SHUTDOWN NODE (Thay thế window.confirm) */}
      {showShutdownModal && (
        <div className="fixed inset-0 z-[3000] flex items-center justify-center bg-black/75 liquid-glass p-4">
          <div className="w-full max-w-md bg-bg-secondary p-6 flex flex-col gap-5 border border-accent-amber/35 rounded-2xl">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="w-11 h-11 rounded-xl bg-accent-amber/15 border border-accent-amber/30 flex items-center justify-center text-accent-amber shrink-0">
                  <Power size={22} />
                </div>
                <div>
                  <h3 className="text-base font-extrabold uppercase text-white">
                    {lang === 'vi' ? 'Xác nhận tắt Node' : 'Confirm Node Shutdown'}
                  </h3>
                  <span className="text-[11px] font-mono text-text-secondary">
                    GRACEFUL_SHUTDOWN
                  </span>
                </div>
              </div>
              <button
                type="button"
                onClick={() => setShowShutdownModal(false)}
                className="w-9 h-9 rounded-lg flex items-center justify-center text-text-secondary hover:text-white hover:bg-white/5 cursor-pointer"
              >
                <X size={18} />
              </button>
            </div>

            <p className="text-xs text-text-secondary leading-relaxed">
              {lang === 'vi'
                ? 'Bạn có chắc chắn muốn tắt Full Node và dừng toàn bộ tiến trình đồng bộ/khai thác? Dữ liệu RocksDB sẽ được đóng an toàn trước khi thoát.'
                : 'Are you sure you want to safely shutdown the Full Node and stop syncing/mining? RocksDB will be flushed cleanly before exiting.'}
            </p>

            <div className="grid grid-cols-2 gap-3 pt-1">
              <button
                type="button"
                onClick={() => setShowShutdownModal(false)}
                className="btn-pill bg-bg-tertiary border border-white/12 text-white hover:bg-white/10"
              >
                {lang === 'vi' ? 'Hủy bỏ' : 'Cancel'}
              </button>
              <button
                type="button"
                onClick={handleShutdownConfirm}
                disabled={isShuttingDown}
                className="btn-pill bg-accent-red text-white hover:bg-red-600 disabled:opacity-50"
              >
                {isShuttingDown
                  ? lang === 'vi'
                    ? 'Đang tắt...'
                    : 'Stopping...'
                  : lang === 'vi'
                  ? 'Tắt Node'
                  : 'Shutdown'}
              </button>
            </div>
          </div>
        </div>
      )}
    </header>
  );
};

export default Header;

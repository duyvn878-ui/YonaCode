/**
 * @file LedgerImportModal.tsx
 * @brief Hộp thoại Nhập Dữ Liệu Sổ Cái Thủ Công & Nạp Nóng Tự Động (Manual Ledger Import & Hot-Reload).
 * @date 2026-12-03
 * @details Cho phép người dùng chọn tệp nén (.zip) hoặc thư mục chứa dữ liệu RocksDB đã tải từ bên ngoài,
 * kiểm định cấu trúc trước khi nhập, hiển thị tiến trình phần trăm thực theo dung lượng đĩa và tự động
 * nạp nóng lõi Rust SCL không cần khởi động lại ứng dụng Node.
 */

import React, { useState, useEffect, useCallback } from 'react';
import {
  Database,
  FileArchive,
  FolderOpen,
  Search,
  CheckCircle2,
  AlertTriangle,
  RefreshCw,
  HardDrive,
  ShieldCheck,
  X,
  ArrowRight,
} from 'lucide-react';
import { useLanguage } from '../../LanguageContext';
import api, {
  type LedgerImportInspection,
  type LedgerImportStatus,
} from '../../api';

interface LedgerImportModalProps {
  isOpen: boolean;
  onClose: () => void;
  onNotify: (msg: string, type: 'info' | 'success' | 'error' | 'finality') => void;
  onImported?: (newHeight: number) => void;
}

const formatBytes = (bytes: number): string => {
  if (!bytes || bytes <= 0) return '0 B';
  if (bytes >= 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${bytes} B`;
};

const LedgerImportModal: React.FC<LedgerImportModalProps> = ({
  isOpen,
  onClose,
  onNotify,
  onImported,
}) => {
  const { lang } = useLanguage();
  const isVi = lang === 'vi';

  const [sourcePath, setSourcePath] = useState('');
  const [transferMode, setTransferMode] = useState<'copy' | 'move'>('copy');
  const [approved, setApproved] = useState(false);

  const [isBrowsing, setIsBrowsing] = useState(false);
  const [isInspecting, setIsInspecting] = useState(false);
  const [isStarting, setIsStarting] = useState(false);

  const [inspection, setInspection] = useState<LedgerImportInspection | null>(null);
  const [inspectError, setInspectError] = useState<string | null>(null);
  const [jobStatus, setJobStatus] = useState<LedgerImportStatus | null>(null);
  const [notifiedCompletion, setNotifiedCompletion] = useState(false);

  const fetchStatus = useCallback(async () => {
    try {
      const res = await api.getLedgerImportStatus();
      setJobStatus(res.status);
    } catch {
      // Giữ trạng thái hiện tại nếu lõi đang nạp nóng tạm thời
    }
  }, []);

  // Nạp trạng thái ban đầu khi mở hộp thoại
  useEffect(() => {
    if (!isOpen) return;
    setNotifiedCompletion(false);
    fetchStatus();
  }, [isOpen, fetchStatus]);

  // Theo dõi tiến trình phần trăm thực mỗi 400ms trong khi đang chạy
  useEffect(() => {
    if (!isOpen) return;
    if (!jobStatus?.running) return;

    const timer = window.setInterval(() => {
      fetchStatus();
    }, 400);
    return () => window.clearInterval(timer);
  }, [isOpen, jobStatus?.running, fetchStatus]);

  // Thông báo ngay khi tiến trình hoàn tất hoặc thất bại
  useEffect(() => {
    if (!isOpen || !jobStatus || notifiedCompletion) return;
    if (jobStatus.state === 'completed' && !jobStatus.running) {
      setNotifiedCompletion(true);
      onNotify(
        isVi
          ? `Nhập dữ liệu sổ cái & nạp nóng thành công! Đã cập nhật tới khối #${jobStatus.new_height.toLocaleString()}.`
          : `Ledger imported and hot-reloaded successfully! Updated to block #${jobStatus.new_height.toLocaleString()}.`,
        'success'
      );
      if (onImported) {
        onImported(jobStatus.new_height);
      }
    } else if (jobStatus.state === 'failed' && !jobStatus.running && jobStatus.error_message) {
      setNotifiedCompletion(true);
      onNotify(
        isVi
          ? `Nhập dữ liệu thất bại: ${jobStatus.error_message}`
          : `Ledger import failed: ${jobStatus.error_message}`,
        'error'
      );
    }
  }, [isOpen, jobStatus, notifiedCompletion, isVi, onNotify, onImported]);

  const handleInspect = async (pathToCheck?: string) => {
    const target = (pathToCheck ?? sourcePath).trim();
    if (!target) {
      setInspectError(
        isVi
          ? 'Vui lòng chọn tệp .zip, chọn thư mục hoặc dán đường dẫn dữ liệu.'
          : 'Please select a .zip archive, folder, or paste a local path.'
      );
      setInspection(null);
      return;
    }

    setIsInspecting(true);
    setInspectError(null);
    setInspection(null);
    setApproved(false);

    try {
      const res = await api.inspectLedgerSource(target);
      if (res.inspection) {
        setInspection(res.inspection);
        if (res.inspection.source_type === 'zip') {
          setTransferMode('copy');
        }
        if (!res.inspection.valid) {
          setInspectError(res.inspection.message);
        }
      }
    } catch (e: any) {
      setInspectError(e?.message || (isVi ? 'Không thể kiểm tra nguồn dữ liệu.' : 'Failed to inspect source.'));
    } finally {
      setIsInspecting(false);
    }
  };

  const handleBrowse = async (mode: 'file' | 'folder') => {
    setIsBrowsing(true);
    setInspectError(null);
    try {
      const res = await api.browseLedgerSource(mode);
      if (res.headless_fallback) {
        setInspectError(
          res.message ||
            (isVi
              ? 'Máy chủ không có giao diện chọn tệp. Vui lòng dán trực tiếp đường dẫn vào ô bên dưới.'
              : 'Headless environment detected. Please paste the path directly below.')
        );
        return;
      }
      if (!res.cancelled && res.path) {
        setSourcePath(res.path);
        await handleInspect(res.path);
      }
    } catch (e: any) {
      setInspectError(e?.message || (isVi ? 'Không thể mở hộp thoại chọn tệp.' : 'Failed to open file picker.'));
    } finally {
      setIsBrowsing(false);
    }
  };

  const handleStartImport = async () => {
    if (!inspection?.valid || !approved) return;
    setIsStarting(true);
    setNotifiedCompletion(false);
    try {
      const res = await api.startLedgerImport(
        inspection.source_path,
        inspection.source_type === 'directory' ? transferMode : 'copy'
      );
      if (res.status) {
        setJobStatus(res.status);
      } else {
        await fetchStatus();
      }
      onNotify(
        isVi
          ? 'Đã bắt đầu nhập dữ liệu sổ cái. Hệ thống sẽ tự động nạp nóng khi hoàn tất.'
          : 'Ledger import started. The node will hot-reload automatically when finished.',
        'info'
      );
    } catch (e: any) {
      onNotify(
        `${isVi ? 'Không thể khởi chạy nhập dữ liệu' : 'Failed to start import'}: ${e?.message || e}`,
        'error'
      );
    } finally {
      setIsStarting(false);
    }
  };

  if (!isOpen) return null;

  const isRunning = Boolean(jobStatus?.running);
  const isCompleted = jobStatus?.state === 'completed' && !isRunning;
  const isFailed = jobStatus?.state === 'failed' && !isRunning;

  const stageSteps = [
    { key: 'validating', label: isVi ? 'Kiểm định' : 'Validate', threshold: 2 },
    {
      key: 'extracting',
      label:
        inspection?.source_type === 'directory'
          ? transferMode === 'move'
            ? isVi
              ? 'Di chuyển'
              : 'Move'
            : isVi
            ? 'Sao chép'
            : 'Copy'
          : isVi
          ? 'Giải nén'
          : 'Extract',
      threshold: 5,
    },
    { key: 'stopping_core', label: isVi ? 'Tạm dừng SCL' : 'Pause Core', threshold: 84 },
    { key: 'swapping', label: isVi ? 'Sao lưu & Gắn DB' : 'Backup & Swap', threshold: 89 },
    { key: 'reloading', label: isVi ? 'Nạp nóng' : 'Hot-Reload', threshold: 94 },
  ];

  return (
    <div className="fixed inset-0 z-[3200] flex items-center justify-center bg-black/75 liquid-glass p-4">
      <div className="w-full max-w-2xl bg-bg-secondary border border-accent-blue/30 rounded-2xl p-6 flex flex-col gap-5 max-h-[92vh] overflow-y-auto">
        {/* Header */}
        <div className="flex items-start justify-between gap-4 pb-4 border-b border-white/8">
          <div className="flex items-center gap-3">
            <div className="w-11 h-11 rounded-xl bg-accent-blue/15 border border-accent-blue/30 flex items-center justify-center text-accent-blue shrink-0">
              <Database size={20} />
            </div>
            <div>
              <h3 className="text-base font-extrabold uppercase tracking-wide text-white">
                {isVi ? 'Nhập Dữ Liệu Sổ Cái Thủ Công' : 'Manual Ledger Data Import'}
              </h3>
              <p className="text-xs text-text-secondary mt-0.5">
                {isVi
                  ? 'Tự động trích xuất, gắn vào thư mục cài đặt, sao lưu DB cũ và nạp nóng lõi Rust SCL.'
                  : 'Automatically extracts, installs into node storage, backs up existing DB, and hot-reloads Rust SCL.'}
              </p>
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            disabled={isRunning}
            className={`w-10 h-10 rounded-xl flex items-center justify-center transition-colors ${
              isRunning
                ? 'text-white/20 cursor-not-allowed'
                : 'text-text-secondary hover:text-white hover:bg-white/8 cursor-pointer'
            }`}
            title={isRunning ? (isVi ? 'Đang xử lý, vui lòng đợi hoàn tất' : 'Import in progress') : (isVi ? 'Đóng' : 'Close')}
          >
            <X size={18} />
          </button>
        </div>

        {/* Thư mục đích cài đặt của hệ thống */}
        <div className="p-3.5 rounded-xl bg-bg-tertiary border border-white/8 flex items-start gap-3">
          <HardDrive size={16} className="text-accent-blue mt-0.5 shrink-0" />
          <div className="min-w-0 flex-1">
            <div className="text-[11px] font-bold uppercase tracking-wider text-text-secondary">
              {isVi ? 'Thư mục lưu sổ cái đích của Node (Tự động gắn vào đây)' : 'Node Target Ledger Directory'}
            </div>
            <div className="text-xs font-mono text-white break-all mt-1">
              {jobStatus?.target_dir || (isVi ? 'Đang lấy đường dẫn...' : 'Loading path...')}
            </div>
          </div>
        </div>

        {/* Nếu đang chạy hoặc vừa hoàn tất: hiển thị Progress Bar phần trăm thực */}
        {(isRunning || isCompleted || isFailed) && jobStatus && (
          <div
            className={`p-4 rounded-xl border flex flex-col gap-3 ${
              isCompleted
                ? 'bg-accent-green/10 border-accent-green/30'
                : isFailed
                ? 'bg-accent-red/10 border-accent-red/30'
                : 'bg-accent-blue/10 border-accent-blue/25'
            }`}
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-xs font-bold text-white">
                {isRunning && <RefreshCw size={15} className="animate-spin text-accent-blue shrink-0" />}
                {isCompleted && <CheckCircle2 size={16} className="text-accent-green shrink-0" />}
                {isFailed && <AlertTriangle size={16} className="text-accent-red shrink-0" />}
                <span>{jobStatus.stage_label}</span>
              </div>
              <span className="text-sm font-mono font-extrabold text-white tabular-nums">
                {jobStatus.percent}%
              </span>
            </div>

            {/* Thanh tiến trình phần trăm thực */}
            <div className="w-full h-3 rounded-full bg-bg-primary border border-white/10 overflow-hidden">
              <div
                className={`h-full rounded-full transition-all duration-300 ${
                  isCompleted ? 'bg-accent-green' : isFailed ? 'bg-accent-red' : 'bg-accent-blue'
                }`}
                style={{ width: `${Math.min(100, Math.max(0, jobStatus.percent))}%` }}
              />
            </div>

            {/* Các bước thực thi */}
            <div className="grid grid-cols-5 gap-1.5 pt-1">
              {stageSteps.map((step) => {
                const done = jobStatus.percent >= step.threshold || isCompleted;
                return (
                  <div
                    key={step.key}
                    className={`text-[10px] font-bold text-center py-1 px-1.5 rounded-lg border truncate ${
                      done
                        ? 'bg-accent-blue/20 border-accent-blue/35 text-white'
                        : 'bg-bg-primary/60 border-white/8 text-text-muted'
                    }`}
                  >
                    {step.label}
                  </div>
                );
              })}
            </div>

            {/* Thông số byte & tệp thực tế */}
            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono text-text-secondary">
              <span>
                {formatBytes(jobStatus.bytes_processed)} / {formatBytes(jobStatus.bytes_total)} (
                {jobStatus.files_processed}/{jobStatus.files_total} {isVi ? 'tệp' : 'files'})
              </span>
              {jobStatus.current_file && (
                <span className="truncate max-w-[260px] text-white/80">{jobStatus.current_file}</span>
              )}
            </div>

            {/* Tóm tắt kết quả sau khi nạp nóng thành công */}
            {isCompleted && (
              <div className="mt-1 p-3 rounded-xl bg-bg-primary/80 border border-accent-green/25 flex flex-col gap-1.5 text-xs">
                <div className="flex items-center gap-2 font-mono font-bold text-accent-green">
                  <span>#{jobStatus.previous_height.toLocaleString()}</span>
                  <ArrowRight size={14} />
                  <span>#{jobStatus.new_height.toLocaleString()}</span>
                  <span className="text-text-secondary font-sans font-normal">
                    ({isVi ? 'Node đã tự nạp nóng & đang đồng bộ các khối mới nhất' : 'Hot-reloaded & syncing latest blocks'})
                  </span>
                </div>
                {jobStatus.backup_path && (
                  <div className="text-[11px] text-text-secondary break-all">
                    <span className="font-bold text-white/80">
                      {isVi ? 'Bản sao lưu DB cũ an toàn: ' : 'Safe backup of previous DB: '}
                    </span>
                    <span className="font-mono">{jobStatus.backup_path}</span>
                  </div>
                )}
              </div>
            )}

            {/* Chi tiết lỗi (nếu có) */}
            {isFailed && jobStatus.error_message && (
              <div className="text-xs text-accent-red bg-bg-primary/70 border border-accent-red/25 rounded-xl p-3">
                {jobStatus.error_message}
              </div>
            )}
          </div>
        )}

        {/* Khối chọn nguồn dữ liệu (ẩn tương tác khi đang chạy) */}
        {!isRunning && (
          <div className="flex flex-col gap-4">
            {/* 2 nút mở Explorer / Picker hệ điều hành */}
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => handleBrowse('file')}
                disabled={isBrowsing || isInspecting}
                className="btn-pill bg-accent-blue/15 border border-accent-blue/35 text-accent-blue hover:bg-accent-blue/25 w-full"
              >
                <FileArchive size={16} />
                <span>
                  {isBrowsing
                    ? isVi
                      ? 'Đang mở hộp thoại...'
                      : 'Opening dialog...'
                    : isVi
                    ? 'Chọn Tệp Nén (.zip)'
                    : 'Choose .zip Archive'}
                </span>
              </button>

              <button
                type="button"
                onClick={() => handleBrowse('folder')}
                disabled={isBrowsing || isInspecting}
                className="btn-pill bg-bg-tertiary border border-white/12 text-white hover:bg-white/10 w-full"
              >
                <FolderOpen size={16} />
                <span>{isVi ? 'Chọn Thư Mục Dữ Liệu' : 'Choose Data Folder'}</span>
              </button>
            </div>

            {/* Ô nhập / dán đường dẫn trực tiếp + nút Kiểm tra */}
            <div className="flex flex-col gap-1.5">
              <label className="text-[11px] font-bold uppercase tracking-wider text-text-secondary">
                {isVi
                  ? 'Đường dẫn tệp .zip (VD: YonaCode_Ledger_Data.zip) hoặc thư mục chứa scl/'
                  : 'Path to .zip archive (e.g. YonaCode_Ledger_Data.zip) or scl/ folder'}
              </label>
              <div className="flex gap-2">
                <input
                  type="text"
                  value={sourcePath}
                  onChange={(e) => {
                    setSourcePath(e.target.value);
                    setInspection(null);
                    setInspectError(null);
                    setApproved(false);
                  }}
                  placeholder={
                    isVi
                      ? 'D:\\Downloads\\YonaCode_Ledger_Data.zip hoặc D:\\Downloads\\node\\scl'
                      : 'C:\\Downloads\\YonaCode_Ledger_Data.zip or folder path'
                  }
                  className="flex-1 min-h-[44px] bg-bg-tertiary border border-white/12 rounded-xl px-3.5 py-2 text-xs font-mono text-white placeholder:text-text-muted focus:border-accent-blue outline-none"
                />
                <button
                  type="button"
                  onClick={() => handleInspect()}
                  disabled={isInspecting || !sourcePath.trim()}
                  className="btn-pill bg-bg-tertiary border border-white/12 text-white hover:border-accent-blue/40 hover:text-accent-blue px-4 shrink-0"
                >
                  <Search size={15} className={isInspecting ? 'animate-spin' : ''} />
                  <span>{isVi ? 'Kiểm tra' : 'Inspect'}</span>
                </button>
              </div>
            </div>

            {/* Lỗi kiểm định nguồn */}
            {inspectError && (
              <div className="p-3.5 rounded-xl bg-accent-red/10 border border-accent-red/30 flex items-start gap-2.5 text-xs text-accent-red">
                <AlertTriangle size={16} className="shrink-0 mt-0.5" />
                <span>{inspectError}</span>
              </div>
            )}

            {/* Kết quả kiểm định hợp lệ */}
            {inspection?.valid && (
              <div className="p-4 rounded-xl bg-accent-green/8 border border-accent-green/30 flex flex-col gap-3">
                <div className="flex items-center gap-2 text-xs font-bold text-accent-green">
                  <CheckCircle2 size={16} />
                  <span>{inspection.message}</span>
                </div>

                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11px]">
                  <div className="p-2.5 rounded-lg bg-bg-primary/70 border border-white/8">
                    <div className="text-text-muted uppercase text-[10px]">
                      {isVi ? 'Định dạng' : 'Format'}
                    </div>
                    <div className="font-mono font-bold text-white mt-0.5 uppercase">
                      {inspection.source_type}
                    </div>
                  </div>
                  <div className="p-2.5 rounded-lg bg-bg-primary/70 border border-white/8">
                    <div className="text-text-muted uppercase text-[10px]">
                      {isVi ? 'Vị trí bên trong' : 'Detected Root'}
                    </div>
                    <div className="font-mono font-bold text-white mt-0.5 truncate">
                      {inspection.detected_prefix || '/'}
                    </div>
                  </div>
                  <div className="p-2.5 rounded-lg bg-bg-primary/70 border border-white/8">
                    <div className="text-text-muted uppercase text-[10px]">
                      {isVi ? 'Số tệp RocksDB' : 'RocksDB Files'}
                    </div>
                    <div className="font-mono font-bold text-white mt-0.5">
                      {inspection.file_count} ({inspection.sst_count} SST)
                    </div>
                  </div>
                  <div className="p-2.5 rounded-lg bg-bg-primary/70 border border-white/8">
                    <div className="text-text-muted uppercase text-[10px]">
                      {isVi ? 'Dung lượng' : 'Size'}
                    </div>
                    <div className="font-mono font-bold text-white mt-0.5">
                      {formatBytes(inspection.total_bytes)}
                    </div>
                  </div>
                </div>

                {/* Chế độ Sao chép / Di chuyển (chỉ hiện khi chọn thư mục) */}
                {inspection.source_type === 'directory' && (
                  <div className="flex flex-col gap-2 pt-1">
                    <span className="text-[11px] font-bold uppercase tracking-wider text-text-secondary">
                      {isVi ? 'Phương thức chuyển dữ liệu' : 'Transfer Mode'}
                    </span>
                    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                      <button
                        type="button"
                        onClick={() => setTransferMode('copy')}
                        className={`min-h-[44px] px-3 py-2 rounded-xl border text-left text-xs transition-colors cursor-pointer ${
                          transferMode === 'copy'
                            ? 'bg-accent-blue/15 border-accent-blue text-white'
                            : 'bg-bg-tertiary border-white/10 text-text-secondary hover:text-white'
                        }`}
                      >
                        <div className="font-bold">
                          {isVi ? 'Sao chép (Khuyến nghị)' : 'Copy (Recommended)'}
                        </div>
                        <div className="text-[11px] text-text-muted">
                          {isVi ? 'Giữ nguyên thư mục gốc bạn vừa tải về' : 'Keeps your original downloaded folder intact'}
                        </div>
                      </button>

                      <button
                        type="button"
                        onClick={() => setTransferMode('move')}
                        className={`min-h-[44px] px-3 py-2 rounded-xl border text-left text-xs transition-colors cursor-pointer ${
                          transferMode === 'move'
                            ? 'bg-accent-amber/15 border-accent-amber text-white'
                            : 'bg-bg-tertiary border-white/10 text-text-secondary hover:text-white'
                        }`}
                      >
                        <div className="font-bold">
                          {isVi
                            ? `Di chuyển ${inspection.same_volume ? '(Tức thì)' : ''}`
                            : `Move ${inspection.same_volume ? '(Instant)' : ''}`}
                        </div>
                        <div className="text-[11px] text-text-muted">
                          {isVi
                            ? 'Chuyển thẳng thư mục vào nơi cài đặt (tiết kiệm dung lượng đĩa)'
                            : 'Moves folder directly into install path (saves disk space)'}
                        </div>
                      </button>
                    </div>
                  </div>
                )}

                {/* Approval Gate: Xác nhận an toàn trước khi hoán đổi DB */}
                <label className="mt-1 p-3 rounded-xl bg-bg-primary/80 border border-white/10 flex items-start gap-3 cursor-pointer select-none">
                  <input
                    type="checkbox"
                    checked={approved}
                    onChange={(e) => setApproved(e.target.checked)}
                    className="mt-0.5 w-4 h-4 accent-accent-blue cursor-pointer shrink-0"
                  />
                  <span className="text-xs text-text-secondary leading-relaxed">
                    <ShieldCheck size={14} className="inline mr-1 text-accent-green -mt-0.5" />
                    {isVi
                      ? 'Tôi xác nhận nạp dữ liệu sổ cái này. Hệ thống sẽ giữ nguyên toàn bộ ví của tôi, tự động sao lưu sổ cái cũ sang thư mục scl_backup_*, gắn dữ liệu mới và tự nạp nóng lõi Rust SCL (tự hoàn tác nếu dữ liệu mới lỗi).'
                      : 'I confirm importing this ledger data. My wallets remain untouched, the current ledger will be safely backed up to scl_backup_*, and Rust SCL will hot-reload automatically (with auto-rollback on error).'}
                  </span>
                </label>
              </div>
            )}
          </div>
        )}

        {/* Footer Actions */}
        <div className="flex items-center justify-end gap-3 pt-2 border-t border-white/8">
          <button
            type="button"
            onClick={onClose}
            disabled={isRunning}
            className={`btn-pill px-5 border ${
              isRunning
                ? 'bg-white/5 border-white/8 text-white/25 cursor-not-allowed'
                : 'bg-bg-tertiary border-white/12 text-white hover:bg-white/10'
            }`}
          >
            {isCompleted ? (isVi ? 'Hoàn tất & Đóng' : 'Done & Close') : isVi ? 'Đóng' : 'Close'}
          </button>

          {!isRunning && (
            <button
              type="button"
              onClick={handleStartImport}
              disabled={!inspection?.valid || !approved || isStarting}
              className={`btn-pill px-6 ${
                !inspection?.valid || !approved || isStarting
                  ? 'bg-white/5 text-white/25 border border-white/8 cursor-not-allowed'
                  : 'bg-accent-blue text-white hover:bg-blue-500'
              }`}
            >
              <Database size={15} className={isStarting ? 'animate-spin' : ''} />
              <span>
                {isStarting
                  ? isVi
                    ? 'Đang khởi chạy...'
                    : 'Starting...'
                  : isVi
                  ? 'Nhập Dữ Liệu & Nạp Nóng'
                  : 'Import & Hot-Reload'}
              </span>
            </button>
          )}
        </div>
      </div>
    </div>
  );
};

export default LedgerImportModal;

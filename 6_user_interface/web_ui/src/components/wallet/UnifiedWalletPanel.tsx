/**
 * @file UnifiedWalletPanel.tsx
 * @brief Panel Ví Full Node — Shadowless Depth, Approval Gate Xóa Ví & Typography rõ nét
 */

import { useState, useEffect, useMemo } from 'react';
import {
  RefreshCw,
  Send,
  ArrowDownLeft,
  Activity,
  TrendingUp,
  TrendingDown,
  Copy,
  Check,
  Trash2,
  X,
  Shield,
} from 'lucide-react';
import { motion, AnimatePresence } from 'framer-motion';
import type { Transaction, BalanceInfo, WalletKeyType, LocalWalletInfo } from '../../api';
import api from '../../api';
import { useLanguage } from '../../LanguageContext';
import { formatBtcZ, formatVnt } from '../../utils';
import TransactionTracker from './TransactionTracker';
import BalanceHistoryChart from './BalanceHistoryChart';
import BalanceIntel from './BalanceIntel';

const StatDashboardCard = ({
  title,
  value,
  type,
}: {
  title: string;
  value: number;
  type: 'in' | 'out';
}) => {
  return (
    <div
      className={`p-5 rounded-2xl border mb-5 flex items-center gap-4 ${
        type === 'in'
          ? 'bg-accent-green/8 border-accent-green/25'
          : 'bg-accent-amber/8 border-accent-amber/25'
      }`}
    >
      <div
        className={`w-12 h-12 rounded-xl flex items-center justify-center border shrink-0 ${
          type === 'in'
            ? 'bg-accent-green/15 border-accent-green/30 text-accent-green'
            : 'bg-accent-amber/15 border-accent-amber/30 text-accent-amber'
        }`}
      >
        {type === 'in' ? <TrendingUp size={22} /> : <TrendingDown size={22} />}
      </div>
      <div className="flex flex-col min-w-0">
        <span className="text-xs font-bold uppercase tracking-wider text-text-secondary">
          {title}
        </span>
        <div className="flex items-baseline gap-2 mt-0.5">
          <span className="text-2xl font-mono font-bold text-white tabular-nums truncate">
            {formatBtcZ(value)}
          </span>
          <span
            className={`text-xs font-bold uppercase ${
              type === 'in' ? 'text-accent-green' : 'text-accent-amber'
            }`}
          >
            GO
          </span>
        </div>
      </div>
    </div>
  );
};

interface UnifiedWalletPanelProps {
  balance: number;
  address: string;
  handleSend: () => void;
  onRestoreClick: () => void;
  onCreateClick: () => void;
  onTransactionClick: (tx: Transaction) => void;
  onReceiveClick: () => void;
  onWalletDelete: (address: string) => void;
  pendingTxCount?: number;
  txRefreshCounter?: number;
  keyType?: WalletKeyType;
  wallets?: LocalWalletInfo[];
  onSelectWallet?: (address: string, keyType: WalletKeyType) => void;
}

const UnifiedWalletPanel: React.FC<UnifiedWalletPanelProps> = ({
  balance,
  address,
  handleSend,
  onRestoreClick,
  onCreateClick,
  onTransactionClick,
  onReceiveClick,
  onWalletDelete,
  pendingTxCount = 0,
  txRefreshCounter = 0,
  keyType = 'ed25519',
  wallets = [],
  onSelectWallet,
}) => {
  const [balanceInfo, setBalanceInfo] = useState<BalanceInfo | null>(null);
  const [activeSubTab, setActiveSubTab] = useState<'history' | 'received' | 'sent' | 'analysis'>('history');
  const [searchTerm, setSearchTerm] = useState('');
  const [localTransactions, setLocalTransactions] = useState<Transaction[]>([]);
  const [isLoadingHistory, setIsLoadingHistory] = useState(false);
  const [showDeleteModal, setShowDeleteModal] = useState(false);
  const { t, lang } = useLanguage();
  const [copied, setCopied] = useState(false);

  const normalize = (addr: string) => {
    if (!addr || addr.trim() === '') return '';
    return addr.toLowerCase().trim().replace(/^0x/, '');
  };

  const handleCopyAddress = () => {
    if (!address) return;
    navigator.clipboard.writeText(`0x${normalize(address)}`);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const confirmDeleteWallet = () => {
    if (!address) return;
    setShowDeleteModal(false);
    onWalletDelete(address);
  };

  useEffect(() => {
    if (!address) return;
    setIsLoadingHistory(true);

    let direction = '';
    if (activeSubTab === 'received') direction = 'in';
    if (activeSubTab === 'sent') direction = 'out';

    const unwatch = api.watchWallet(address, direction, searchTerm, (res: any) => {
      try {
        let apiHistory = res.history || [];

        try {
          const rawBills = localStorage.getItem('vanguard_local_bills');
          if (rawBills) {
            const localBills = JSON.parse(rawBills) as Transaction[];
            const apiTxIds = new Set(
              apiHistory.map((tx: any) => (tx.id || '').toLowerCase().replace(/^0x/, '').trim())
            );
            const remainingBills = localBills.filter(
              (bill) => !apiTxIds.has((bill.id || '').toLowerCase().replace(/^0x/, '').trim())
            );

            const nowSec = Math.floor(Date.now() / 1000);
            const updatedBills = remainingBills
              .filter((bill) => {
                const billTime = Number(bill.timestamp) || 0;
                const sc = Number(bill.status_code) || 0;
                const isRejectedLocal = sc >= 2 && sc !== 99;
                return !(isRejectedLocal && billTime > 0 && nowSec - billTime > 600);
              })
              .map((bill) => {
                const billTime = Number(bill.timestamp) || 0;
                const sc = Number(bill.status_code) || 0;
                if ((sc === 0 || sc === 99) && nowSec - billTime > 60) {
                  return {
                    ...bill,
                    status_code: 9,
                    status:
                      lang === 'en'
                        ? 'Rejected (Not found in Mempool)'
                        : lang === 'zh'
                        ? '已拒绝（节点内存池未收录）'
                        : 'Bị từ chối (Không có trong Mempool của Node)',
                    error_message:
                      lang === 'en'
                        ? 'Transaction was not accepted into the Node Mempool within 60s.'
                        : lang === 'zh'
                        ? '交易在 60 秒内未被节点内存池接收，已被拒绝。'
                        : 'Giao dịch không tồn tại trên Mempool của Node và đã bị từ chối.',
                  };
                }
                return bill;
              });

            localStorage.setItem('vanguard_local_bills', JSON.stringify(updatedBills));

            const currentAddrNorm = normalize(address);
            const relevantBills = updatedBills.filter((bill) => {
              const isSent = normalize(bill.sender) === currentAddrNorm;
              const isReceived = normalize(bill.receiver) === currentAddrNorm;
              if (!isSent && !isReceived) return false;
              if (direction === 'in') return isReceived;
              if (direction === 'out') return isSent;
              return true;
            });

            apiHistory = [...relevantBills, ...apiHistory];
          }
        } catch (e) {
          console.error('Error processing local bills:', e);
        }

        apiHistory.sort((a: any, b: any) => (Number(b.timestamp) || 0) - (Number(a.timestamp) || 0));
        setLocalTransactions(apiHistory);
      } catch (e) {
        console.error('Failed to process history update:', e);
      } finally {
        setIsLoadingHistory(false);
      }
    });

    return () => unwatch();
  }, [address, activeSubTab, searchTerm, balance, pendingTxCount, txRefreshCounter]);

  useEffect(() => {
    if (address) {
      api.getBalanceInfo(address).then(setBalanceInfo).catch(console.error);
    }
  }, [address, balance]);

  const activeAddr = useMemo(() => normalize(address), [address]);

  const isSameAddress = (a: string, b: string) => {
    const normA = normalize(a);
    const normB = normalize(b);
    if (!normA || !normB) return false;
    return normA === normB;
  };

  const stats = useMemo(() => {
    const txList = Array.isArray(localTransactions) ? localTransactions : [];
    let tin = 0;
    let tout = 0;
    txList.forEach((tx) => {
      const amount = Number(tx.amount) || 0;
      if (isSameAddress(tx.receiver, activeAddr)) tin += amount;
      if (isSameAddress(tx.sender, activeAddr)) tout += amount;
    });
    return { totalIn: tin, totalOut: tout };
  }, [localTransactions, activeAddr]);

  return (
    <div className="glass-card flex flex-col gap-5 min-h-[400px]">
      {/* Balance Header */}
      <div className="flex flex-col gap-4 pb-5 border-b border-white/8">
        <div className="flex flex-wrap justify-between items-start gap-4">
          <div className="flex flex-col gap-1">
            <span className="tactical-label">{t.vault_balance}</span>
            <div className="flex items-baseline gap-2.5 mt-1">
              <h2 className="text-3xl sm:text-4xl font-mono font-bold text-white tracking-tight tabular-nums">
                {formatBtcZ(balance)}
              </h2>
              <span className="text-sm font-bold text-accent-blue uppercase">GO</span>
            </div>
            <div className="inline-flex items-center gap-2 mt-1.5 bg-bg-tertiary px-3 py-1 rounded-full border border-white/8 w-fit">
              <span className="text-xs font-mono font-semibold text-white/90 tabular-nums">
                ≈ {formatVnt(balance)}
              </span>
              <span className="text-[11px] font-bold uppercase text-text-secondary">VNT</span>
            </div>
          </div>

          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={onCreateClick}
              className="min-h-[40px] px-4 py-2 bg-accent-blue/12 border border-accent-blue/30 rounded-full text-xs font-bold text-accent-blue hover:bg-accent-blue/20 transition-colors cursor-pointer"
            >
              + {t.create_wallet_btn}
            </button>
            <button
              type="button"
              onClick={onRestoreClick}
              className="min-h-[40px] px-4 py-2 bg-accent-amber/12 border border-accent-amber/30 rounded-full text-xs font-bold text-accent-amber hover:bg-accent-amber/20 transition-colors cursor-pointer"
            >
              {t.restore_wallet_btn}
            </button>
            {address && (
              <button
                type="button"
                onClick={() => setShowDeleteModal(true)}
                className="min-h-[40px] px-4 py-2 bg-accent-red/10 border border-accent-red/25 rounded-full text-xs font-bold text-accent-red hover:bg-accent-red/20 transition-colors cursor-pointer"
              >
                {t.delete_wallet_btn}
              </button>
            )}
          </div>
        </div>

        {/* Entity Address Bar */}
        <div className="p-4 bg-bg-tertiary border border-white/8 rounded-xl flex flex-col gap-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <span className="text-[11px] font-bold text-text-secondary uppercase tracking-wider">
                {t.entity_address}
              </span>
              {address && (
                keyType === 'mldsa65' ? (
                  <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[10px] font-mono font-bold bg-accent-green/15 border border-accent-green/35 text-accent-green">
                    <Shield size={11} />
                    QUANTUM · ML-DSA-65 (V2)
                  </span>
                ) : (
                  <span className="inline-flex items-center px-2.5 py-0.5 rounded-full text-[10px] font-mono font-bold bg-accent-blue/12 border border-accent-blue/25 text-accent-blue">
                    STANDARD · ED25519 (V1)
                  </span>
                )
              )}
            </div>
            {activeAddr && (
              <span className="text-[11px] font-mono text-text-muted">
                LEN: {activeAddr.length} HEX
              </span>
            )}
          </div>
          {address && keyType === 'mldsa65' && (
            <p className="text-[11px] text-accent-green/90 leading-snug">
              {lang === 'vi'
                ? 'Kho lưu trữ kháng lượng tử NIST FIPS 204 — nhận coin & phần thưởng đào ngay; tính năng chi tiêu (phí x3: 750/1500/3000 VNT) sẽ kích hoạt khi sẵn sàng cho việc fork mạng lưới để tích hợp lượng tử.'
                : lang === 'zh'
                ? 'NIST FIPS 204 抗量子金库 — 现可立即接收资金与挖矿奖励；支出交易（3倍费率：750/1500/3000 VNT）将在网络准备好进行抗量子分叉升级时激活。'
                : 'NIST FIPS 204 Quantum-Safe Vault — receives funds & mining rewards now; spending (3x fee: 750/1500/3000 VNT) will activate when the network is ready to fork for post-quantum integration.'}
            </p>
          )}
          <div className="flex items-center justify-between gap-3 bg-bg-primary px-3.5 py-2.5 rounded-lg border border-white/8">
            <span className="text-xs sm:text-sm font-mono font-semibold text-white truncate">
              {address ? `0x${normalize(address)}` : t.not_activated}
            </span>
            {address && (
              <button
                type="button"
                onClick={handleCopyAddress}
                className="min-w-[40px] h-10 px-3 bg-bg-tertiary border border-white/10 rounded-lg text-text-secondary hover:text-white hover:border-white/20 transition-colors cursor-pointer flex items-center justify-center gap-1.5 shrink-0"
                title={t.copy_address}
              >
                {copied ? (
                  <>
                    <Check size={15} className="text-accent-green" />
                    <span className="text-[11px] font-bold text-accent-green">OK</span>
                  </>
                ) : (
                  <Copy size={15} />
                )}
              </button>
            )}
          </div>

          {/* Bộ chuyển nhanh giữa các ví cục bộ (hỗ trợ chạy song song ví V1 Ed25519 & ví V2 ML-DSA-65) */}
          {wallets.length > 1 && onSelectWallet && (
            <div className="flex flex-wrap items-center gap-2 pt-1.5 border-t border-white/6">
              <span className="text-[10px] font-bold uppercase tracking-wider text-text-muted">
                {lang === 'vi' ? 'Chuyển ví:' : lang === 'zh' ? '切换钱包:' : 'Switch Wallet:'}
              </span>
              {wallets.map((w) => {
                const wNorm = normalize(w.address);
                const wKeyType: WalletKeyType = w.key_type === 'mldsa65' ? 'mldsa65' : 'ed25519';
                const isSelected = wNorm === activeAddr;
                return (
                  <button
                    key={w.address}
                    type="button"
                    onClick={() => onSelectWallet(`0x${wNorm}`, wKeyType)}
                    className={`min-h-[34px] px-3 py-1 rounded-full text-[11px] font-mono border transition-colors cursor-pointer flex items-center gap-1.5 ${
                      isSelected
                        ? wKeyType === 'mldsa65'
                          ? 'bg-accent-green/20 border-accent-green text-white font-bold'
                          : 'bg-accent-blue/20 border-accent-blue text-white font-bold'
                        : 'bg-bg-primary/70 border-white/10 text-text-secondary hover:text-white'
                    }`}
                  >
                    <span>0x{wNorm.slice(0, 6)}…{wNorm.slice(-4)}</span>
                    <span
                      className={`text-[9px] px-1.5 py-0.5 rounded-full font-bold ${
                        wKeyType === 'mldsa65'
                          ? 'bg-accent-green/20 text-accent-green'
                          : 'bg-white/10 text-text-muted'
                      }`}
                    >
                      {wKeyType === 'mldsa65' ? 'PQC V2' : 'V1'}
                    </span>
                  </button>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Primary Pill Actions (>= 44px touch targets) */}
      <div className="grid grid-cols-2 gap-3">
        <button
          type="button"
          onClick={handleSend}
          className="btn-pill w-full bg-accent-blue text-white hover:bg-blue-500"
        >
          <Send size={16} />
          <span>{t.send_btn}</span>
        </button>
        <button
          type="button"
          onClick={onReceiveClick}
          className="btn-pill w-full bg-bg-tertiary border border-white/14 text-white hover:bg-white/10"
        >
          <ArrowDownLeft size={16} />
          <span>{t.receive_btn}</span>
        </button>
      </div>

      {/* Balance Breakdown Grid */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <div className="p-4 bg-bg-tertiary border border-white/8 rounded-xl flex flex-col">
          <span className="text-[11px] font-bold uppercase text-accent-blue flex items-center gap-2 mb-1.5">
            <span className="w-2 h-2 rounded-full bg-accent-blue" />
            {t.spendable}
          </span>
          <h3 className="text-lg font-mono font-bold text-white tabular-nums">
            {formatBtcZ(balanceInfo?.spendable || 0)}
          </h3>
          <span className="text-[11px] font-mono text-text-muted tabular-nums mt-1">
            {formatVnt(balanceInfo?.spendable || 0)} VNT
          </span>
        </div>

        <div className="p-4 bg-bg-tertiary border border-white/8 rounded-xl flex flex-col">
          <span className="text-[11px] font-bold uppercase text-accent-amber flex items-center gap-2 mb-1.5">
            <span className="w-2 h-2 rounded-full bg-accent-amber" />
            {t.pending}
          </span>
          <h3 className="text-lg font-mono font-bold text-white tabular-nums">
            {formatBtcZ(balanceInfo?.pending || 0)}
          </h3>
          <span className="text-[11px] font-mono text-text-muted tabular-nums mt-1">
            {formatVnt(balanceInfo?.pending || 0)} VNT
          </span>
        </div>

        <div className="p-4 bg-bg-tertiary border border-white/8 rounded-xl flex flex-col">
          <span className="text-[11px] font-bold uppercase text-accent-green flex items-center gap-2 mb-1.5">
            <span className="w-2 h-2 rounded-full bg-accent-green" />
            NONCE / MEMPOOL
          </span>
          <h3 className="text-lg font-mono font-bold text-white tabular-nums">
            #{balanceInfo?.nonce ?? 0}
          </h3>
          <span className="text-[11px] font-mono text-text-muted mt-1">
            {pendingTxCount} pending TXs
          </span>
        </div>
      </div>

      {/* Sub-tabs & Search */}
      <div className="flex flex-col gap-4 pt-2">
        <div className="flex flex-wrap justify-between items-center gap-3 border-b border-white/8 pb-3">
          <div className="flex flex-wrap gap-1.5">
            {[
              { id: 'history', label: t.filter_all, icon: RefreshCw },
              { id: 'received', label: t.filter_in, icon: ArrowDownLeft },
              { id: 'sent', label: t.filter_out, icon: Send },
              { id: 'analysis', label: t.analysis_tab, icon: Activity },
            ].map((tab) => (
              <button
                key={tab.id}
                type="button"
                onClick={() => setActiveSubTab(tab.id as any)}
                className={`min-h-[40px] px-4 py-2 rounded-full text-xs font-bold uppercase tracking-wide flex items-center gap-2 transition-colors cursor-pointer ${
                  activeSubTab === tab.id
                    ? 'bg-accent-blue/15 border border-accent-blue/35 text-white'
                    : 'bg-transparent border border-transparent text-text-secondary hover:text-white hover:bg-white/5'
                }`}
              >
                <tab.icon
                  size={14}
                  className={activeSubTab === tab.id ? 'text-accent-blue' : 'text-text-muted'}
                />
                <span>{tab.label}</span>
              </button>
            ))}
          </div>

          {activeSubTab !== 'analysis' && (
            <div className="flex-1 min-w-[200px] max-w-sm relative">
              <Activity
                size={14}
                className="absolute left-3.5 top-1/2 -translate-y-1/2 text-text-muted pointer-events-none"
              />
              <input
                type="text"
                placeholder="Tra cứu mã giao dịch (TxID)..."
                value={searchTerm}
                onChange={(e) => setSearchTerm(e.target.value)}
                className="w-full min-h-[40px] bg-bg-tertiary border border-white/10 rounded-full py-2 pl-10 pr-9 text-xs font-mono text-white placeholder:text-text-muted focus:outline-none focus:border-accent-blue"
              />
              {isLoadingHistory && (
                <RefreshCw
                  size={14}
                  className="absolute right-3.5 top-1/2 -translate-y-1/2 text-accent-blue animate-spin"
                />
              )}
            </div>
          )}
        </div>

        <div className="min-h-[360px]">
          <AnimatePresence mode="wait">
            {activeSubTab === 'analysis' ? (
              <motion.div
                key="analysis"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.15 }}
                className="flex flex-col gap-6"
              >
                <span className="tactical-label text-white">{t.asset_growth}</span>
                <BalanceHistoryChart transactions={localTransactions} address={address} />
                <BalanceIntel transactions={localTransactions} address={address} />
              </motion.div>
            ) : activeSubTab === 'received' ? (
              <motion.div
                key="received"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.15 }}
              >
                <StatDashboardCard title={t.filter_in} value={stats.totalIn} type="in" />
                <TransactionTracker
                  transactions={localTransactions}
                  address={address}
                  onTransactionClick={onTransactionClick}
                  filterMode="in"
                />
              </motion.div>
            ) : activeSubTab === 'sent' ? (
              <motion.div
                key="sent"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.15 }}
              >
                <StatDashboardCard title={t.filter_out} value={stats.totalOut} type="out" />
                <TransactionTracker
                  transactions={localTransactions}
                  address={address}
                  onTransactionClick={onTransactionClick}
                  filterMode="out"
                />
              </motion.div>
            ) : (
              <motion.div
                key="history"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.15 }}
              >
                <TransactionTracker
                  transactions={localTransactions}
                  address={address}
                  onTransactionClick={onTransactionClick}
                  filterMode="all"
                />
              </motion.div>
            )}
          </AnimatePresence>
        </div>
      </div>

      {/* APPROVAL GATE MODAL: DELETE WALLET (Thay thế window.confirm) */}
      {showDeleteModal && (
        <div className="fixed inset-0 z-[3000] flex items-center justify-center bg-black/75 liquid-glass p-4">
          <div className="w-full max-w-md bg-bg-secondary p-6 flex flex-col gap-5 border border-accent-red/35 rounded-2xl">
            <div className="flex items-start justify-between gap-3">
              <div className="flex items-center gap-3">
                <div className="w-11 h-11 rounded-xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center text-accent-red shrink-0">
                  <Trash2 size={20} />
                </div>
                <div>
                  <h3 className="text-base font-extrabold uppercase text-accent-red">
                    {lang === 'vi' ? 'Xác nhận xóa ví' : 'Confirm Delete Wallet'}
                  </h3>
                  <span className="text-[11px] font-mono text-text-secondary">
                    LOCAL_KEYSTORE_REMOVAL
                  </span>
                </div>
              </div>
              <button
                type="button"
                onClick={() => setShowDeleteModal(false)}
                className="w-9 h-9 rounded-lg flex items-center justify-center text-text-secondary hover:text-white hover:bg-white/5 cursor-pointer"
              >
                <X size={18} />
              </button>
            </div>

            <p className="text-xs text-text-secondary leading-relaxed">
              {t.delete_wallet_confirm ||
                'Bạn có chắc chắn muốn xóa tệp ví này khỏi thiết bị? Hãy đảm bảo bạn đã sao lưu 12 từ khóa khôi phục (Mnemonic) trước khi tiếp tục.'}
            </p>

            <div className="p-3 rounded-xl bg-bg-tertiary border border-white/8 text-xs font-mono text-white/80 break-all">
              0x{activeAddr}
            </div>

            <div className="grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => setShowDeleteModal(false)}
                className="btn-pill bg-bg-tertiary border border-white/12 text-white hover:bg-white/10"
              >
                {lang === 'vi' ? 'Hủy bỏ' : 'Cancel'}
              </button>
              <button
                type="button"
                onClick={confirmDeleteWallet}
                className="btn-pill bg-accent-red text-white hover:bg-red-600"
              >
                {t.delete_wallet_btn || 'Xóa ví'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

export default UnifiedWalletPanel;

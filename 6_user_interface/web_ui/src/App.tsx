import { useState, useEffect, useCallback } from 'react';
import type { NodeStatus, MinerStatus, BlockHeader, Transaction, WalletKeyType, LocalWalletInfo } from './api';
import api from './api';
import { useLanguage } from './LanguageContext';
import { Shield, AlertTriangle, CheckCircle2, Info, X } from 'lucide-react';
import { motion, AnimatePresence } from 'framer-motion';

import Sidebar from './components/layout/Sidebar';
import Header, { type NotificationItem } from './components/layout/Header';
import UnifiedDashboard from './components/layout/UnifiedDashboard';
import UnifiedWalletPanel from './components/wallet/UnifiedWalletPanel';
import ExplorerView from './components/explorer/ExplorerView';
import MinerView from './components/miner/MinerView';
import MonitorView from './components/node/MonitorView';
import PoolView from './components/miner/PoolView';

import WalletRestoreModal from './components/wallet/WalletRestoreModal';
import WalletCreateModal from './components/wallet/WalletCreateModal';
import SendModal from './components/wallet/SendModal';
import ReceiveModal from './components/wallet/ReceiveModal';
import TransactionDetailModal from './components/shared/TransactionDetailModal';
import ErrorBoundary from './components/shared/ErrorBoundary';

type TabType = 'dashboard' | 'wallet' | 'explorer' | 'miner' | 'monitor' | 'pool';

function App() {
  const { t, lang } = useLanguage();
  const [activeTab, setActiveTab] = useState<TabType>(() => {
    const saved = localStorage.getItem('vanguard_active_tab');
    return (saved as TabType) || 'dashboard';
  });
  const [status, setStatus] = useState<NodeStatus | null>(null);
  const [balance, setBalance] = useState(0);
  const [address, setAddress] = useState<string>(() => {
    return localStorage.getItem('vanguard_wallet_address') || '';
  });
  const [walletKeyType, setWalletKeyType] = useState<WalletKeyType>(() => {
    return localStorage.getItem('yona_wallet_key_type') === 'mldsa65' ? 'mldsa65' : 'ed25519';
  });
  const [localWallets, setLocalWallets] = useState<LocalWalletInfo[]>([]);
  const [miner, setMiner] = useState<MinerStatus | null>(null);
  const [blocks, setBlocks] = useState<BlockHeader[]>([]);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [supply, setSupply] = useState(0);

  // Toast hiển thị tức thì và lịch sử thông báo cho nút Chuông trên Header
  const [notifications, setNotifications] = useState<NotificationItem[]>([]);
  const [notificationHistory, setNotificationHistory] = useState<NotificationItem[]>([]);
  const [selectedTx, setSelectedTx] = useState<Transaction | null>(null);
  const [txRefreshCounter, setTxRefreshCounter] = useState(0);

  // Mobile Drawer & Chế độ dịu mắt (Neurodiversity / Low-Stimulation)
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);
  const [comfortMode, setComfortMode] = useState<boolean>(() => {
    return localStorage.getItem('yona_comfort_mode') === 'true';
  });

  // MODAL STATES
  const [isRestoreModalOpen, setIsRestoreModalOpen] = useState(false);
  const [isCreateModalOpen, setIsCreateModalOpen] = useState(false);
  const [isSendModalOpen, setIsSendModalOpen] = useState(false);
  const [isReceiveModalOpen, setIsReceiveModalOpen] = useState(false);

  // ALERT DISMISS STATES
  const [showDismissAlertModal, setShowDismissAlertModal] = useState(false);
  const [dismissConfirmText, setDismissConfirmText] = useState('');

  useEffect(() => {
    document.documentElement.dataset.comfortMode = comfortMode ? 'true' : 'false';
    localStorage.setItem('yona_comfort_mode', comfortMode ? 'true' : 'false');
  }, [comfortMode]);

  const addNotification = useCallback(
    (msg: string, type: 'info' | 'success' | 'error' | 'finality' = 'info') => {
      const item: NotificationItem = {
        id: Math.random().toString(36).substring(2, 11) + Date.now(),
        msg,
        type,
        timestamp: Date.now(),
      };
      setNotifications((prev) => [...prev.slice(-3), item]);
      setNotificationHistory((prev) => [item, ...prev].slice(0, 30));
      setTimeout(() => {
        setNotifications((prev) => prev.filter((n) => n.id !== item.id));
      }, 5000);
    },
    []
  );

  const dismissToast = useCallback((id: string) => {
    setNotifications((prev) => prev.filter((n) => n.id !== id));
  }, []);

  const [offlineCounter, setOfflineCounter] = useState(0);
  const isNodeOffline = offlineCounter >= 3;

  const fetchData = useCallback(async () => {
    try {
      const s = await api.getStatus().catch(() => null);
      if (!s) {
        setOfflineCounter((prev) => prev + 1);
      } else {
        setOfflineCounter(0);
      }

      if (s) {
        const [b, m, blks, txs, sup, wList] = await Promise.all([
          address ? api.getBalance(address).catch(() => 0) : Promise.resolve(0),
          api.getMinerStatus().catch(() => null),
          api.getRecentBlocks().catch(() => []),
          api.getRecentTxs().catch(() => []),
          api.getSupply().catch(() => 0),
          api.getWallets().catch(() => [] as LocalWalletInfo[]),
        ]);
        setStatus(s);
        setBalance(b);
        setMiner(m);
        setBlocks(blks);
        setTransactions(txs);
        setSupply(sup);
        if (Array.isArray(wList)) {
          setLocalWallets(wList);
          const normCur = address.trim().replace(/^0x/i, '').toLowerCase();
          const matched = wList.find((w) => w.address.trim().replace(/^0x/i, '').toLowerCase() === normCur);
          if (matched) {
            const kt: WalletKeyType = matched.key_type === 'mldsa65' ? 'mldsa65' : 'ed25519';
            setWalletKeyType(kt);
            localStorage.setItem('yona_wallet_key_type', kt);
          }
        }
      } else {
        setStatus(null);
      }
    } catch (e) {
      console.error('Fetch Data Error:', e);
      setOfflineCounter((prev) => prev + 1);
    }
  }, [address]);

  // Tạm dừng polling khi tab trình duyệt đang ẩn để giảm tải cho Go/Rust Backend
  useEffect(() => {
    fetchData();
    const timer = setInterval(() => {
      if (document.visibilityState === 'visible') {
        fetchData();
      }
    }, 3000);

    const onVisibility = () => {
      if (document.visibilityState === 'visible') {
        fetchData();
      }
    };
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [fetchData]);

  useEffect(() => {
    if (address) {
      localStorage.setItem('vanguard_wallet_address', address);
    }
  }, [address]);

  useEffect(() => {
    localStorage.setItem('vanguard_active_tab', activeTab);
  }, [activeTab]);

  // Dò tìm ví cục bộ có số dư khi chưa chọn ví nào (không ghi đè ví người dùng đã chọn)
  useEffect(() => {
    let active = true;
    const discoverWallets = async () => {
      try {
        if (address) return;
        const wallets = await api.getWallets();
        if (!active || !wallets || wallets.length === 0) return;

        let bestAddr = address;
        let maxBal = balance;

        for (const w of wallets) {
          const b = await api.getBalance(w.address);
          if (!active) return;
          if (b > maxBal) {
            maxBal = b;
            bestAddr = w.address;
          }
        }

        if (bestAddr && bestAddr !== address && maxBal > 0) {
          setAddress(bestAddr);
          localStorage.setItem('vanguard_wallet_address', bestAddr);
          addNotification(
            `PHỤC HỒI: Đã tìm thấy số dư ${maxBal.toLocaleString()} VNT trong ví ${bestAddr.slice(0, 8)}...`,
            'success'
          );
          setTimeout(fetchData, 100);
        }
      } catch (e) {
        console.warn('Wallet Discovery error:', e);
      }
    };

    const timer = setTimeout(discoverWallets, 1500);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [balance, address, fetchData, addNotification]);

  const executeDismissAlert = async () => {
    if (dismissConfirmText !== 'yes') {
      addNotification(
        lang === 'vi'
          ? "Vui lòng nhập đúng từ 'yes' để xác nhận tắt cảnh báo!"
          : "Please type exactly 'yes' to dismiss the alert!",
        'error'
      );
      return;
    }
    try {
      await api.dismissAlert('yes');
      setShowDismissAlertModal(false);
      setDismissConfirmText('');
      addNotification(
        lang === 'vi' ? 'Đã tắt cảnh báo mạng lưới thành công.' : 'Network alert dismissed successfully.',
        'success'
      );
      fetchData();
    } catch (e: any) {
      addNotification(
        `${lang === 'vi' ? 'Lỗi khi tắt cảnh báo' : 'Dismiss alert error'}: ${e.message}`,
        'error'
      );
    }
  };

  const [isStopping, setIsStopping] = useState(false);

  const handleToggleMiner = async () => {
    if (isStopping) return;

    try {
      const currentlyMining = status?.node_mode === 'full-mining';

      if (!currentlyMining) {
        if (
          !address ||
          address === '0000000000000000000000000000000000000000000000000000000000000000'
        ) {
          addNotification(
            'AN NINH: Vui lòng cấu hình ví nhận thưởng tại mục Ví trước khi bắt đầu đào!',
            'error'
          );
          return;
        }
        await api.setMinerAddress(address, '');
      } else {
        setIsStopping(true);
        addNotification('Hệ thống đang dừng động cơ đào, vui lòng chờ giây lát...', 'info');
      }

      await api.toggleMiner();
      addNotification(!currentlyMining ? t.toggle_on : t.toggle_off, !currentlyMining ? 'success' : 'info');

      setIsStopping(false);
      fetchData();
    } catch (e) {
      setIsStopping(false);
      const errMessage = (e as Error).message;
      if (errMessage === 'SYNC_REQUIRED') {
        addNotification('Hệ thống đang đồng bộ. Vui lòng chờ 100% trước khi bật đào.', 'error');
      } else if (errMessage === 'INVALID_MINER_WALLET') {
        addNotification('Lỗi cấu hình: Vui lòng tạo hoặc khôi phục Ví trước khi bật đào!', 'error');
      } else {
        addNotification(`${t.node_intel}: ${errMessage}`, 'error');
      }
    }
  };

  const handleRestore = async (
    mnemonic: string,
    password?: string,
    passphrase?: string,
    walletType: WalletKeyType | 'both' = 'ed25519'
  ) => {
    try {
      if (walletType === 'both') {
        await api.restoreWallet({ mnemonic, name: 'standard-v1', password, passphrase, wallet_type: 'ed25519' });
        const resQ = await api.restoreWallet({ mnemonic, name: 'quantum-vault', password, passphrase, wallet_type: 'mldsa65' });
        setAddress(resQ.address);
        setWalletKeyType('mldsa65');
        localStorage.setItem('vanguard_wallet_address', resQ.address);
        localStorage.setItem('yona_wallet_key_type', 'mldsa65');
        await api.setMinerAddress(resQ.address, '').catch((e) => console.warn('Miner address sync warn:', e));
        setIsRestoreModalOpen(false);
        addNotification('Đã khôi phục đồng thời cặp Ví Kép (V1 Ed25519 & V2 Kháng Lượng Tử ML-DSA-65)!', 'success');
        fetchData();
        return;
      }
      const res = await api.restoreWallet({
        mnemonic,
        name: walletType === 'mldsa65' ? 'quantum-vault' : 'restored',
        password,
        passphrase,
        wallet_type: walletType,
      });
      const resolvedType: WalletKeyType = res.key_type === 'mldsa65' ? 'mldsa65' : 'ed25519';
      setAddress(res.address);
      setWalletKeyType(resolvedType);
      localStorage.setItem('vanguard_wallet_address', res.address);
      localStorage.setItem('yona_wallet_key_type', resolvedType);
      await api.setMinerAddress(res.address, '').catch((e) => console.warn('Miner address sync warn:', e));
      setIsRestoreModalOpen(false);
      addNotification(
        resolvedType === 'mldsa65'
          ? 'Đã khôi phục Ví Kháng Lượng Tử (ML-DSA-65) thành công!'
          : 'Đã khôi phục Ví thành công!',
        'success'
      );
      fetchData();
    } catch (e) {
      addNotification(`Lỗi khôi phục: ${(e as Error).message}`, 'error');
      throw e;
    }
  };

  const handleCreateWallet = () => setIsCreateModalOpen(true);

  const executeCreateWallet = async (
    password: string,
    passphrase: string,
    walletType: WalletKeyType = 'ed25519'
  ): Promise<string> => {
    try {
      const walletName = walletType === 'mldsa65' ? 'quantum-vault' : 'default';
      const res = await api.createWallet(walletName, password, passphrase, walletType);
      const resolvedType: WalletKeyType = res.key_type === 'mldsa65' ? 'mldsa65' : 'ed25519';
      setAddress(res.address);
      setWalletKeyType(resolvedType);
      localStorage.setItem('vanguard_wallet_address', res.address);
      localStorage.setItem('yona_wallet_key_type', resolvedType);
      await api.setMinerAddress(res.address, '').catch((e) => console.warn('Miner address sync warn:', e));
      addNotification(
        resolvedType === 'mldsa65'
          ? 'Đã tạo Ví Kháng Lượng Tử (ML-DSA-65) thành công!'
          : 'Đã tạo Ví thành công!',
        'success'
      );
      fetchData();
      return res.mnemonic;
    } catch (e) {
      addNotification(`Lỗi tạo Ví: ${(e as Error).message}`, 'error');
      throw e;
    }
  };

  const handleSelectWallet = (addr: string, kt: WalletKeyType) => {
    setAddress(addr);
    setWalletKeyType(kt);
    localStorage.setItem('vanguard_wallet_address', addr);
    localStorage.setItem('yona_wallet_key_type', kt);
  };

  const handleSend = () => setIsSendModalOpen(true);

  const handleWalletDelete = async (addrToDelete: string) => {
    try {
      await api.deleteWallet(addrToDelete);
      addNotification('Đã xóa ví thành công khỏi thiết bị!', 'success');
      const norm = (v: string) => v.trim().replace(/^0x/i, '').toLowerCase();
      if (norm(address) === norm(addrToDelete)) {
        const remaining = localWallets.filter((w) => norm(w.address) !== norm(addrToDelete));
        if (remaining.length > 0) {
          const next = remaining[0];
          const nextAddr = next.address.startsWith('0x') ? next.address : `0x${next.address}`;
          const nextType: WalletKeyType = next.key_type === 'mldsa65' ? 'mldsa65' : 'ed25519';
          setAddress(nextAddr);
          setWalletKeyType(nextType);
          localStorage.setItem('vanguard_wallet_address', nextAddr);
          localStorage.setItem('yona_wallet_key_type', nextType);
        } else {
          setAddress('');
          setWalletKeyType('ed25519');
          localStorage.removeItem('vanguard_wallet_address');
          localStorage.removeItem('yona_wallet_key_type');
        }
      }
      fetchData();
    } catch (e) {
      addNotification(`Lỗi xóa ví: ${(e as Error).message}`, 'error');
    }
  };

  const handleTabChange = (tab: string) => {
    if (['dashboard', 'wallet', 'explorer', 'miner', 'monitor', 'pool'].includes(tab)) {
      setActiveTab(tab as TabType);
      localStorage.setItem('vanguard_active_tab', tab);
    }
  };

  const syncProgressValue = status?.sync
    ? status.sync.state === 'BOOTSTRAPPING' &&
      status.sync.snapshot_chunks_total &&
      status.sync.snapshot_chunks_total > 0
      ? ((status.sync.snapshot_chunks_loaded || 0) / status.sync.snapshot_chunks_total) * 100
      : status.sync.executing === true
      ? status.sync.target > 0
        ? (status.sync.current / status.sync.target) * 100
        : 0
      : status.sync.downloading && status.sync.downloading > 0
      ? status.sync.target > 0
        ? (status.sync.downloading / status.sync.target) * 100
        : 0
      : 0
    : 0;

  const latestBlock = blocks.length > 0 ? blocks[0] : null;

  return (
    <ErrorBoundary>
      <div className="app-container bg-bg-primary text-text-primary selection:bg-accent-blue/30 relative">
        <Sidebar
          activeTab={activeTab}
          setActiveTab={handleTabChange}
          isOpen={isMobileMenuOpen}
          onClose={() => setIsMobileMenuOpen(false)}
          isOffline={isNodeOffline}
          syncState={status?.sync?.state}
        />

        <div className="main-wrapper flex flex-col min-h-screen">
          <Header
            title={activeTab === 'dashboard' ? t.overview : activeTab.toUpperCase()}
            height={status?.highest_height || 0}
            targetHeight={status?.sync?.target || 0}
            syncState={status?.sync?.state}
            syncProgress={syncProgressValue}
            syncExecuting={status?.sync?.executing}
            syncDownloading={status?.sync?.downloading || 0}
            peerCount={status?.peers?.count || 0}
            address={address}
            isOffline={isNodeOffline}
            comfortMode={comfortMode}
            onToggleComfortMode={() => setComfortMode((v) => !v)}
            onOpenMobileMenu={() => setIsMobileMenuOpen(true)}
            notifications={notificationHistory}
            onClearNotifications={() => setNotificationHistory([])}
            onNotify={addNotification}
          />

          {/* EMERGENCY NETWORK ALERT BANNER */}
          <AnimatePresence>
            {status?.active_alert && (
              <motion.div
                initial={{ height: 0, opacity: 0 }}
                animate={{ height: 'auto', opacity: 1 }}
                exit={{ height: 0, opacity: 0 }}
                className="bg-red-950/90 border-b border-accent-red/40 px-6 py-3.5 flex flex-wrap items-center justify-center gap-3 text-center"
              >
                <div className="flex items-center gap-2">
                  <AlertTriangle size={16} className="text-accent-red shrink-0" />
                  <span className="text-xs font-extrabold uppercase tracking-wider text-accent-red">
                    {t.network_alert_title}:
                  </span>
                </div>
                <p className="text-xs font-semibold text-red-100 leading-relaxed max-w-4xl">
                  {lang === 'vi' ? status.active_alert.message_vi : status.active_alert.message_en}
                </p>
                {status.active_alert.github_url && (
                  <a
                    href={status.active_alert.github_url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="px-4 py-2 bg-accent-red hover:bg-red-500 text-white text-xs font-bold uppercase rounded-full transition-colors"
                  >
                    {lang === 'vi' ? 'Tải bản cập nhật' : 'Download Update'}
                  </a>
                )}
                <span className="text-xs font-mono text-red-300/80">
                  ({lang === 'vi' ? `Hết hạn #${status.active_alert.expiration_block}` : `Exp #${status.active_alert.expiration_block}`})
                </span>
                <button
                  type="button"
                  onClick={() => setShowDismissAlertModal(true)}
                  className="px-4 py-2 bg-white/10 border border-accent-red/35 hover:bg-accent-red/20 text-red-200 text-xs font-bold uppercase rounded-full transition-colors cursor-pointer"
                >
                  {lang === 'vi' ? 'Tắt cảnh báo' : 'Dismiss'}
                </button>
              </motion.div>
            )}
          </AnimatePresence>

          {/* MINING SECURITY WARNING BAR */}
          <AnimatePresence>
            {status?.mining_warning && (
              <motion.div
                initial={{ height: 0, opacity: 0 }}
                animate={{ height: 'auto', opacity: 1 }}
                exit={{ height: 0, opacity: 0 }}
                className="bg-accent-amber/12 border-b border-accent-amber/30 px-6 py-3 flex flex-wrap items-center justify-center gap-3"
              >
                <AlertTriangle size={15} className="text-accent-amber shrink-0" />
                <p className="text-xs font-bold text-accent-amber">{status.mining_warning}</p>
                {status.mining_warning.includes('0xc0000135') && (
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        await api.installEnv();
                        addNotification('Đang tải và cài đặt Microsoft VC++ Redistributable chạy ngầm...', 'info');
                      } catch (e) {
                        addNotification(`Lỗi: ${(e as Error).message}`, 'error');
                      }
                    }}
                    className="px-4 py-1.5 bg-accent-amber text-black text-xs font-bold uppercase rounded-full hover:bg-amber-300 transition-colors cursor-pointer"
                  >
                    Tự động cài đặt
                  </button>
                )}
              </motion.div>
            )}
          </AnimatePresence>

          <main className="flex-1 p-4 sm:p-6 relative">
            {activeTab === 'dashboard' && (
              <UnifiedDashboard
                status={status}
                balance={balance}
                address={address}
                keyType={walletKeyType}
                wallets={localWallets}
                onSelectWallet={handleSelectWallet}
                miner={miner}
                blocks={blocks}
                transactions={transactions}
                supply={supply}
                handleToggleMiner={handleToggleMiner}
                handleSend={handleSend}
                onRestoreClick={() => setIsRestoreModalOpen(true)}
                onCreateClick={handleCreateWallet}
                onWalletDelete={handleWalletDelete}
                onTransactionClick={(tx) => setSelectedTx(tx)}
                onNotify={addNotification}
                onReceiveClick={() => setIsReceiveModalOpen(true)}
                isStopping={isStopping}
                pendingTxCount={status?.pending_tx_count || 0}
                txRefreshCounter={txRefreshCounter}
              />
            )}

            {activeTab === 'wallet' && (
              <UnifiedWalletPanel
                balance={balance}
                address={address}
                keyType={walletKeyType}
                wallets={localWallets}
                onSelectWallet={handleSelectWallet}
                handleSend={handleSend}
                onWalletDelete={handleWalletDelete}
                onRestoreClick={() => setIsRestoreModalOpen(true)}
                onCreateClick={handleCreateWallet}
                onTransactionClick={(tx) => setSelectedTx(tx)}
                onReceiveClick={() => setIsReceiveModalOpen(true)}
                pendingTxCount={status?.pending_tx_count || 0}
                txRefreshCounter={txRefreshCounter}
              />
            )}

            {activeTab === 'explorer' && (
              <ExplorerView
                status={status}
                blocks={blocks}
                transactions={transactions}
                onTxClick={(tx) => setSelectedTx(tx)}
              />
            )}

            {activeTab === 'miner' && (
              <MinerView
                status={status}
                minerStatus={miner}
                latestBlock={latestBlock}
                balance={balance}
                handleToggleMiner={handleToggleMiner}
                onNotify={addNotification}
                isStopping={isStopping}
              />
            )}

            {activeTab === 'monitor' && (
              <MonitorView
                status={status}
                latestBlock={latestBlock}
                onNotify={addNotification}
              />
            )}

            {activeTab === 'pool' && <PoolView status={status} onNotify={addNotification} />}
          </main>
        </div>

        {/* TOAST NOTIFICATIONS PORTAL (Đủ 4 phân loại màu rõ ràng) */}
        <div className="fixed top-20 right-4 sm:right-6 z-[2000] flex flex-col gap-3 max-w-sm w-[calc(100vw-2rem)] pointer-events-none">
          <AnimatePresence>
            {notifications.map((n) => {
              const styleMap = {
                success: 'bg-emerald-950/90 border-accent-green/50 text-emerald-50',
                finality: 'bg-emerald-950/95 border-accent-green text-white animate-finality-glow',
                error: 'bg-red-950/95 border-accent-red/60 text-red-50',
                info: 'bg-bg-secondary/95 border-accent-blue/50 text-white',
              }[n.type];

              const IconComp =
                n.type === 'error'
                  ? AlertTriangle
                  : n.type === 'success' || n.type === 'finality'
                  ? CheckCircle2
                  : Info;

              const iconColor =
                n.type === 'error'
                  ? 'text-accent-red'
                  : n.type === 'success' || n.type === 'finality'
                  ? 'text-accent-green'
                  : 'text-accent-blue';

              return (
                <motion.div
                  key={n.id}
                  initial={{ x: 60, opacity: 0 }}
                  animate={{ x: 0, opacity: 1 }}
                  exit={{ x: 60, opacity: 0 }}
                  transition={{ duration: 0.18 }}
                  className={`p-4 rounded-2xl border liquid-glass flex items-start gap-3 pointer-events-auto ${styleMap}`}
                >
                  <IconComp size={20} className={`${iconColor} shrink-0 mt-0.5`} />
                  <p className="text-xs font-semibold leading-snug flex-1 break-words">{n.msg}</p>
                  <button
                    type="button"
                    onClick={() => dismissToast(n.id)}
                    aria-label="Đóng thông báo"
                    className="text-white/50 hover:text-white cursor-pointer shrink-0"
                  >
                    <X size={16} />
                  </button>
                </motion.div>
              );
            })}
          </AnimatePresence>
        </div>
      </div>

      {/* MODALS */}
      <WalletRestoreModal
        isOpen={isRestoreModalOpen}
        onClose={() => setIsRestoreModalOpen(false)}
        onRestore={handleRestore}
      />
      <WalletCreateModal
        isOpen={isCreateModalOpen}
        onClose={() => setIsCreateModalOpen(false)}
        onCreate={executeCreateWallet}
      />
      <SendModal
        isOpen={isSendModalOpen}
        onClose={() => setIsSendModalOpen(false)}
        onSuccess={(msg: string, txBill?: any) => {
          if (txBill) {
            try {
              const currentBills = JSON.parse(localStorage.getItem('vanguard_local_bills') || '[]');
              currentBills.push(txBill);
              localStorage.setItem('vanguard_local_bills', JSON.stringify(currentBills));
            } catch (e) {
              console.error('Lỗi lưu local bill:', e);
            }
          }
          addNotification(msg, 'success');
          setTxRefreshCounter((c) => c + 1);
          fetchData();
        }}
        sender={address}
        balance={balance}
        keyType={walletKeyType}
      />
      <ReceiveModal
        isOpen={isReceiveModalOpen}
        onClose={() => setIsReceiveModalOpen(false)}
        address={address}
        keyType={walletKeyType}
      />
      <TransactionDetailModal
        tx={selectedTx}
        onClose={() => setSelectedTx(null)}
        currentHeight={status?.highest_height || 0}
      />

      {/* APPROVAL GATE MODAL: DISMISS NETWORK ALERT */}
      {showDismissAlertModal && (
        <div className="fixed inset-0 z-[3000] flex items-center justify-center bg-black/75 liquid-glass p-4">
          <div className="w-full max-w-md bg-bg-secondary p-6 flex flex-col gap-5 border border-accent-red/35 rounded-2xl">
            <div className="flex flex-col gap-2 items-center text-center">
              <div className="w-14 h-14 rounded-2xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center mb-1">
                <AlertTriangle size={28} className="text-accent-red" />
              </div>
              <h3 className="text-base font-extrabold uppercase tracking-wide text-accent-red">
                {lang === 'vi' ? 'Xác nhận tắt cảnh báo mạng' : 'Confirm Network Alert Dismiss'}
              </h3>
              <p className="text-xs text-text-secondary leading-relaxed">
                {lang === 'vi'
                  ? "Cảnh báo: Việc ẩn thông báo này có thể khiến bạn bỏ lỡ các bản vá đồng thuận quan trọng. Nhập đúng 'yes' bên dưới để xác nhận tắt cục bộ."
                  : "Warning: Dismissing this alert may cause you to miss critical consensus updates. Type 'yes' below to confirm."}
              </p>
            </div>

            <input
              type="text"
              placeholder={lang === 'vi' ? "Nhập 'yes' để xác nhận..." : "Type 'yes' to confirm..."}
              value={dismissConfirmText}
              onChange={(e) => setDismissConfirmText(e.target.value)}
              className="w-full min-h-[46px] bg-bg-tertiary border border-white/12 rounded-xl px-4 py-2.5 text-center text-base font-mono font-bold tracking-widest text-accent-red focus:border-accent-red outline-none"
            />

            <div className="grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => {
                  setShowDismissAlertModal(false);
                  setDismissConfirmText('');
                }}
                className="btn-pill bg-bg-tertiary border border-white/12 text-white hover:bg-white/10"
              >
                {lang === 'vi' ? 'Hủy bỏ' : 'Cancel'}
              </button>
              <button
                type="button"
                onClick={executeDismissAlert}
                disabled={dismissConfirmText !== 'yes'}
                className={`btn-pill ${
                  dismissConfirmText !== 'yes'
                    ? 'bg-white/5 text-white/25 border border-white/8 cursor-not-allowed'
                    : 'bg-accent-red text-white hover:bg-red-600'
                }`}
              >
                {lang === 'vi' ? 'Xác nhận tắt' : 'Confirm'}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* OFFLINE GUARDIAN OVERLAY */}
      <AnimatePresence>
        {isNodeOffline && (
          <motion.div
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit={{ opacity: 0 }}
            className="fixed inset-0 z-[9999] bg-black/85 liquid-glass flex items-center justify-center p-6 text-white"
          >
            <div className="max-w-md w-full bg-bg-secondary border border-accent-red/35 rounded-2xl p-8 flex flex-col items-center text-center gap-4">
              <div className="w-16 h-16 rounded-2xl bg-accent-red/15 border border-accent-red/30 flex items-center justify-center text-accent-red">
                <Shield size={32} />
              </div>
              <h2 className="text-lg font-extrabold uppercase tracking-tight text-white">
                Mất kết nối với Node Backend
              </h2>
              <p className="text-xs text-text-secondary leading-relaxed">
                Hệ thống không nhận được phản hồi từ Node (`genz.exe`). Chức năng gửi giao dịch và khai thác tạm thời bị vô hiệu hóa cho đến khi kết nối phục hồi.
              </p>
              <div className="w-full p-3.5 bg-bg-tertiary rounded-xl border border-white/8 text-xs text-accent-amber font-semibold text-left flex items-center gap-3">
                <span className="w-2.5 h-2.5 rounded-full bg-accent-amber shrink-0" />
                <span>Đang tự động thử kết nối lại mỗi 3 giây...</span>
              </div>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </ErrorBoundary>
  );
}

export default App;

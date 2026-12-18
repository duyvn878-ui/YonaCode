import React from 'react';
import { Home, Wallet, Search, Pickaxe, Shield, Network, X } from 'lucide-react';
import { useLanguage } from '../../LanguageContext';

interface SidebarProps {
  activeTab: string;
  setActiveTab: (tab: string) => void;
  isOpen?: boolean;
  onClose?: () => void;
  isOffline?: boolean;
  syncState?: string;
}

const Sidebar: React.FC<SidebarProps> = ({
  activeTab,
  setActiveTab,
  isOpen = false,
  onClose,
  isOffline = false,
  syncState = 'SYNCED',
}) => {
  const { t } = useLanguage();

  const menuItems = [
    { id: 'dashboard', label: t.dashboard, icon: Home },
    { id: 'wallet', label: t.vault_wallet, icon: Wallet },
    { id: 'explorer', label: t.explorer, icon: Search },
    { id: 'miner', label: t.sidebar_mining, icon: Pickaxe },
    { id: 'pool', label: t.sidebar_pool, icon: Network },
    { id: 'monitor', label: t.sidebar_monitor, icon: Shield },
  ];

  const handleSelect = (id: string) => {
    setActiveTab(id);
    if (onClose) onClose();
  };

  const isSynced = syncState === 'SYNCED' || syncState === 'STREAMING';
  const statusColor = isOffline
    ? 'bg-accent-red'
    : isSynced
    ? 'bg-accent-green'
    : 'bg-accent-blue';

  return (
    <>
      {/* Overlay cho màn hình nhỏ khi mở Sidebar Drawer */}
      {isOpen && (
        <div
          onClick={onClose}
          className="fixed inset-0 bg-black/70 z-[950] lg:hidden"
          aria-hidden="true"
        />
      )}

      <aside
        className={`sidebar ${
          isOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'
        }`}
      >
        {/* Brand Header — Giữ nguyên nhận diện Full Node YonaCode Tactical Matrix V2.0 */}
        <div className="px-5 mb-8 flex items-start justify-between">
          <div>
            <div className="flex items-center gap-3">
              <div className="w-9 h-9 bg-accent-blue rounded-xl flex items-center justify-center shrink-0">
                <Shield size={18} color="white" />
              </div>
              <div className="flex flex-col">
                <span className="text-base font-extrabold tracking-tight uppercase text-white leading-tight">
                  YonaCode
                </span>
                <span className="text-[11px] font-semibold uppercase tracking-wider text-text-secondary">
                  Tactical Matrix V2.0
                </span>
              </div>
            </div>
          </div>

          {onClose && (
            <button
              onClick={onClose}
              aria-label="Đóng thanh điều hướng"
              className="lg:hidden w-11 h-11 rounded-xl flex items-center justify-center text-text-secondary hover:text-white hover:bg-white/5 cursor-pointer"
            >
              <X size={20} />
            </button>
          )}
        </div>

        {/* Navigation Links */}
        <nav className="flex-1 flex flex-col overflow-y-auto">
          <p className="px-6 mb-3 text-[11px] font-bold uppercase tracking-widest text-text-muted">
            {t.tactical_division}
          </p>
          <div className="flex flex-col gap-1">
            {menuItems.map((item) => {
              const active = activeTab === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => handleSelect(item.id)}
                  className={`menu-item text-left ${active ? 'active' : ''}`}
                >
                  <item.icon
                    size={18}
                    className={active ? 'text-accent-blue shrink-0' : 'text-text-secondary shrink-0'}
                  />
                  <span className="truncate">{item.label}</span>
                </button>
              );
            })}
          </div>
        </nav>

        {/* Bottom Node Ready Indicator */}
        <div className="px-4 pt-4 mt-auto border-t border-white/8">
          <div className="px-3.5 py-3 bg-bg-tertiary border border-white/8 rounded-xl flex items-center gap-3">
            <span className={`w-2.5 h-2.5 rounded-full shrink-0 ${statusColor}`} />
            <div className="flex flex-col min-w-0">
              <span className="text-[11px] font-bold uppercase text-white tracking-wider truncate">
                {isOffline ? 'NODE OFFLINE' : isSynced ? t.node_ready_v2 : syncState}
              </span>
              <span className="text-[11px] text-text-muted font-mono">
                FULL NODE • SCL
              </span>
            </div>
          </div>
        </div>
      </aside>
    </>
  );
};

export default Sidebar;

/**
 * @file UnifiedDashboard.tsx
 * @brief Bố cục Bento Grid chính cho Full Node YonaCode Tactical Matrix V2.0
 */

import type { NodeStatus, MinerStatus, BlockHeader, Transaction, WalletKeyType, LocalWalletInfo } from '../../api';
import UnifiedWalletPanel from '../wallet/UnifiedWalletPanel';
import UnifiedExplorerPanel from '../explorer/UnifiedExplorerPanel';
import NodeControlPanel from '../dashboard/NodeControlPanel';

interface UnifiedDashboardProps {
  status: NodeStatus | null;
  balance: number;
  address: string;
  miner: MinerStatus | null;
  blocks: BlockHeader[];
  transactions: Transaction[];
  supply: number;
  handleToggleMiner: () => void;
  handleSend: () => void;
  onRestoreClick: () => void;
  onCreateClick: () => void;
  onWalletDelete: (address: string) => void;
  onTransactionClick: (tx: Transaction) => void;
  onNotify: (msg: string, type: 'info' | 'success' | 'error' | 'finality') => void;
  onReceiveClick: () => void;
  isStopping?: boolean;
  pendingTxCount?: number;
  txRefreshCounter?: number;
  keyType?: WalletKeyType;
  wallets?: LocalWalletInfo[];
  onSelectWallet?: (address: string, keyType: WalletKeyType) => void;
}

const UnifiedDashboard: React.FC<UnifiedDashboardProps> = ({
  status,
  balance,
  address,
  miner,
  blocks,
  transactions,
  supply,
  handleToggleMiner,
  handleSend,
  onRestoreClick,
  onCreateClick,
  onWalletDelete,
  onTransactionClick,
  onNotify,
  onReceiveClick,
  isStopping = false,
  pendingTxCount = 0,
  txRefreshCounter = 0,
  keyType = 'ed25519',
  wallets = [],
  onSelectWallet,
}) => {
  return (
    <div className="grid grid-cols-1 xl:grid-cols-12 gap-5 w-full items-start pb-8">
      {/* BENTO COLUMN LEFT: Wallet & Node Control */}
      <div className="xl:col-span-7 dashboard-sector">
        <UnifiedWalletPanel
          balance={balance}
          address={address}
          keyType={keyType}
          wallets={wallets}
          onSelectWallet={onSelectWallet}
          handleSend={handleSend}
          onWalletDelete={onWalletDelete}
          onRestoreClick={onRestoreClick}
          onCreateClick={onCreateClick}
          onTransactionClick={onTransactionClick}
          onReceiveClick={onReceiveClick}
          pendingTxCount={pendingTxCount}
          txRefreshCounter={txRefreshCounter}
        />

        <NodeControlPanel
          status={status}
          miner={miner}
          onToggleMiner={handleToggleMiner}
          onNotify={onNotify}
          isStopping={isStopping}
        />
      </div>

      {/* BENTO COLUMN RIGHT: Network Telemetry & Explorer Matrix */}
      <div className="xl:col-span-5 dashboard-sector">
        <UnifiedExplorerPanel
          status={status}
          miner={miner}
          blocks={blocks}
          transactions={transactions}
          supply={supply}
          onTransactionClick={onTransactionClick}
        />
      </div>
    </div>
  );
};

export default UnifiedDashboard;

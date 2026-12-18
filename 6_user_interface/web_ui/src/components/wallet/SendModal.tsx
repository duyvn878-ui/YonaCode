/**
 * @file SendModal.tsx
 * @brief Modal Gửi Tiền Chuẩn Shadowless Depth — Xác thực tức thì, Approval Gate & Đa ngôn ngữ VI/EN/ZH
 */

import React, { useState, useEffect, useRef, useMemo } from 'react';
import { X, Send, ShieldCheck, Key, AlertTriangle, CheckCircle2 } from 'lucide-react';
import { useLanguage } from '../../LanguageContext';
import api, { type WalletKeyType } from '../../api';

interface SendModalProps {
  isOpen: boolean;
  onClose: () => void;
  onSuccess: (msg: string, txBill?: any) => void;
  sender: string;
  balance: number;
  keyType?: WalletKeyType;
}

const FEE_TIERS_V1 = {
  STANDARD: 250,
  PRIORITY: 500,
  VIP: 1000,
};

// Hệ số nhân x3 cho giao dịch Kháng Lượng Tử ML-DSA-65 (TX Version 2)
const FEE_TIERS_V2 = {
  STANDARD: 750,
  PRIORITY: 1500,
  VIP: 3000,
};

const normalizeHexAddr = (addr: string): string =>
  addr.trim().replace(/^0x/i, '').toLowerCase();

const isValidAddressHex = (addr: string): boolean => {
  const clean = normalizeHexAddr(addr);
  return /^[0-9a-f]{64}$/.test(clean);
};

const SendModal: React.FC<SendModalProps> = ({ isOpen, onClose, onSuccess, sender, balance, keyType = 'ed25519' }) => {
  const { t, lang } = useLanguage();
  const isQuantum = keyType === 'mldsa65';
  const txVersion = isQuantum ? 2 : 1;
  const activeFeeTiers = isQuantum ? FEE_TIERS_V2 : FEE_TIERS_V1;

  const [receiver, setReceiver] = useState('');
  const [amount, setAmount] = useState('');
  const [password, setPassword] = useState('');
  const [fee, setFee] = useState<number>(activeFeeTiers.STANDARD);
  const [selectedTier, setSelectedTier] = useState<number>(activeFeeTiers.STANDARD);
  const [creationFee, setCreationFee] = useState<number>(0);
  const [availableBalance, setAvailableBalance] = useState<number | null>(null);
  const [immatureBalance, setImmatureBalance] = useState<number>(0);
  const [mempoolPendingBalance, setMempoolPendingBalance] = useState<number>(0);
  const [pqcActive, setPqcActive] = useState<boolean>(!isQuantum);
  const [manuallySelected, setManuallySelected] = useState(false);
  const [confirmedReview, setConfirmedReview] = useState(false);
  const [isSending, setIsSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const sendingLockRef = useRef(false);

  const msgText = useMemo(() => {
    if (lang === 'en') {
      return {
        title: 'Send Transaction',
        subtitle: isQuantum ? 'ML-DSA-65 QUANTUM SIGNED · FEE ×3' : 'ED25519 SIGNED DISPATCH',
        receiverLabel: 'Recipient Address',
        badAddr: 'Invalid address (must be 64 hex characters, optional 0x prefix).',
        selfTransfer: 'Cannot send funds to your own sender address.',
        insufficient: 'Insufficient spendable balance for amount + network fee.',
        maxLimit: 'Amount exceeds maximum limit (184,467,440,737 GO).',
        feeLabel: isQuantum ? 'Network Fee (PQC ×3)' : 'Network Fee',
        feeTierLabel: isQuantum ? 'Fee Priority (Quantum ×3)' : 'Fee Priority',
        tierStandard: 'Standard',
        tierPriority: 'Priority',
        tierVip: 'VIP Fast',
        creationFeeLabel: 'New Account Fee',
        spendableLabel: 'Available Spendable',
        lockedHint: 'Pending maturity/mempool',
        approvalGate: 'I have verified the recipient address and transfer amount. Blockchain transfers are irreversible.',
        rateLimitErr: 'Too many requests from this wallet. Please wait a few seconds.',
        busFullErr: 'Node transaction queue (TxBus) is busy. Please try again in a moment.',
        networkErr: 'Cannot reach local Node. Check that the node is running.',
        noPeersWarn: 'Sent to local Mempool (0 peers connected — will broadcast once peers connect).',
        pendingLocal: 'Pending in Mempool',
        pqcDormantBanner: 'Quantum-Safe (ML-DSA-65 / V2) spending is ready in code and will be activated when the network is ready to fork for post-quantum integration. This vault can already receive funds and mining rewards now.',
        pqcNotActiveErr: 'PQC V2 spending will be activated when the network is ready to fork for post-quantum integration.',
        securityNote: isQuantum
          ? 'Transaction is signed with NIST FIPS 204 ML-DSA-65 (Post-Quantum) on the local Ledger. Fee tiers are 3× standard (750 / 1500 / 3000 VNT).'
          : 'Transaction is encrypted and signed with Ed25519 on the local Ledger. Always double-check the recipient address.',
      };
    }
    if (lang === 'zh') {
      return {
        title: '发送转账',
        subtitle: isQuantum ? 'ML-DSA-65 抗量子签名 · 3× 手续费' : 'ED25519 签名发送',
        receiverLabel: '接收地址',
        badAddr: '地址格式无效（必须为 64 位十六进制字符，可选 0x 前缀）。',
        selfTransfer: '不能向当前发送地址自身转账。',
        insufficient: '可用余额不足以支付转账金额与网络手续费。',
        maxLimit: '金额超出系统最大限制 (184,467,440,737 GO)。',
        feeLabel: isQuantum ? '网络手续费 (PQC ×3)' : '网络手续费',
        feeTierLabel: isQuantum ? '手续费优先级 (抗量子 ×3)' : '手续费优先级',
        tierStandard: '标准',
        tierPriority: '优先',
        tierVip: '极速 VIP',
        creationFeeLabel: '新账户激活费',
        spendableLabel: '可用可花余额',
        lockedHint: '待确认/内存池锁定',
        approvalGate: '我已核对接收地址与转账金额，区块链转账一经确认不可撤销。',
        rateLimitErr: '发送频率过高，请稍等几秒后再试。',
        busFullErr: '节点交易队列 (TxBus) 繁忙，请稍后重试。',
        networkErr: '无法连接本地节点，请确认节点正在运行。',
        noPeersWarn: '已提交至本地内存池（当前无在线节点，连网后将自动广播）。',
        pendingLocal: '等待打包确认',
        pqcDormantBanner: '抗量子交易 (ML-DSA-65 / V2) 代码已就绪，将在网络准备好进行抗量子硬分叉升级时正式激活。该金库现在即可正常接收资金与挖矿奖励。',
        pqcNotActiveErr: '抗量子 V2 支出功能将在网络准备好进行抗量子硬分叉升级时激活。',
        securityNote: isQuantum
          ? '交易将使用 NIST FIPS 204 ML-DSA-65 抗量子签名，费率为标准 3 倍 (750 / 1500 / 3000 VNT)。'
          : '交易将在本地使用 Ed25519 加密签名并提交至账本，请仔细核对接收地址。',
      };
    }
    return {
      title: 'Chuyển Tiền',
      subtitle: isQuantum ? 'KÝ KHÁNG LƯỢNG TỬ ML-DSA-65 · PHÍ ×3' : 'KÝ XÁC THỰC ED25519',
      receiverLabel: 'Địa chỉ người nhận',
      badAddr: 'Địa chỉ nhận không hợp lệ (cần đúng 64 ký tự hex, có thể có tiền tố 0x).',
      selfTransfer: 'Không thể tự chuyển tiền cho chính địa chỉ ví gửi.',
      insufficient: 'Số dư khả dụng không đủ cho số tiền chuyển + phí mạng.',
      maxLimit: 'Số tiền vượt quá giới hạn tối đa (184,467,440,737 GO).',
      feeLabel: isQuantum ? 'Phí mạng lưới (PQC ×3)' : 'Phí mạng lưới',
      feeTierLabel: isQuantum ? 'Mức ưu tiên phí (Kháng lượng tử ×3)' : 'Mức ưu tiên phí',
      tierStandard: 'Tiêu chuẩn',
      tierPriority: 'Ưu tiên',
      tierVip: 'VIP Nhanh',
      creationFeeLabel: 'Phí khởi tạo ví mới',
      spendableLabel: 'Khả dụng thực tế',
      lockedHint: 'Đang chờ trưởng thành/mempool',
      approvalGate: 'Tôi đã kiểm tra kỹ địa chỉ nhận và số tiền chuyển. Giao dịch blockchain không thể hoàn tác.',
      rateLimitErr: 'Bạn thao tác quá nhanh. Vui lòng đợi vài giây rồi thử lại.',
      busFullErr: 'Hàng đợi giao dịch (TxBus) đang quá tải. Vui lòng thử lại sau giây lát.',
      networkErr: 'Không thể kết nối tới Node cục bộ. Hãy kiểm tra Node còn đang chạy.',
      noPeersWarn: 'Đã đẩy vào Mempool cục bộ (hiện chưa có Peer kết nối — sẽ tự phát sóng khi có mạng).',
      pendingLocal: 'Đang chờ xác nhận',
      pqcDormantBanner: 'Giao dịch Kháng Lượng Tử (ML-DSA-65 / V2) đã sẵn sàng trong mã nguồn và sẽ được kích hoạt khi sẵn sàng cho việc fork mạng lưới để tích hợp lượng tử. Ví V2 hiện vẫn nhận tiền và phần thưởng đào bình thường.',
      pqcNotActiveErr: 'Giao dịch Kháng Lượng Tử (V2) sẽ được kích hoạt khi sẵn sàng cho việc fork mạng lưới để tích hợp lượng tử.',
      securityNote: isQuantum
        ? 'Giao dịch được ký chuẩn NIST FIPS 204 ML-DSA-65 trên sổ cái cục bộ. Mức phí áp dụng x3 so với giao dịch thường (750 / 1500 / 3000 VNT).'
        : 'Giao dịch được ký xác thực Ed25519 trên sổ cái cục bộ. Vui lòng kiểm tra kỹ địa chỉ nhận trước khi xác nhận.',
    };
  }, [lang, isQuantum]);

  // Reset toàn bộ trạng thái, số dư khả dụng và bậc phí khi mở hộp thoại hoặc đổi ví
  useEffect(() => {
    if (!isOpen) return;
    let active = true;
    const defFee = isQuantum ? FEE_TIERS_V2.STANDARD : FEE_TIERS_V1.STANDARD;
    setReceiver('');
    setAmount('');
    setPassword('');
    setCreationFee(0);
    setAvailableBalance(null);
    setImmatureBalance(0);
    setMempoolPendingBalance(0);
    setError(null);
    setConfirmedReview(false);
    setManuallySelected(false);
    setSelectedTier(defFee);
    setFee(defFee);
    setPqcActive(!isQuantum);

    if (sender) {
      api.getBalanceInfo(sender)
        .then((info) => {
          if (!active) return;
          const avail = info.available ?? Math.max(0, (info.spendable || 0) - (info.mempool_pending || 0));
          setAvailableBalance(avail);
          setImmatureBalance(info.pending || 0);
          setMempoolPendingBalance(info.mempool_pending || 0);
        })
        .catch(() => {
          if (active) setAvailableBalance(null);
        });
    }

    if (isQuantum) {
      api.calculateFee(1, 0, 2)
        .then((res) => {
          if (!active) return;
          if (typeof res.pqc_active === 'boolean') setPqcActive(res.pqc_active);
          if (res.recommended) {
            setSelectedTier(res.recommended);
            setFee(res.recommended);
          }
        })
        .catch(() => {
          if (active) setPqcActive(false);
        });
    }
    return () => {
      active = false;
    };
  }, [isOpen, sender, isQuantum]);

  // Kiểm tra tự động xem ví nhận có phải ví mới (cần 1000 VNT phí khởi tạo) để tránh lỗi MAX transfer
  useEffect(() => {
    if (!isOpen) return;
    const clean = receiver.trim();
    if (!isValidAddressHex(clean) || normalizeHexAddr(clean) === normalizeHexAddr(sender)) {
      setCreationFee(0);
      return;
    }
    let active = true;
    const timer = setTimeout(() => {
      api.getBalanceInfo(clean)
        .then((recInfo) => {
          if (!active) return;
          const isNew = (recInfo.balance || 0) === 0 && (recInfo.nonce || 0) === 0;
          setCreationFee(isNew ? 1000 : 0);
        })
        .catch(() => {
          if (active) setCreationFee(0);
        });
    }, 150);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [isOpen, receiver, sender]);

  // Tính phí realtime từ Backend với debounce 300ms
  useEffect(() => {
    if (!isOpen) return;
    if (debounceRef.current) clearTimeout(debounceRef.current);

    debounceRef.current = setTimeout(async () => {
      const val = parseFloat(amount);
      if (isNaN(val) || val <= 0) {
        setFee(selectedTier);
        return;
      }
      try {
        const { fee: calculatedFee, recommended, pqc_active } = await api.calculateFee(
          val,
          manuallySelected ? selectedTier : 0,
          txVersion
        );
        if (typeof pqc_active === 'boolean') setPqcActive(pqc_active);
        setFee(calculatedFee);
        if (!manuallySelected && recommended) {
          setSelectedTier(recommended);
        }
      } catch {
        setFee(selectedTier);
      }
    }, 300);

    return () => {
      if (debounceRef.current) clearTimeout(debounceRef.current);
    };
  }, [isOpen, amount, selectedTier, manuallySelected, txVersion]);

  // Xác thực tức thì (<200ms) ngay khi nhập liệu
  const effectiveBalance = availableBalance !== null ? availableBalance : balance;
  const amountNum = parseFloat(amount);
  const amountVnt = Number.isFinite(amountNum) && amountNum > 0 ? Math.round(amountNum * 100_000_000) : 0;
  const totalNeededVnt = amountVnt + fee + creationFee;
  const receiverTrimmed = receiver.trim();
  const isAddrInvalid = receiverTrimmed.length > 0 && !isValidAddressHex(receiverTrimmed);
  const isSelfTransfer =
    receiverTrimmed.length > 0 &&
    isValidAddressHex(receiverTrimmed) &&
    normalizeHexAddr(receiverTrimmed) === normalizeHexAddr(sender);
  const isInsufficient = amountVnt > 0 && totalNeededVnt > effectiveBalance;

  const handleFillMax = () => {
    const maxVnt = Math.max(0, effectiveBalance - fee - creationFee);
    const maxGo = (maxVnt / 100_000_000).toFixed(8).replace(/\.?0+$/, '') || '0';
    setAmount(maxGo);
    setError(null);
  };

  const mapBackendError = (rawMessage: string): string => {
    const upper = rawMessage.toUpperCase();
    if (upper.includes('401') || upper.includes('AUTH_REQUIRED') || upper.includes('ERR_WATCH_ONLY') || upper.includes('SAI MẬT KHẨU')) {
      return t.send_err_auth;
    }
    if (upper.includes('PQC_NOT_ACTIVATED')) return msgText.pqcNotActiveErr;
    if (upper.includes('SELF_TRANSFER')) return msgText.selfTransfer;
    if (upper.includes('INVALID_RECEIVER') || upper.includes('INVALID_SENDER')) return msgText.badAddr;
    if (upper.includes('RATE_LIMITED')) return msgText.rateLimitErr;
    if (upper.includes('TX_BUS_FULL')) return msgText.busFullErr;
    if (upper.includes('AMOUNT OVERFLOW')) return msgText.maxLimit;
    if (upper.includes('FAILED TO FETCH') || upper.includes('NETWORKERROR')) return msgText.networkErr;
    return rawMessage.replace(/^\[[A-Z0-9_]+\]\s*/g, '') || t.send_err_general;
  };

  const handleSend = async () => {
    if (sendingLockRef.current || isSending) return;
    setError(null);

    if (!sender) {
      setError(t.send_err_no_wallet);
      return;
    }
    if (!isValidAddressHex(receiverTrimmed)) {
      setError(msgText.badAddr);
      return;
    }
    if (isSelfTransfer) {
      setError(msgText.selfTransfer);
      return;
    }
    if (!Number.isFinite(amountNum) || amountNum <= 0 || amountVnt <= 0) {
      setError(t.send_err_invalid);
      return;
    }
    if (amountNum > 184467440737) {
      setError(msgText.maxLimit);
      return;
    }
    if (totalNeededVnt > effectiveBalance) {
      setError(msgText.insufficient);
      return;
    }
    if (!password) {
      setError(t.password_required || 'Password cannot be empty');
      return;
    }
    if (!confirmedReview) {
      setError(msgText.approvalGate);
      return;
    }

    sendingLockRef.current = true;
    setIsSending(true);
    try {
      const exactAmountStr = /^\d+(\.\d{1,8})?$/.test(amount.trim()) ? amount.trim() : amountNum;
      const result = await api.sendTransaction(sender, receiverTrimmed, exactAmountStr, password, selectedTier);
      const effectiveFee = result.fee_vnt ?? fee;
      const effectiveCreationFee = result.creation_fee ?? creationFee;

      const txBill = {
        id: result.txid,
        sender,
        receiver: receiverTrimmed,
        amount: amountVnt,
        fee: effectiveFee + effectiveCreationFee,
        timestamp: Math.floor(Date.now() / 1000),
        height: 0,
        confirmations: 0,
        status: msgText.pendingLocal,
        status_code: 99,
        version: result.tx_version ?? txVersion,
        direction: 'OUT',
        is_local_bill: true,
      };

      const successMsg =
        result.peer_count === 0
          ? msgText.noPeersWarn
          : t.send_success.replace('{0}', String(amountNum)).replace('{1}', String(effectiveFee));

      onSuccess(successMsg, txBill);
      setReceiver('');
      setAmount('');
      setPassword('');
      setConfirmedReview(false);
      onClose();
    } catch (e: any) {
      setError(mapBackendError(e?.message || ''));
    } finally {
      sendingLockRef.current = false;
      setIsSending(false);
    }
  };

  if (!isOpen) return null;

  const totalDisplayGo = ((amountVnt + fee + creationFee) / 100_000_000).toFixed(8);
  const canSubmit =
    !isSending &&
    (!isQuantum || pqcActive) &&
    isValidAddressHex(receiverTrimmed) &&
    !isSelfTransfer &&
    amountVnt > 0 &&
    !isInsufficient &&
    password.length > 0 &&
    confirmedReview;

  return (
    <div className="fixed inset-0 z-[4000] flex items-center justify-center bg-black/75 liquid-glass p-4 text-white">
      <div
        className="w-full max-w-lg bg-bg-secondary border border-white/12 rounded-2xl overflow-hidden flex flex-col max-h-[92vh]"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-center justify-between gap-3 px-6 py-4 bg-bg-tertiary border-b border-white/8">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-accent-blue/15 border border-accent-blue/30 flex items-center justify-center text-accent-blue shrink-0">
              <Send size={18} />
            </div>
            <div>
              <h3 className="text-base font-extrabold uppercase tracking-wide text-white">
                {t.modal_send_title_new || msgText.title}
              </h3>
              <span className="text-[11px] font-mono text-text-secondary uppercase">
                {msgText.subtitle}
              </span>
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            disabled={isSending}
            className={`w-11 h-11 rounded-xl flex items-center justify-center transition-colors ${
              isSending
                ? 'text-white/20 cursor-not-allowed'
                : 'text-text-secondary hover:text-white hover:bg-white/8 cursor-pointer'
            }`}
          >
            <X size={20} />
          </button>
        </div>

        {/* Body */}
        <div className="p-6 flex flex-col gap-4 overflow-y-auto">
          <div className="p-3.5 rounded-xl bg-accent-blue/8 border border-accent-blue/20 flex items-start gap-3">
            <ShieldCheck className="text-accent-blue shrink-0 mt-0.5" size={18} />
            <p className="text-xs leading-relaxed text-text-secondary">
              {msgText.securityNote}
            </p>
          </div>

          {isQuantum && !pqcActive && (
            <div className="p-3.5 rounded-xl bg-accent-amber/12 border border-accent-amber/35 flex items-start gap-2.5 text-xs text-accent-amber">
              <AlertTriangle size={16} className="shrink-0 mt-0.5" />
              <span className="leading-relaxed">{msgText.pqcDormantBanner}</span>
            </div>
          )}

          {/* Địa chỉ nhận */}
          <div className="flex flex-col gap-1.5">
            <label className="text-[11px] font-bold uppercase tracking-wider text-text-secondary">
              {msgText.receiverLabel}
            </label>
            <input
              type="text"
              value={receiver}
              onChange={(e) => {
                setReceiver(e.target.value);
                setError(null);
              }}
              placeholder="0x..."
              disabled={isSending}
              className={`w-full min-h-[46px] bg-bg-tertiary border rounded-xl px-4 py-2.5 text-sm font-mono text-white placeholder:text-text-muted outline-none transition-colors ${
                isAddrInvalid || isSelfTransfer
                  ? 'border-accent-red focus:border-accent-red'
                  : 'border-white/12 focus:border-accent-blue'
              }`}
            />
            {isAddrInvalid && (
              <span className="text-xs text-accent-red">{msgText.badAddr}</span>
            )}
            {isSelfTransfer && (
              <span className="text-xs text-accent-red">{msgText.selfTransfer}</span>
            )}
          </div>

          {/* Số lượng */}
          <div className="flex flex-col gap-1.5">
            <div className="flex items-center justify-between gap-2">
              <label className="text-[11px] font-bold uppercase tracking-wider text-text-secondary">
                {t.amount_label_input}
              </label>
              <button
                type="button"
                onClick={handleFillMax}
                disabled={isSending || effectiveBalance <= fee + creationFee}
                className="min-h-[32px] px-2.5 rounded-lg text-xs font-bold text-accent-blue hover:bg-accent-blue/10 transition-colors cursor-pointer disabled:opacity-40"
              >
                {t.max_button} ({(effectiveBalance / 100_000_000).toLocaleString(undefined, { maximumFractionDigits: 8 })} GO)
              </button>
            </div>
            {(immatureBalance > 0 || mempoolPendingBalance > 0) && (
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono text-accent-amber/90 px-1">
                <span>{msgText.spendableLabel}: {(effectiveBalance / 100_000_000).toLocaleString(undefined, { maximumFractionDigits: 8 })} GO</span>
                <span>{msgText.lockedHint}: {((immatureBalance + mempoolPendingBalance) / 100_000_000).toLocaleString(undefined, { maximumFractionDigits: 8 })} GO</span>
              </div>
            )}
            <div className="relative">
              <input
                type="number"
                min="0"
                step="0.00000001"
                value={amount}
                onChange={(e) => {
                  setAmount(e.target.value);
                  setError(null);
                }}
                placeholder="0.00000000"
                disabled={isSending}
                className={`w-full min-h-[52px] bg-bg-tertiary border rounded-xl px-4 pr-14 py-2.5 text-xl font-mono font-bold text-white outline-none transition-colors ${
                  isInsufficient
                    ? 'border-accent-red focus:border-accent-red'
                    : 'border-white/12 focus:border-accent-blue'
                }`}
              />
              <span className="absolute right-4 top-1/2 -translate-y-1/2 text-xs font-bold text-text-muted">
                GO
              </span>
            </div>
            {isInsufficient && (
              <span className="text-xs text-accent-red">{msgText.insufficient}</span>
            )}
          </div>

          {/* Fee Tiers */}
          <div className="flex flex-col gap-1.5">
            <span className="text-[11px] font-bold uppercase tracking-wider text-text-secondary">
              {msgText.feeTierLabel}
            </span>
            <div className="grid grid-cols-3 gap-2">
              {[
                { label: msgText.tierStandard, val: activeFeeTiers.STANDARD },
                { label: msgText.tierPriority, val: activeFeeTiers.PRIORITY },
                { label: msgText.tierVip, val: activeFeeTiers.VIP },
              ].map((tier) => {
                const active = selectedTier === tier.val;
                return (
                  <button
                    key={tier.val}
                    type="button"
                    disabled={isSending}
                    onClick={() => {
                      setSelectedTier(tier.val);
                      setManuallySelected(true);
                    }}
                    className={`min-h-[44px] px-3 py-2 rounded-xl border text-xs font-bold transition-colors cursor-pointer ${
                      active
                        ? 'bg-accent-blue/15 border-accent-blue text-white'
                        : 'bg-bg-tertiary border-white/10 text-text-secondary hover:text-white'
                    }`}
                  >
                    <div>{tier.label}</div>
                    <div className="text-[11px] font-mono text-text-muted">{tier.val} VNT</div>
                  </button>
                );
              })}
            </div>
          </div>

          {/* Mật khẩu ví */}
          <div className="flex flex-col gap-1.5">
            <label className="text-[11px] font-bold uppercase tracking-wider text-text-secondary">
              {t.password_label}
            </label>
            <div className="relative">
              <Key size={16} className="absolute left-4 top-1/2 -translate-y-1/2 text-accent-amber" />
              <input
                type="password"
                value={password}
                onChange={(e) => {
                  setPassword(e.target.value);
                  setError(null);
                }}
                placeholder="••••••"
                disabled={isSending}
                className="w-full min-h-[46px] pl-11 pr-4 py-2.5 bg-bg-tertiary border border-white/12 rounded-xl text-sm font-mono text-white outline-none focus:border-accent-blue"
              />
            </div>
          </div>

          {/* Tóm tắt giao dịch */}
          <div className="p-4 rounded-xl bg-bg-tertiary border border-white/8 flex flex-col gap-2">
            <div className="flex justify-between text-xs">
              <span className="text-text-secondary">{msgText.feeLabel}:</span>
              <span className="font-mono font-bold text-accent-green">{fee} VNT</span>
            </div>
            {creationFee > 0 && (
              <div className="flex justify-between text-xs">
                <span className="text-text-secondary">{msgText.creationFeeLabel}:</span>
                <span className="font-mono font-bold text-accent-amber">{creationFee} VNT</span>
              </div>
            )}
            <div className="flex justify-between text-sm font-extrabold border-t border-white/8 pt-2">
              <span className="text-white uppercase">{t.summary_total}:</span>
              <span className="font-mono text-accent-blue tabular-nums">{totalDisplayGo} GO</span>
            </div>
          </div>

          {/* Approval Gate */}
          <label className="p-3.5 rounded-xl bg-bg-primary/70 border border-white/10 flex items-start gap-3 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={confirmedReview}
              disabled={isSending}
              onChange={(e) => setConfirmedReview(e.target.checked)}
              className="mt-0.5 w-4 h-4 accent-accent-blue cursor-pointer shrink-0"
            />
            <span className="text-xs text-text-secondary leading-relaxed">
              <CheckCircle2 size={14} className="inline mr-1 text-accent-green -mt-0.5" />
              {msgText.approvalGate}
            </span>
          </label>

          {/* Thông báo lỗi tức thì */}
          {error && (
            <div className="p-3.5 rounded-xl bg-accent-red/12 border border-accent-red/35 flex items-start gap-2.5 text-xs text-accent-red">
              <AlertTriangle size={16} className="shrink-0 mt-0.5" />
              <span>{error}</span>
            </div>
          )}
        </div>

        {/* Footer */}
        <div className="px-6 py-4 bg-bg-tertiary border-t border-white/8 grid grid-cols-2 gap-3">
          <button
            type="button"
            onClick={onClose}
            disabled={isSending}
            className="btn-pill bg-bg-secondary border border-white/12 text-white hover:bg-white/10 disabled:opacity-40"
          >
            {t.cancel_action}
          </button>
          <button
            type="button"
            onClick={handleSend}
            disabled={!canSubmit}
            className={`btn-pill ${
              !canSubmit
                ? 'bg-white/5 text-white/25 border border-white/8 cursor-not-allowed'
                : 'bg-accent-blue text-white hover:bg-blue-500'
            }`}
          >
            <Send size={15} className={isSending ? 'animate-pulse' : ''} />
            <span>{isSending ? t.processing : t.confirm_action}</span>
          </button>
        </div>
      </div>
    </div>
  );
};

export default SendModal;

/**
 * @file TransactionProgressBar.tsx
 * @brief Tiến độ xác nhận dạng Chấm V2.1 (6-Step Correct Model)
 * @tính_năng:
 *   - Hiển thị 6 điểm tròn: 1 "Đã vào khối" (xanh dương) + 5 "Khối đè lên" (cam→xanh lá→cyan)
 *   - Label "X/5 Khối đè lên" hiển thị trực quan phía trên
 *   - Lý do: Backend tính confirmations = highest - blockHeight + 1 (tính CẢ khối chứa TX)
 *     Nên cần 6 confirmations = 1 (khối chứa) + 5 (khối đè lên) để đạt Bất biến
 */

import React from 'react';
import { useLanguage } from '../../LanguageContext';

interface TransactionProgressBarProps {
  confirmations: number;
}

const OVERLAY_BLOCKS_NEEDED = 5; // Số khối ĐÈ LÊN cần thiết
const TOTAL_STEPS = 6; // 1 khối chứa TX + 5 khối đè lên

const TransactionProgressBar: React.FC<TransactionProgressBarProps> = ({ confirmations }) => {
  const { lang } = useLanguage();
  // Số khối ĐÈ LÊN đã có = confirmations - 1 (trừ đi khối chứa TX)
  const overlayBlocksDone = Math.max(0, confirmations - 1);
  const isFinalized = confirmations >= TOTAL_STEPS;

  const finalizedText =
    lang === 'en'
      ? `${OVERLAY_BLOCKS_NEEDED}/${OVERLAY_BLOCKS_NEEDED} (Finalized)`
      : lang === 'zh'
      ? `${OVERLAY_BLOCKS_NEEDED}/${OVERLAY_BLOCKS_NEEDED} (已最终确认)`
      : `${OVERLAY_BLOCKS_NEEDED}/${OVERLAY_BLOCKS_NEEDED} (Đã chốt)`;

  const confirmingText =
    lang === 'en'
      ? `${overlayBlocksDone}/${OVERLAY_BLOCKS_NEEDED} Confirmations`
      : lang === 'zh'
      ? `${overlayBlocksDone}/${OVERLAY_BLOCKS_NEEDED} 确认区块`
      : `${overlayBlocksDone}/${OVERLAY_BLOCKS_NEEDED} Khối đè lên`;

  // Logic màu sắc phẳng (Shadowless Depth) theo mô hình 6 bước
  const getDotColor = (index: number) => {
    if (index < confirmations) {
      if (index === 0) return 'bg-[#3b82f6] border-[#3b82f6]';
      if (index >= 1 && index <= 3) return 'bg-[#f97316] border-[#f97316]';
      if (index === 4) return 'bg-[#22c55e] border-[#22c55e]';
      if (index === 5) return 'bg-[#06b6d4] border-[#06b6d4]';
    }
    return 'bg-white/5 border-white/10 opacity-30';
  };

  return (
    <div className="flex flex-col gap-2 items-center min-w-[140px]">
      <div className="flex items-center gap-1">
        <span className={`text-[11px] font-bold tracking-tight ${isFinalized ? 'text-[#06b6d4]' : (confirmations > 0 ? 'text-accent-blue' : 'text-white/30')}`}>
          {isFinalized ? finalizedText : confirmingText}
        </span>
      </div>

      <div className="flex gap-1.5">
        {[0, 1, 2, 3, 4, 5].map((i) => (
          <div
            key={i}
            className={`w-3.5 h-3.5 rounded-full border-2 transition-colors duration-300 ${getDotColor(i)}`}
            title={
              i === 0
                ? lang === 'en'
                  ? 'Included in block'
                  : lang === 'zh'
                  ? '已打包进区块'
                  : 'Đã vào khối'
                : lang === 'en'
                ? `Confirmation #${i}`
                : lang === 'zh'
                ? `确认区块 #${i}`
                : `Khối đè lên #${i}`
            }
          />
        ))}
      </div>

      <div className="w-full h-[2px] bg-white/5 rounded-full mt-[-10px] z-[-1] max-w-[85%] mx-auto" />
    </div>
  );
};

export default TransactionProgressBar;

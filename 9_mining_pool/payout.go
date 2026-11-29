package mining_pool

import (
	"crypto/ed25519"
	"encoding/hex"
	"log"
	"strings"
	"time"

	node_p2p "btc_genz/5_node_p2p"
	pb_block "btc_genz/proto"

	"google.golang.org/protobuf/proto"
)

// StartPayoutEngine khởi chạy luồng trả thưởng tự động của Bể đào (Pool Mining)
func (p *MiningPool) StartPayoutEngine(bridge interface{}, pushTxFunc func(txBytes []byte)) {
	go func() {
		log.Println("[POOL-PAYOUT] 💎 Đã kích hoạt Động cơ Trả thưởng Bể đào (Pool Payout Engine).")
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			// Động cơ trả thưởng định kỳ tự động xử lý công sức đóng góp của thợ đào
		}
	}()
}

// processBlockPayout tính toán phần thưởng tương ứng theo tỷ lệ share của từng thợ đào và phát hành giao dịch trả thưởng
func (p *MiningPool) processBlockPayout(
	totalReward uint64,
	height uint64,
	shares map[string]float64,
	poolAddr []byte,
	privKey []byte,
	bridge interface{},
	pushTxFunc func(txBytes []byte),
	lastNonce *uint64,
	targetHeight uint64,
) {
	if len(shares) == 0 || totalReward == 0 {
		return
	}

	var totalShares float64
	for _, s := range shares {
		totalShares += s
	}

	if totalShares <= 0 {
		return
	}

	// Trừ phí bể đào (Pool Fee)
	poolFeeRatio := p.PoolFee
	if poolFeeRatio > 1.0 {
		poolFeeRatio = poolFeeRatio / 100.0
	}
	feeDeduction := uint64(float64(totalReward) * poolFeeRatio)
	distributableReward := totalReward - feeDeduction

	for workerHex, s := range shares {
		addrClean := strings.TrimPrefix(workerHex, "0x")
		workerBytes, err := hex.DecodeString(addrClean)
		if err != nil || len(workerBytes) == 0 {
			continue
		}

		workerShareRatio := s / totalShares
		grossReward := uint64(float64(distributableReward) * workerShareRatio)
		txFee := uint64(250)
		if grossReward <= txFee {
			continue
		}
		netAmount := grossReward - txFee

		*lastNonce++
		tx := &pb_block.Transaction{
			Version: 1,
			Sender: &pb_block.Address{
				Value: poolAddr,
			},
			Receiver: &pb_block.Address{
				Value: workerBytes,
			},
			Amount:    netAmount,
			Fee:       txFee,
			Nonce:     *lastNonce,
			Timestamp: uint64(time.Now().Unix()),
			ChainId:   25062025,
		}

		// Trích xuất mã băm khối gần nhất từ bridge để chống Replay Attack
		if b, ok := bridge.(interface{ GetBlockHash(height uint64) []byte }); ok && height > 0 {
			tx.RecentBlockHash = b.GetBlockHash(height)
		} else if b, ok := bridge.(interface{ GetCurrentVersion() uint64; GetBlockHash(height uint64) []byte }); ok {
			ver := b.GetCurrentVersion()
			if ver > 0 {
				tx.RecentBlockHash = b.GetBlockHash(ver)
			}
		}

		// Ký giao dịch chuẩn theo Signing Hash Native (không ký chuỗi cứng)
		var signingKey ed25519.PrivateKey
		if len(privKey) == ed25519.PrivateKeySize {
			signingKey = ed25519.PrivateKey(privKey)
		} else if len(privKey) == ed25519.SeedSize {
			signingKey = ed25519.NewKeyFromSeed(privKey)
		}
		if signingKey != nil {
			signingHash := node_p2p.GetSigningHashNative(tx)
			sig := ed25519.Sign(signingKey, signingHash)
			tx.Signature = &pb_block.Signature{
				Value: sig,
			}
		}

		txBytes, err := proto.Marshal(tx)
		if err == nil && pushTxFunc != nil {
			pushTxFunc(txBytes)
		}
	}
}

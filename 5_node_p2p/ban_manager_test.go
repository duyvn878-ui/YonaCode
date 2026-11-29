package node_p2p

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
)

type mockConnMultiaddrs struct {
	local  multiaddr.Multiaddr
	remote multiaddr.Multiaddr
}

func (m *mockConnMultiaddrs) LocalMultiaddr() multiaddr.Multiaddr  { return m.local }
func (m *mockConnMultiaddrs) RemoteMultiaddr() multiaddr.Multiaddr { return m.remote }

func TestBanManager_ConcurrentInterceptAndBan_NoDeadlock(t *testing.T) {
	bm := NewBanManager(t.TempDir())

	testPeerID := peer.ID("12D3KooWTestPeerID111111111111111111111111111111111")
	bm.SetStaticPeers([]StaticPeer{
		{
			ID:      testPeerID.String(),
			Address: "/ip4/192.168.1.100/tcp/18080",
		},
	})

	var wg sync.WaitGroup
	stop := make(chan struct{})

	ma, err := multiaddr.NewMultiaddr("/ip4/192.168.1.50/tcp/18080")
	if err != nil {
		t.Fatalf("Không thể tạo multiaddr: %v", err)
	}
	conn := &mockConnMultiaddrs{remote: ma}

	// 20 goroutines liên tục gọi Intercept*
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					bm.InterceptAddrDial(testPeerID, ma)
					bm.InterceptPeerDial(testPeerID)
					bm.InterceptAccept(conn)
					bm.InterceptSecured(network.DirInbound, testPeerID, conn)
				}
			}
		}(i)
	}

	// 10 goroutines liên tục gọi BanIP, BanPeer, ClearAllBans
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ip := fmt.Sprintf("10.0.0.%d", idx)
			pID := peer.ID(fmt.Sprintf("peer_%d", idx))
			for {
				select {
				case <-stop:
					return
				default:
					bm.BanIP(ip, 50*time.Millisecond)
					bm.BanPeer(pID, 50*time.Millisecond)
					if idx == 0 {
						bm.ClearAllBans()
					}
				}
			}
		}(i)
	}

	time.Sleep(1 * time.Second)
	close(stop)

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Thành công hoàn toàn không bị deadlock
	case <-time.After(5 * time.Second):
		t.Fatal("DEADLOCK DETECTED: BanManager bị treo cứng khi gọi đồng thời Intercept và Ban!")
	}
}

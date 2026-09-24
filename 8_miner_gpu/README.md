# ⚡ YonaCode GPU Miner Solver (`8_miner_gpu`)
> **NVIDIA CUDA & OpenCL Accelerated Mining Core**  
> *Low-Latency Async Hash Kernel • Hardware Health Telemetry • Stratum/RPC Compatible*

---

## 📌 Tổng quan Module (Overview)

`8_miner_gpu` cung cấp nhân tính toán băm tăng tốc phần cứng cho các dòng GPU NVIDIA (Compute Capability 6.0+) và AMD/Intel qua chuẩn Modern C++ và CUDA C++.

---

## 🚀 Đặc tính Kỹ thuật & Tối ưu hóa

1. **Khử tắc nghẽn Bus PCIe:** Dữ liệu template khối được nạp một lần vào GPU Constant Memory, các luồng CUDA tính toán song song trên Shared Memory với độ trễ dưới 2ns.
2. **Dynamic Work Batching:** Tự động điều chỉnh kích thước `gridDim` và `blockDim` dựa trên số lượng CUDA Cores thực tế của card đồ họa nhằm duy trì hiệu suất băm tối đa nhưng không làm đơ giao diện màn hình.
3. **Giám sát Phần cứng Liên tục:** Theo dõi nhiệt độ chip nhớ (VRAM Temp), công suất tiêu thụ (Watts) và tốc độ quạt (Fan RPM) theo thời gian thực.

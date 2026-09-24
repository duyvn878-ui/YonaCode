# 🏊 YonaCode Mining Pool Engine (`9_mining_pool`)
> **Stratum Protocol Pool Architecture & Automatic Payout Engine**  
> *PPLNS Distribution • Variable Difficulty (VarDiff) • Zero-Heap Share Validation*

---

## 📌 Tổng quan Module (Overview)

`9_mining_pool` là giải pháp bể đào tập trung hiệu năng cao cho mạng lưới YonaCode ($YGO$). Module giải quyết vấn đề phân tán phần thưởng cho các thợ đào nhỏ lẻ bằng cách:
1. **Quản lý Kết nối Stratum:** Hỗ trợ hàng chục nghìn thợ đào kết nối đồng thời với băng thông cực thấp.
2. **Thuật toán VarDiff Thông minh:** Tự động điều chỉnh độ khó nộp share cho từng thợ đào riêng biệt nhằm giữ chu kỳ nộp share ổn định ở mức 15-20 giây.
3. **Chống Nộp Share Lặp (Anti Double-Submit Nonce):** Bộ nhớ đệm nguyên tử ngăn chặn hoàn toàn các hành vi gian lận share hoặc replay nonce.
4. **Động cơ Trả thưởng Tự động (Payout Engine):** Tự động snapshot tỷ lệ đóng góp của từng thợ đào ngay khi giải được khối mới và phân phát phần thưởng công bằng.

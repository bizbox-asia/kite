# Tính năng của Kite

> [English](FEATURES.md) | [Tiếng Việt](FEATURES.vi.md)

Kite là nền tảng tự động hóa trình duyệt và trích xuất dữ liệu web được thiết kế cho AI agent và các quy trình tự động. Kite biến trang web thành văn bản sạch, dữ liệu có cấu trúc và các thao tác chính xác — chạy trực tiếp trên máy với cơ chế bảo mật mặc định.

---

## Tính năng hiện có (`v0.1.2`)

### Đọc hiểu & Khám phá trang web
- **Bản đồ tương tác gọn nhẹ (Accessibility Snapshot):** Lập danh sách đánh số sẵn các nút bấm, ô nhập liệu và liên kết dựa trên cây trợ năng của trang, giúp AI thao tác chính xác mà tốn rất ít token.
- **Đọc nội dung chuẩn Markdown:** Chuyển trang web nhiều quảng cáo và thanh bên thành Markdown sạch sẽ (toàn trang, phần chính hoặc chế độ bài báo), hỗ trợ phân trang cho tài liệu dài.
- **Tìm kiếm & định vị nhanh trên trang:** Tìm theo từ khóa hoặc mẫu chữ trong nội dung (`grep`) và định vị phần tử theo vai trò, nhãn hiển thị hoặc văn bản.
- **Trích xuất bảng & dữ liệu theo bộ chọn:** Tự động lấy bảng HTML thành các dòng dữ liệu hoặc thu thập danh sách, đối tượng theo CSS selector và thuộc tính.
- **Hỗ trợ khung nhúng (`iframe` cùng nguồn):** Liệt kê các khung nhúng trên trang, đọc nội dung và thao tác trực tiếp bên trong khung cùng nguồn.

### Điều khiển trình duyệt ổn định
- **Thao tác có kiểm tra độ sẵn sàng:** Tự động chờ phần tử hiển thị, ổn định vị trí và sẵn sàng nhận tương tác trước khi bấm, điền chữ, gõ phím, chọn danh sách, di chuột, cuộn hoặc kéo thả.
- **Điền biểu mẫu hàng loạt:** Điền cùng lúc nhiều ô nhập liệu, danh sách chọn và hộp kiểm trong một biểu mẫu chỉ với một lệnh.
- **Thao tác kèm xác minh kết quả (`act`):** Thực hiện hành động, kiểm tra ngay trạng thái mong đợi và trả về phần thay đổi gọn nhẹ trên trang.
- **Quản lý đa tab & điều hướng:** Tạo, liệt kê, chuyển đổi và đóng tab; hỗ trợ quay lại, tiến tới, tải lại trang và theo dõi chuyển hướng.
- **Tải tệp & kiểm soát hộp thoại:** Gửi tệp từ thư mục được cấp phép và áp dụng cơ chế chặn mặc định đối với các hộp thoại cảnh báo, xác nhận (`alert`, `confirm`, `prompt`).

### Đa phiên, Hồ sơ & Hạn chế nhận diện
- **Nhiều phiên trình duyệt độc lập:** Chạy song song nhiều phiên tách biệt, mỗi phiên giữ riêng cookie, bộ nhớ trình duyệt và cấu hình.
- **Lưu & khôi phục trạng thái đăng nhập:** Xuất cookie và bộ nhớ phiên ra tệp để khôi phục nhanh ở các lần chạy sau mà không cần đăng nhập lại.
- **Hồ sơ thiết bị & vị trí địa lý:** Cấu hình sẵn kích thước màn hình, giả lập thiết bị di động/cảm ứng, ngôn ngữ, múi giờ, tọa độ địa lý và proxy riêng cho từng hồ sơ.
- **Giảm dấu vết tự động & phát hiện xác minh:** Hạn chế dấu hiệu tự động hóa, kiểm tra nguy cơ rò rỉ thông số thiết bị/IP (như WebRTC) và phát hiện sớm các cổng xác minh con người (CAPTCHA / anti-bot).

### Mạng, Hình ảnh & Đo hiệu năng
- **Chụp ảnh, xuất PDF & quay màn hình:** Chụp ảnh vùng hiển thị hoặc toàn bộ trang dài, xuất trang sang PDF hoặc quay lại video quá trình thao tác.
- **Chặn tài nguyên & giả lập mạng:** Chặn ảnh/tài nguyên nặng để tăng tốc tải trang, hoặc giả lập phản hồi mạng phục vụ kiểm thử.
- **Theo dõi mạng, lỗi & xuất HAR:** Kiểm tra các yêu cầu HTTP/WebSocket, nhật ký console, lỗi trang web và xuất toàn bộ lịch sử mạng ra tệp chuẩn `HAR`.
- **Quản lý tải xuống & đánh giá tốc độ:** Kiểm soát tệp tải về trong thư mục cho phép, đo các chỉ số `Core Web Vitals` (`LCP`, `CLS`, `INP`, `TTFB`), ghi vết hiệu năng và chạy kiểm tra `Lighthouse`.

### Bảo mật & Vận hành an toàn
- **Tự động che thông tin nhạy cảm:** Ẩn mật khẩu, token xác thực, cookie và API key khỏi nhật ký mạng, thông báo lỗi, tệp HAR xuất ra và thông tin hồ sơ.
- **Giới hạn vùng tệp & chống truy cập nội bộ (SSRF):** Khóa toàn bộ thao tác đọc/ghi tệp trong thư mục làm việc chỉ định, tắt tải xuống ngoài ý muốn theo mặc định và chặn điều hướng tới địa chỉ mạng nội bộ.
- **Kiểm tra môi trường (`doctor`):** Tự rà soát trình duyệt, quyền thực thi và cấu hình trước khi vận hành.

---

## Roadmap (Đang phát triển)

### Dữ liệu có cấu trúc & Ánh xạ thông minh
- [ ] **Ép kiểu & chuẩn hóa dữ liệu tự động:** Chuyển dữ liệu thô thành số, giá tiền kèm mã tiền tệ (ISO), giá trị đúng/sai, ngày chuẩn ISO và đường dẫn tuyệt đối ([#80](https://github.com/bizbox-asia/kite/issues/80))
- [ ] **Thu thập Metadata chuẩn của trang:** Tự động trích xuất `JSON-LD`, `OpenGraph`, `Twitter Cards`, `Microdata` và các liên kết chuẩn (`canonical`, `feed`, phân trang) ([#80](https://github.com/bizbox-asia/kite/issues/80))
- [ ] **Bảng phức tạp, bảng thông số & chẩn đoán thiếu dữ liệu:** Xử lý ô gộp dòng/cột (`colspan`/`rowspan`), bảng lồng nhau, cặp tên–giá trị (`<dl>`), tự nhận diện thẻ lặp lại và báo cáo chi tiết trường bị thiếu/ẩn ([#82](https://github.com/bizbox-asia/kite/issues/82))
- [ ] **Tự động ánh xạ trường & gợi ý cấu trúc:** Tự tìm các trường phổ biến (`title`, `price`, `rating`, `author`, `sku`...) kèm điểm tin cậy và đề xuất sẵn mẫu trích xuất cho danh sách lặp lại ([#83](https://github.com/bizbox-asia/kite/issues/83))
- [ ] **Mở trang & lấy dữ liệu trong một lượt:** Kết hợp mở liên kết với trả về ngay Markdown, metadata, bảng biểu và nút trang tiếp theo trong một lần gọi ([#84](https://github.com/bizbox-asia/kite/issues/84))
- [ ] **Kiểm tra định dạng, khử trùng lặp & chờ danh sách tải xong:** Lọc ký tự rác vô hình, loại bỏ dòng trùng lặp, chờ danh sách động tải đủ số lượng và kiểm tra kết quả theo `JSON Schema` ([#85](https://github.com/bizbox-asia/kite/issues/85))
- [ ] **Tự lật trang, dữ liệu SPA & xuất CSV/JSONL:** Tự động đi qua nhiều trang, đọc xuyên `Shadow DOM` và `iframe` khác nguồn, lấy dữ liệu ngầm của web hiện đại (SPA/XHR JSON) và xuất tệp `CSV`/`JSONL` an toàn ([#86](https://github.com/bizbox-asia/kite/issues/86))
- [ ] **Chấm điểm bài báo thông minh & tái sử dụng mẫu:** Lọc chính xác khối nội dung bài viết, gắn ref để bấm trực tiếp từ dòng dữ liệu vừa lấy, xuất bảng gọn và lưu mẫu dùng lại ([#87](https://github.com/bizbox-asia/kite/issues/87))

### Độ ổn định, Hiệu năng & Giao thức
- [ ] **Quy tắc cho khung nhúng, Proxy bền bỉ & dọn tiến trình sạch:** Áp dụng chặn/lọc mạng cho cả `iframe` khác nguồn và worker, giữ kết nối proxy dài ổn định và tắt gọn toàn bộ tiến trình con khi đóng ([#72](https://github.com/bizbox-asia/kite/issues/72), [#77](https://github.com/bizbox-asia/kite/issues/77))
- [ ] **Che kín dữ liệu bí mật & giữ nguyên tệp nhị phân:** Bịt các điểm rò rỉ còn sót, không làm hỏng tệp ảnh/PDF nhị phân và khóa chặt đường dẫn khi nạp trạng thái hoặc chạy kiểm tra ([#73](https://github.com/bizbox-asia/kite/issues/73))
- [ ] **An toàn khi chạy đồng thời & kiểm tra tham số chặt chẽ:** Tránh xung đột khi nhiều lệnh chạy song song kèm khôi phục lỗi đột ngột và báo lỗi gõ nhầm trong tham số lồng nhau ([#74](https://github.com/bizbox-asia/kite/issues/74))
- [ ] **Chạy chuỗi thao tác gộp & kiểm soát dung lượng:** Thực thi nhiều bước tương tác trong một lệnh, rút gọn phản hồi thừa và đồng bộ tùy chọn lưu tệp/phân trang cho mọi công cụ đọc ([#75](https://github.com/bizbox-asia/kite/issues/75), [#81](https://github.com/bizbox-asia/kite/issues/81))
- [ ] **Tách biệt xóa nhật ký & đối chiếu thay đổi ổn định:** Xóa riêng nhật ký console hoặc mạng mà không mất dữ liệu luồng khác và cải thiện so sánh thay đổi trang ([#76](https://github.com/bizbox-asia/kite/issues/76))
- [ ] **Tăng tốc so sánh trang lớn & giả lập mạng đầy đủ:** Tối ưu thuật toán đối chiếu trang dài và hỗ trợ trả về dữ liệu nhị phân hoặc ghi đè tiêu đề/nội dung yêu cầu mạng ([#78](https://github.com/bizbox-asia/kite/issues/78))
- [ ] **Hỗ trợ `MCP Resources` & `OutputSchema`:** Cho phép AI client đọc trực tiếp ảnh chụp, PDF và tệp xuất ra qua giao thức chuẩn và công bố cấu trúc đầu ra rõ ràng ([#79](https://github.com/bizbox-asia/kite/issues/79))

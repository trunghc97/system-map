# system-map

Bản đồ hệ thống và kho tri thức cho AI agent. Một chương trình Go cho ba vai trò:

| Vai trò | Lệnh | Việc làm |
| --- | --- | --- |
| Máy dev | `serve` | MCP server qua stdio: tìm repo, biết đang đứng ở workspace nào |
| Team | `init`, `validate`, `push` | Soạn, kiểm tra và tự import kho của mình |
| Tập đoàn | `hub` | Gom kho mọi team, MCP qua HTTP, tìm kiếm, hỏi đáp bằng LLM |

## Build

    go build -mod=vendor -o system-map .        # thư viện đã kèm sẵn, không cần mạng
    go test -mod=vendor ./...

`go.mod` có các dòng `replace` trỏ `golang.org/x/*` về bản chính thức trên GitHub.
Nếu mạng nội bộ có Go proxy thì có thể xóa các dòng đó rồi chạy `go mod tidy`.

## Thử trong 2 phút, chưa cần server

    cat > thu.yaml <<'YAML'
    packs: [examples/identity, examples/channels]
    workspace_roots: [~/work]
    YAML
    ./system-map serve -config thu.yaml

Khai báo cho harness (Claude Code, Cursor, Kiro, Gemini CLI... dùng cùng dạng này):

    { "mcpServers": { "system-map": { "command": "system-map", "args": ["serve"] } } }

## Team tự import

    system-map init -team identity -scan ~/work/identity ./knowledge-identity
    # điền các chỗ TODO, thêm tài liệu .md vào docs/
    system-map scan -code ~/work/identity ./knowledge-identity     # đề xuất API còn thiếu
    system-map validate ./knowledge-identity
    system-map push -config hub-client.yaml ./knowledge-identity

Nên để `validate` chạy ở mọi MR và `push` chạy trong CI sau khi merge, token đặt ở biến bí mật của CI.

    knowledge-identity/
      team.yaml          tên team, visibility, link nguồn
      catalog/*.yaml     mỗi repo một file, định dạng Backstage
      docs/**/*.md       tài liệu nghiệp vụ, API, FE

Mỗi lần push thay toàn bộ kho của team. Server từ chối khi: thiếu mô tả, owner hoặc từ khóa; có dấu hiệu chứa bí mật;
repo đã thuộc team khác. Bản cũ giữ nguyên khi bị từ chối.

## Quét quan hệ API từ code

`scan` đọc code đã clone, so với khai báo trong kho rồi in đề xuất. Lệnh không sửa kho, không gửi mã nguồn đi đâu và không dùng LLM.

    system-map scan -code THƯ_MỤC_CODE THƯ_MỤC_KHO

| Dấu | Nghĩa |
| --- | --- |
| `+` | Thấy trong code nhưng chưa khai; xem lại rồi thêm vào catalog |
| `-` | Đã khai nhưng không thấy trong code; hỏi người giữ repo, đừng xóa ngay |
| `?` | Tên trùng ở nhiều team hoặc không khớp service nào; người chọn |

Nhận ra: `@FeignClient`, địa chỉ `http://ten-service` hoặc `lb://ten-service` trong code và cấu hình, địa chỉ Kubernetes, biến môi trường dạng `TEN_SERVICE_URL`, và file OpenAPI.
**Không nhận ra:** địa chỉ ghép lúc chạy, địa chỉ nằm ở config server, Kafka và event, tên đặt khác hẳn tên service.
Bỏ qua code test, thư mục build và dòng chú thích.

Cần khai `hub.url` hoặc `packs` trong cấu hình để có danh mục của team khác; nếu không, lời gọi chéo team sẽ hiện là chưa khớp.

## Hai tầng: team và hệ thống

Mặc định chỉ cần một hub chung. Team có tài liệu không được rời khỏi team thì chạy thêm hub riêng, và ghi vào `team.yaml`:

    docs: internal

- `push` khi đó chỉ gửi danh mục (repo, API, quan hệ), không gửi nội dung `docs/`. Hub chung cũng xóa bản kho liền trước của team, vì bản đó có thể còn tài liệu.
- Đẩy lên hub riêng của team thì thêm `-with-docs`: `system-map push -with-docs -config hub-team.yaml ./knowledge-risk`. Đừng dùng cờ này với hub chung.
- Mô tả và từ khóa trong danh mục vẫn được gửi, nên không ghi thông tin nhạy cảm ở đó.
- Muốn team khác thấy danh mục thì để `visibility: group`. Để `restricted` thì cả danh mục cũng bị ẩn, và người không có quyền sẽ không được báo là đang thiếu.

Khi chỉ có dữ liệu của một team, các tool tổng quan, tìm repo, quan hệ và tìm tài liệu trả thêm `warning`, nhắc agent hỏi system-map hệ thống.
Hub của một cụm nhiều team thì khai `scope: team` trong cấu hình để có cảnh báo này; máy dev nối vào hub đó cũng khai như vậy.

## Quyền

- `visibility: group`: mọi token có `read: ["*"]` đọc được.
- `visibility: restricted`: chỉ token ghi rõ tên team trong `read`.
- Quyền đọc áp dụng cho mọi tool, tìm kiếm và cả nguồn đưa vào LLM.
- Máy dev chỉ tải catalog. Tài liệu ở lại hub.

## Giới hạn của bản 0.1

- Đăng nhập bằng token tĩnh khai báo trong file; chưa có SSO, đổi token phải khởi động lại hub.
- Tìm kiếm theo từ khóa (BM25, có bỏ dấu tiếng Việt), chưa có tìm theo nghĩa.
- Một tiến trình hub, dữ liệu là file trong `data_dir`; chưa chạy nhiều bản song song.
- Chưa giới hạn số lượt hỏi LLM theo người dùng.
- Kiểm tra bí mật bằng mẫu đơn giản, không thay công cụ quét chuyên dụng.
- MCP chỉ dẫn đường, không chặn agent sửa nhầm repo.

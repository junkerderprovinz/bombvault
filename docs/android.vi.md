# Ứng dụng Android

Ứng dụng Android đưa mọi máy chủ BombVault trong nhóm của bạn lên điện thoại. Khi mở, ứng dụng hiện danh sách máy chủ, phía trên là nhật ký hoạt động của tất cả các máy, gồm đúng những dòng mà Tổng quan hiển thị, và chạm vào máy chủ nào thì giao diện điện thoại của máy chủ đó sẽ mở ra. Bản thân ứng dụng không sao lưu gì cả.

![Màn hình bắt đầu của ứng dụng: nhật ký hoạt động của mọi máy chủ ở trên cùng, rồi đến danh sách máy chủ.](assets/screenshots/android/start-dark.png#only-dark)
![Màn hình bắt đầu của ứng dụng: nhật ký hoạt động của mọi máy chủ ở trên cùng, rồi đến danh sách máy chủ.](assets/screenshots/android/start-light.png#only-light)

## Tải ứng dụng {#install}

- **Cài đặt, Ứng dụng:** thẻ của ứng dụng Android cung cấp APK của bản phát hành mà máy chủ của bạn đang chạy, kèm một mã QR để quét từ điện thoại, và liên kết tới mục F-Droid.
- **APK:** mỗi bản phát hành đều có `bombvault-android.apk` trên trang phát hành của nó, và [liên kết này](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) luôn tải về bản dựng mới nhất. Cần Android 10 trở lên, và Android sẽ hỏi một lần xem ứng dụng bạn dùng để mở tệp có được phép cài đặt ứng dụng hay không.
- **Google Play:** [BombVault trên Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Ứng dụng được ký bằng cùng khóa với APK, nên bản này cài đè lên bản kia được.
- **F-Droid:** [BombVault trên F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid tự build ứng dụng từ mã nguồn và ký bằng khóa riêng, nên bản phát hành mới đến đó muộn hơn vài ngày. Để chuyển giữa ứng dụng từ F-Droid và APK, hãy gỡ cài đặt bản còn lại trước.

Hãy ghép nối ứng dụng với các máy chủ phiên bản 9.7.0 trở lên. Một máy chủ chạy phiên bản cũ hơn vẫn có thể ở trong cùng nhóm, nhưng nó hiển thị điện thoại như một phiên bản bình thường, và ứng dụng chỉ đọc được hoạt động của máy chủ đó sau khi đăng nhập.

## Ghép nối bằng mã QR {#pairing}

1. Trên bất kỳ máy chủ nào trong nhóm, mở **Cài đặt, Ghép nối** và chọn **Hiện cụm từ**. Mười hai từ hiện ra, bên cạnh là một mã QR.
2. Trong ứng dụng, chạm vào **Quét mã QR** và hướng điện thoại vào mã. Bạn cũng có thể dán hoặc gõ các từ.
3. Ứng dụng liệt kê các máy chủ của nhóm đó trước khi lưu bất cứ thứ gì. **Thêm tất cả** sẽ thêm toàn bộ.
4. Sau đó điện thoại chờ trong thẻ **Đang chờ duyệt** ở **Cài đặt, Ghép nối** trên các máy chủ của nhóm. Bấm **Duyệt** trên một máy chủ trong số đó, ứng dụng sẽ hiện các máy chủ là **Đã kết nối**. Chỉ riêng các từ thì không cho thiết bị mới nào vào, xem [Ghép nối các phiên bản](offsite-recovery.md#pairing).

Sau đó điện thoại gia nhập nhóm như một phiên bản khác. Nó đọc những gì đang chạy trên từng máy chủ qua nhóm mà không cần đăng nhập: ở nhà thì kết nối trực tiếp, khi ra ngoài thì qua relay. Cách nhóm hoạt động được mô tả trong [Ghép nối các phiên bản](offsite-recovery.md#pairing).

Ứng dụng gia nhập nhóm qua relay, kể cả khi ở nhà. Nếu phiên bản của bạn đang để **Không dùng relay**, hãy chọn một relay trong **Cài đặt, Ghép nối** trước khi quét mã.

## Khi ở xa nhà {#away}

Ứng dụng thử máy chủ ở địa chỉ riêng của nó trước. Khi địa chỉ đó không trả lời, chẳng hạn trên mạng di động, ứng dụng mở giao diện của máy chủ qua relay của nhóm. Một máy chủ của nhóm mà ứng dụng chưa biết địa chỉ cũng được mở theo cách này. Nếu cả địa chỉ lẫn relay đều không trả lời, màn hình chính báo điều đó trên thẻ của máy chủ.

Qua relay, trang chạm tới những gì một điện thoại đã ghép nối chạm tới ở nhà, như mô tả bên dưới. Đăng nhập bằng mật khẩu và lưu tệp chỉ hoạt động ở địa chỉ riêng của máy chủ. Thanh tiến trình cập nhật mỗi hai giây thay vì liên tục. Các tệp của giao diện được giữ lại trên điện thoại sau lần truy cập đầu, nên những lần sau tải nhanh hơn. Máy chủ cũ hơn 10.0.0 chỉ mở được ở địa chỉ riêng của nó.

Ứng dụng chỉ nhận một phản hồi khi máy chủ đã ký nó bằng khóa mà ứng dụng đã ghim lần đầu gặp máy chủ đó. Nếu sau này máy chủ phản hồi bằng khóa khác, màn hình chính hiển thị dấu vân tay của khóa mới, và trang chỉ mở sau khi bạn tin cậy khóa đó.

## Chuyển máy chủ {#switch}

Khi một máy chủ đang mở, đầu trang Tổng quan của nó hiển thị tên máy chủ, với một mũi tên quay lại phía trước. Mũi tên dẫn về tổng quan của ứng dụng, tức màn hình chính, nơi liệt kê mọi máy chủ mà ứng dụng biết kèm trạng thái: **Đã kết nối**, **Chưa kết nối**, **Cần đăng nhập** hoặc **Kiểm tra chứng chỉ**. Một máy chủ của nhóm không phản hồi sẽ hiện **Không hoạt động**, màu xám, kèm thời điểm nhóm thấy nó lần cuối, còn máy chủ mà ứng dụng chưa nhận được tin gì sẽ hiện **Đang kiểm tra**. Mỗi lần kết nối, ứng dụng đọc danh sách của nhóm từ một trong các phiên bản của nhóm, nên danh sách có cả phiên bản mà ứng dụng chưa từng gặp qua relay, chẳng hạn một phiên bản đang tắt lúc điện thoại ghép nối. Chạm vào máy chủ khác ở đó để mở nó, trực tiếp khi ở nhà và qua relay trong các trường hợp còn lại.

## Đăng nhập trên điện thoại đã ghép nối {#sign-in}

Một điện thoại đã ghép nối với nhóm của bạn mở từng máy chủ của nhóm với trạng thái đã đăng nhập sẵn. Trước khi tải một trang, nó xin máy chủ đó một phiên qua nhóm, và máy chủ chỉ trao phiên cho một thành viên là điện thoại.

Một điện thoại đã ghép nối không nhận được mọi thứ mà mật khẩu mang lại. Phiên của nó chỉ chạm tới một danh sách cố định những gì ứng dụng hiển thị: Tổng quan, các lần chạy và nhật ký hoạt động, các bản sao lưu để xem, bắt đầu, kiểm tra và khôi phục, các bất thường, việc kiểm tra cập nhật và trang Phiên bản để xem, không kèm kho đã nhận và nguồn kéo của các thành viên. Trên trang sao lưu và trang mục, nó còn có thể đưa một mục vào lịch hoặc bỏ ra khỏi lịch, từ chối mục đó, gắn thẻ cho một bản sao lưu, xóa các ảnh chụp còn sót của một cây ZFS và tìm các mục trong kho sao lưu. Việc thêm mục vẫn làm trên giao diện web, vì mục mới được chọn từ các thư mục của máy chủ. Các đích sao lưu, máy chủ ZFS và lệnh được trả về với địa chỉ, thông tin đăng nhập và bí mật đã bị lược bỏ.

Một lần khôi phục thay thế bản gốc sẽ sao lưu trạng thái hiện tại trước: một container, một VM, một bộ thư mục, cả một stack Compose cùng thư mục dự án của nó, một plugin flash (flash được sao lưu) và một bản dump cơ sở dữ liệu nhập vào cơ sở dữ liệu đang chạy (container được sao lưu). Nếu lần sao lưu đó thất bại, sẽ không có gì bị thay thế. Một lần khôi phục vào thư mục, và một bản dump cơ sở dữ liệu lưu vào thư mục, sẽ vào một thư mục mới bên trong thư mục khôi phục đặt ở **Cài đặt, Khôi phục**, và cửa sổ không đưa ra thư mục nào khác.

Trong **Nguồn khác**, **Từ thư mục sao lưu cũ** mở kho của một phiên bản khác bằng khóa hoặc bộ khôi phục của nó. Một kho trên mạng được mở bằng thông tin đăng nhập bạn nhập vào, chỉ dùng cho phiên đó và không bao giờ được gửi trả lại. Một thư mục trên máy chủ chỉ mở được từ bên trong thư mục khôi phục, và mọi mục đều trở về dưới dạng tệp trong một thư mục mới ở đó: điện thoại không tạo lại container hay VM. **Nhập từ plugin Appdata.Backup** và **Tác vụ từ Duplicati, Duplicacy hoặc Borg** cần đăng nhập ngay tại máy chủ, vì chúng đọc thư mục ở bất kỳ đâu trên máy chủ hoặc tạo đích sao lưu và thông tin đăng nhập.

Một bất thường được xác nhận hoặc đánh dấu là đã lường trước trên điện thoại vẫn giữ các bản sao lưu cũ mà nó đang giữ, cho đến khi có người đăng nhập bằng mật khẩu và chọn **Ngừng giữ các bản sao lưu cũ** trong các phát hiện đã đóng. Khóa, bộ khôi phục, bản gửi khóa, cài đặt và việc xóa bản sao lưu vẫn cần đăng nhập ngay tại máy chủ, còn mọi thứ khác đều trả lời rằng cần đăng nhập đó. Qua relay, danh sách này vẫn áp dụng, kể cả trên máy chủ không có mật khẩu.

Mọi điện thoại mà nhóm đã cho vào đều tự đăng nhập, và không có công tắc nào cho việc này. Việc đặt lại mật khẩu đăng xuất mọi điện thoại, rồi các điện thoại tự đăng nhập lại. Để giữ một điện thoại ở ngoài, hãy xóa nó trên trang Phiên bản.

## Chứng chỉ {#certificates}

Chứng chỉ tự ký được tin cậy một lần theo dấu vân tay SHA-256 của nó. Nếu sau này máy chủ đưa ra một chứng chỉ khác, ứng dụng sẽ cảnh báo bạn và chỉ mở máy chủ sau khi bạn tin cậy chứng chỉ mới.

## Điện thoại trên trang Phiên bản {#instances}

Điện thoại có thẻ riêng trên trang Phiên bản của mọi máy chủ trong nhóm, được đánh dấu là ứng dụng Android và mang tên bạn đặt cho điện thoại. Thẻ này không có bảng điểm vì điện thoại không sao lưu gì. **Xóa** gỡ nó khỏi trang và kết thúc phiên của nó ngay lập tức, giống như khi tắt **Truy vấn phiên bản này** trong **Giám sát** ở phần chi tiết của nó. Điện thoại vẫn biết các từ, nên nó xuất hiện lại khi ứng dụng của nó mở ra, nhưng ở trạng thái tắt, và không nhận được phiên nào cho đến khi có người bật nó lên. Với điện thoại bị mất, hãy xóa thẻ của nó trên mọi máy chủ, hoặc cho từng phiên bản chọn **Rời nhóm** rồi ghép nối lại bằng các từ mới.

Điện thoại đã ghép nối trước 10.0.0 sẽ bắt đầu ký các lệnh gọi của mình ở lần truy cập đầu tiên sau khi cập nhật, và mỗi máy chủ giữ khóa đầu tiên nhận được cho điện thoại đó. Nếu một người khác biết các từ của nhóm đến trước khi điện thoại đang ngoại tuyến, máy chủ đó sẽ từ chối điện thoại kể từ lúc ấy, và ứng dụng không còn mở được nó qua relay. Để khắc phục, hãy đăng nhập vào máy chủ đó bằng trình duyệt, chọn **Quên khóa** trên thẻ của điện thoại ở trang Phiên bản rồi chọn **Xác nhận quên**, sau đó mở lại ứng dụng. Máy chủ sẽ lấy khóa riêng của điện thoại ở lệnh gọi tiếp theo. Nếu điện thoại lại bị từ chối, nghĩa là người khác có các từ: hãy cho từng phiên bản chọn **Rời nhóm** rồi ghép nối lại bằng các từ mới, như với điện thoại bị mất.

## Node {#nodes}

[Node](nodes.md) được chăm sóc trong giao diện web. Phiên của một điện thoại đã ghép nối không tới được chúng, nên ứng dụng không hiện thẻ node trên trang Phiên bản, không có thẻ **Node** trên Tổng quan và không có phần node nào dưới **Bản sao lưu**, còn **Hiện cụm từ** trong cửa sổ **Thêm** trả lời rằng cần đăng nhập ngay tại máy chủ. Hãy mở máy chủ trong trình duyệt và đăng nhập bằng mật khẩu để thêm node, đổi nơi gửi bản sao lưu của nó hoặc khôi phục một mục của nó.

## Cài đặt {#settings}

Biểu tượng bánh răng cạnh dấu cộng mở phần cài đặt của ứng dụng:

- ngôn ngữ, và tên mà điện thoại hiển thị trên trang Phiên bản (để trống thì dùng tên mẫu điện thoại),
- giao diện, theo máy chủ đầu tiên trong danh sách cho đến khi bạn tự chọn, còn hiệu ứng chuyển động có cài đặt riêng,
- thẻ Phiên bản, cho biết cửa hàng mà bản cập nhật đến từ đó (Google Play, F-Droid hoặc GitHub Releases) và mở ghi chú của phiên bản này trong **Có gì mới**, cùng thẻ Thành phần,
- một bản báo cáo để sao chép khi báo lỗi. Nó không chứa địa chỉ, tên hay cụm từ nào,
- thẻ Giới thiệu kèm chính sách quyền riêng tư,
- **Xóa tất cả máy chủ**, xóa mọi máy chủ khỏi ứng dụng và rời nhóm. Mỗi máy chủ mà điện thoại còn kết nối được sẽ gỡ điện thoại khỏi trang Phiên bản của nó.

## Tải xuống và tải lên {#files}

Phiên của một điện thoại đã ghép nối chỉ lưu một loại tệp: bản dump cơ sở dữ liệu được tải về thư mục Tải xuống của điện thoại khi ứng dụng mở máy chủ ở địa chỉ riêng của nó. Với mọi thứ khác, trước tiên hãy đăng nhập bằng mật khẩu ở địa chỉ riêng của máy chủ. Khi đã đăng nhập như vậy, các bản xuất, bộ khôi phục và tệp ZIP của flash được lưu vào thư mục Tải xuống của điện thoại, giống như khi tải từ trình duyệt, và nhập cài đặt sẽ mở trình chọn tệp của điện thoại. Qua relay, không có tệp nào được lưu.

## Trên màn hình cảm ứng {#touch}

Ngón tay không thể di chuột qua thứ gì, nên một điều khiển sẽ tối đi khi đang được giữ, và nút có logo thương hiệu sẽ sáng lên bằng màu của thương hiệu đó cho đến khi nhấc ngón tay. Nhấn giữ một nút được tính là một lần chạm chậm và không mở menu liên kết. Chạm vào một nút bị làm mờ sẽ hiện lý do nó bị mờ, cho đến khi bạn chạm vào chỗ khác.

## Dùng trong trình duyệt {#browser}

Chrome và Edge có thể cài giao diện web của BombVault thành một ứng dụng chạy trong cửa sổ riêng, trên điện thoại cũng như trên máy tính. Không có gì được lưu vào bộ nhớ đệm, nên bản cập nhật hiện ra ngay.

## Quyền riêng tư {#privacy}

Ứng dụng không có tài khoản, không có quảng cáo, không có phân tích sử dụng, và không chạy gì ở chế độ nền. [Chính sách quyền riêng tư](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) của ứng dụng liệt kê những gì nó lưu và những gì nó gửi đi đâu.

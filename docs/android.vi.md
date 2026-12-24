# Ứng dụng Android

Ứng dụng Android làm hai việc, và bạn có thể dùng một hoặc cả hai. Nó sao lưu chính điện thoại cùng các ứng dụng và thư mục, và nó điều khiển các bản cài đặt BombVault trong nhóm của bạn. Khi mở lần đầu, nó hỏi bạn muốn gì: **Sao lưu điện thoại này**, **Điều khiển một bản cài đặt** hay cả hai. Việc còn lại bạn có thể thêm sau trong phần cài đặt.

Ở dưới cùng là các thẻ **Tổng quan**, **Sao lưu**, **Khôi phục**, **Lịch sử** và **Bản cài đặt**. Phần tổng quan cho thấy bản sao lưu gần nhất và lần kế tiếp, tình trạng các bản cài đặt của bạn, và trong **Cần bạn xem qua** là những gì còn phải làm, chẳng hạn một khóa khôi phục bạn chưa ghi lại.

## Tải ứng dụng {#install}

- **Cài đặt, Ứng dụng:** thẻ của ứng dụng Android cung cấp APK của bản phát hành mà máy chủ của bạn đang chạy, kèm một mã QR để quét từ điện thoại, và liên kết tới mục F-Droid.
- **APK:** mỗi bản phát hành đều có `bombvault-android.apk` trên trang phát hành của nó, và [liên kết này](https://github.com/junkerderprovinz/bombvault/releases/latest/download/bombvault-android.apk) luôn tải về bản dựng mới nhất. Cần Android 10 trở lên, và Android sẽ hỏi một lần xem ứng dụng bạn dùng để mở tệp có được phép cài đặt ứng dụng hay không.
- **Google Play:** [BombVault trên Google Play](https://play.google.com/store/apps/details?id=bombvault.halleluja.design). Ứng dụng được ký bằng cùng khóa với APK, nên bản này cài đè lên bản kia được.
- **F-Droid:** [BombVault trên F-Droid](https://f-droid.org/packages/bombvault.halleluja.design/). F-Droid tự build ứng dụng từ mã nguồn và ký bằng khóa riêng, nên bản phát hành mới đến đó muộn hơn vài ngày. Để chuyển giữa ứng dụng từ F-Droid và APK, hãy gỡ cài đặt bản còn lại trước.

Hãy ghép nối ứng dụng với các máy chủ phiên bản 9.7.0 trở lên. Một máy chủ chạy phiên bản cũ hơn vẫn có thể ở trong cùng nhóm, nhưng nó hiển thị điện thoại như một phiên bản bình thường.

## BombVault trên điện thoại {#phone}

BombVault chạy ngay trên điện thoại và không cần máy chủ cho việc này. Điện thoại cần có bộ xử lý ARM 64 bit. restic và rclone đi kèm với ứng dụng, và mọi bản sao lưu đều được mã hóa.

Khi BombVault đang chạy, bạn thấy một thông báo giúp Android không đóng nó. Sau khi điện thoại khởi động lại, nó tự chạy lại. Android hỏi một lần xem ứng dụng có được gửi thông báo không.

### Nơi lưu trữ {#storage}

Bạn chọn nơi này trong **Cài đặt, Nơi lưu trữ**:

- **Trên điện thoại này:** một thư mục trong bộ nhớ điện thoại, trên thẻ SD hoặc trên USB.
- **Trên mạng:** SMB, SFTP hoặc WebDAV.
- **Trên đám mây:** Google Drive, OneDrive, Dropbox và các dịch vụ khác đăng nhập trong trình duyệt, các dịch vụ như MEGA và Proton Drive với thông tin đăng nhập của bạn, các dịch vụ khác với khóa API hoặc token từ tài khoản của bạn, và Nextcloud, ownCloud, OpenCloud, OxiCloud hoặc Seafile trên máy chủ của chính bạn. Nếu tài khoản của bạn dùng xác thực hai bước, bạn cũng có thể nhập mã cho MEGA, Proton Drive, iCloud Drive và Internxt.
- **Lưu trữ đối tượng:** Amazon S3, Backblaze B2, Azure Blob Storage, OpenStack Swift và nhiều dịch vụ khác, cùng **S3 tùy chỉnh** cho mọi dịch vụ khác hoạt động giống S3.

BombVault thử kết nối trước khi lưu bất cứ thứ gì, nên địa chỉ hay mật khẩu sai sẽ lộ ra ngay. Khi sắp hết chỗ, phần tổng quan sẽ báo và **Dọn chỗ trống** liệt kê các bản sao lưu bạn có thể xóa. Các bản sao lưu được bảo vệ và bản mới nhất luôn được giữ lại.

### Ứng dụng, thư mục và kế hoạch {#plans}

Trong **Sao lưu** bạn chọn ứng dụng và thư mục, và những gì khác trên điện thoại được sao lưu cùng: các mạng Wi-Fi đã lưu, tin nhắn SMS, nhật ký cuộc gọi và danh bạ. Kế hoạch chính sao lưu mọi thứ theo lịch bạn đặt. Nếu muốn, nó chờ đến khi có Wi-Fi, khi cắm sạc hoặc khi đủ pin. Bạn có thể thêm kế hoạch riêng cho ứng dụng, thư mục hoặc điện thoại, và một kế hoạch xóa bản sao lưu của những ứng dụng bạn đã gỡ từ lâu. Ô **Sao lưu ngay** trong cài đặt nhanh bắt đầu sao lưu mà không cần mở ứng dụng.

Khi có root, quyền của từng ứng dụng cũng được sao lưu. Chạm vào một ứng dụng trong danh sách nếu bạn muốn bỏ qua quyền của nó. Các ứng dụng có sẵn trên điện thoại không được sao lưu. BombVault cũng bỏ qua chính nó, còn cài đặt của nó tự đi kèm bản sao lưu.

Tin nhắn SMS, nhật ký cuộc gọi và danh bạ cũng cần root, vì ứng dụng không xin Android quyền nào trong số này. Tin nhắn văn bản đã nhận và đã gửi được sao lưu, nhưng hình ảnh và các tệp đính kèm khác thì không. Các liên hệ thuộc về một tài khoản, như Google, sẽ trở lại nhờ đồng bộ của tài khoản đó, nên BombVault chỉ lấy những liên hệ chỉ có trên điện thoại. Nhóm liên hệ không được sao lưu.

Ba bản sao lưu gần nhất của mỗi ứng dụng và mọi bản sao lưu của một thư mục được giữ lại cho đến khi bạn tự chọn một con số trong kế hoạch. Trong **Lịch sử** bạn có thể viết ghi chú cho một bản sao lưu và bảo vệ nó. Bản sao lưu được bảo vệ luôn ở lại, bất kể con số là bao nhiêu.

Khi một lần sao lưu thất bại hoặc quá hạn, BombVault báo cho bạn bằng thông báo. Bạn có thể tắt từng loại thông báo trong cài đặt của ứng dụng, ở mục Giao diện. Nếu bản sao lưu của bạn được lưu vào USB hoặc thẻ nhớ chưa cắm, lần sao lưu đến hạn sẽ chờ và bắt đầu trong vòng một phút sau khi bạn cắm vào.

Khi có root, BombVault dừng ứng dụng trong lúc đọc dữ liệu của nó, để không có gì thay đổi giữa chừng. Trên Android 13 trở lên, ứng dụng giữ nguyên báo thức và các tác vụ đã lên lịch. Trên các phiên bản cũ hơn, Android giữ chúng lại cho đến khi bạn mở lại ứng dụng, nên ở đó hãy mở ứng dụng nhắn tin và đồng hồ báo thức một lần sau khi sao lưu.

### Quyền truy cập {#access}

**Cài đặt, Quyền truy cập** cho thấy BombVault được làm gì trên điện thoại:

- **Tất cả tệp:** thiếu quyền này, BombVault không thấy các thư mục của bạn. Android mở trang để bạn cấp quyền.
- **Root:** Android không cho ứng dụng nào đọc dữ liệu của ứng dụng khác, nên khi không có root thì chỉ bản thân ứng dụng được sao lưu. Khi có root, cài đặt, tài khoản và dữ liệu trò chơi đã lưu của chúng cũng đi kèm, cả các mạng Wi-Fi, tin nhắn SMS, nhật ký cuộc gọi và danh bạ nữa. Trình quản lý root hỏi bạn một lần, và trên cùng trang đó bạn có thể tắt root. Một số trình quản lý root, như APatch và KernelSU, không hỏi. Hãy cho phép BombVault trong danh sách ứng dụng của chúng trước.
- **Shizuku:** cài các ứng dụng được khôi phục mà không cần root và không hỏi bạn từng cái. Bạn tự khởi động nó sau mỗi lần điện thoại khởi động lại. Ứng dụng liệt kê các phiên bản để bạn chọn và mở phiên bản bạn chọn. Bản phát hành cuối cùng của chính [Shizuku](https://shizuku.rikka.app/download/) là vào tháng 5 năm 2025. Các bản fork vẫn được bảo trì, như [Shizuku-Next](https://github.com/rushiranpise/Shizuku-Next) và [bản của HSSkyBoy](https://github.com/HSSkyBoy/Shizuku), cũng hoạt động và hợp với các phiên bản Android mới hơn.
- **Tối ưu hóa pin:** hãy tắt nó cho BombVault, nếu không Android có thể dừng một lần sao lưu vào ban đêm.
- **Quy tắc chạy nền của điện thoại:** điện thoại của Xiaomi, OnePlus, OPPO, vivo, Huawei, Samsung và Asus có quy tắc riêng cho các ứng dụng chạy nền. Nút này đưa bạn đến đó. Hãy cho phép BombVault, nếu không một lần sao lưu theo lịch có thể không bắt đầu.

### Khóa khôi phục {#key}

Khóa gồm mười hai từ. Hãy chép chúng ra giấy trong **Cài đặt, Khóa khôi phục** và cất tờ giấy ở nơi an toàn. Nếu mất điện thoại mà không có các từ này thì không ai mở được bản sao lưu, kể cả bạn. Trước khi đánh dấu là xong, ứng dụng hỏi bạn ba trong số các từ đó.

### Khôi phục {#restore}

Trong **Khôi phục** bạn chọn một bản sao lưu và lấy lại mọi thứ, tất cả ứng dụng, tất cả thư mục hoặc từng mục riêng. Bạn quyết định phần nào của ứng dụng được lấy lại và chúng về chỗ cũ hay vào một thư mục bạn chọn. Khi không có root, Android hỏi bạn về từng ứng dụng nó cài, trừ khi Shizuku đang chạy.

Dữ liệu của một ứng dụng trở lại đúng như lúc được sao lưu, và những gì ứng dụng lưu từ đó đến nay sẽ mất. Các tệp trong thư mục dùng chung của ứng dụng, như hình ảnh của ứng dụng nhắn tin, vẫn ở lại. Mạng Wi-Fi trở lại trên Android 11 trở lên. Tin nhắn SMS, cuộc gọi và danh bạ được thêm vào những gì đang có trên điện thoại, và không có gì xuất hiện hai lần.

Nếu một ứng dụng không chạy được trên điện thoại này, BombVault cho biết trước khi bạn bắt đầu. Khi bạn cài lại một ứng dụng vẫn còn dữ liệu trong bản sao lưu, một thông báo sẽ đề nghị đưa dữ liệu đó trở lại. Việc này cần root.

Khi có root, bạn còn có thể giữ ID thiết bị của các ứng dụng. Khi đó điện thoại khởi động lại một lần ở cuối.

### Chuyển sang điện thoại mới {#move}

Cài ứng dụng trên điện thoại mới và chạm vào **Chuyển từ điện thoại cũ**. Cắm thẻ SD hoặc USB, hoặc kết nối tới nơi chứa bản sao lưu. Sau đó nhập mười hai từ của điện thoại cũ. BombVault cho thấy nó đã tìm được gì, và bạn mang theo tất cả hoặc một phần, cùng với các kế hoạch và cài đặt của mình.

## Ghép nối bằng mã QR {#pairing}

1. Trên bất kỳ máy chủ nào trong nhóm, mở **Cài đặt, Ghép nối** và chọn **Hiện cụm từ**. Mười hai từ hiện ra, bên cạnh là một mã QR.
2. Trong ứng dụng, mở **Cài đặt, Bản cài đặt** và chạm vào **Ghép nối bản cài đặt**. Chạm vào **Quét mã QR** và hướng điện thoại vào mã, hoặc dán hay gõ các từ. Lần đầu bạn mở trình quét, Android xin quyền dùng máy ảnh.
3. Sau đó điện thoại chờ trong thẻ **Đang chờ duyệt** ở **Cài đặt, Ghép nối** trên các máy chủ của nhóm. Bấm **Duyệt** trên một máy chủ trong số đó. Chỉ riêng các từ thì không cho thiết bị mới nào vào, xem [Ghép nối các phiên bản](offsite-recovery.md#pairing).

Điện thoại gia nhập nhóm như một phiên bản khác và nhận mọi máy chủ trong nhóm. Nó đọc những gì đang chạy trên từng máy chủ qua nhóm mà không cần đăng nhập: ở nhà thì kết nối trực tiếp, khi ra ngoài thì qua relay. Cách nhóm hoạt động được mô tả trong [Ghép nối các phiên bản](offsite-recovery.md#pairing).

Ứng dụng gia nhập nhóm qua relay của nhóm, kể cả khi ở nhà. Nếu relay của các phiên bản đang để **Tự host**, hãy quét mã: mã chứa địa chỉ của relay, còn riêng mười hai từ thì không. Với **Phiên bản này**, điện thoại đi theo các phiên bản của bạn sang relay đó và dùng **ParleyPort** khi relay đó không hoạt động.

**Hủy ghép nối** bên cạnh một bản cài đặt gỡ nó khỏi điện thoại. Khi bạn gỡ bản cài đặt cuối cùng, điện thoại rời nhóm.

## Khi ở xa nhà {#away}

Ứng dụng thử máy chủ ở địa chỉ riêng của nó trước. Khi địa chỉ đó không trả lời, chẳng hạn trên mạng di động, ứng dụng mở giao diện của máy chủ qua relay của nhóm. Một máy chủ của nhóm mà ứng dụng chưa biết địa chỉ cũng được mở theo cách này. Nếu cả địa chỉ lẫn relay đều không trả lời, thẻ **Bản cài đặt** hiện máy chủ đó là **Không thể truy cập**.

Qua relay, trang chạm tới những gì một điện thoại đã ghép nối chạm tới ở nhà, như mô tả bên dưới. Đăng nhập bằng mật khẩu và lưu tệp chỉ hoạt động ở địa chỉ riêng của máy chủ. Thanh tiến trình cập nhật mỗi hai giây thay vì liên tục. Các tệp của giao diện được giữ lại trên điện thoại sau lần truy cập đầu, nên những lần sau tải nhanh hơn. Máy chủ cũ hơn 10.0.0 chỉ mở được ở địa chỉ riêng của nó.

Ứng dụng chỉ nhận một phản hồi khi máy chủ đã ký nó bằng khóa mà ứng dụng đã ghim lần đầu gặp máy chủ đó. Nếu sau này máy chủ phản hồi bằng khóa khác, ứng dụng cho bạn xem dấu vân tay của khóa mới, và trang chỉ mở sau khi bạn tin cậy khóa đó.

## Chuyển bản cài đặt {#switch}

Thẻ **Bản cài đặt** hiện từng bản cài đặt một, với các tác vụ, những lần chạy gần nhất và trạng thái **Đã kết nối** hay **Không thể truy cập**. Bạn có thể bắt đầu một tác vụ ở đó hoặc hủy tác vụ đang chạy. Nếu có nhiều bản cài đặt, hãy chạm vào tên ở trên cùng để chuyển.

Chạm vào **Mở giao diện đầy đủ** để mở các trang của bản cài đặt trong một cửa sổ, ở nhà thì kết nối trực tiếp, nơi khác thì qua relay. Mũi tên quay lại bên cạnh tên bản cài đặt sẽ đóng cửa sổ.

## Đăng nhập trên điện thoại đã ghép nối {#sign-in}

Một điện thoại đã ghép nối với nhóm của bạn mở từng máy chủ của nhóm với trạng thái đã đăng nhập sẵn. Trước khi tải một trang, nó xin máy chủ đó một phiên qua nhóm, và máy chủ chỉ trao phiên cho một thành viên là điện thoại.

Một điện thoại đã ghép nối không nhận được mọi thứ mà mật khẩu mang lại. Phiên của nó chỉ chạm tới một danh sách cố định những gì ứng dụng hiển thị: Tổng quan, các lần chạy và nhật ký hoạt động, các bản sao lưu để xem, bắt đầu, kiểm tra và khôi phục, các bất thường, việc kiểm tra cập nhật và trang Phiên bản để xem, không kèm kho đã nhận và nguồn kéo của các thành viên. Trên trang sao lưu và trang mục, nó còn có thể đưa một mục vào lịch hoặc bỏ ra khỏi lịch, từ chối mục đó, gắn thẻ cho một bản sao lưu, xóa các ảnh chụp còn sót của một cây ZFS và tìm các mục trong kho sao lưu. Việc thêm mục vẫn làm trên giao diện web, vì mục mới được chọn từ các thư mục của máy chủ. Các đích sao lưu, máy chủ ZFS và lệnh được trả về với địa chỉ, thông tin đăng nhập và bí mật đã bị lược bỏ.

Một lần khôi phục thay thế bản gốc sẽ sao lưu trạng thái hiện tại trước: một container, một VM, một bộ thư mục, cả một stack Compose cùng thư mục dự án của nó, một plugin flash (flash được sao lưu) và một bản dump cơ sở dữ liệu nhập vào cơ sở dữ liệu đang chạy (container được sao lưu). Nếu lần sao lưu đó thất bại, sẽ không có gì bị thay thế. Một lần khôi phục vào thư mục, và một bản dump cơ sở dữ liệu lưu vào thư mục, sẽ vào một thư mục mới bên trong thư mục khôi phục đặt ở **Cài đặt, Khôi phục**, và cửa sổ không đưa ra thư mục nào khác.

Trong **Nguồn khác**, **Từ thư mục sao lưu cũ** mở kho của một phiên bản khác bằng khóa hoặc bộ khôi phục của nó. Một kho trên mạng được mở bằng thông tin đăng nhập bạn nhập vào, chỉ dùng cho phiên đó và không bao giờ được gửi trả lại. Một thư mục trên máy chủ chỉ mở được từ bên trong thư mục khôi phục, và mọi mục đều trở về dưới dạng tệp trong một thư mục mới ở đó: điện thoại không tạo lại container hay VM. **Nhập từ plugin Appdata.Backup** và **Tác vụ từ Duplicati, Duplicacy hoặc Borg** cần đăng nhập ngay tại máy chủ, vì chúng đọc thư mục ở bất kỳ đâu trên máy chủ hoặc tạo đích sao lưu và thông tin đăng nhập.

Một bất thường được xác nhận hoặc đánh dấu là đã lường trước trên điện thoại vẫn giữ các bản sao lưu cũ mà nó đang giữ, cho đến khi có người đăng nhập bằng mật khẩu và chọn **Ngừng giữ các bản sao lưu cũ** trong các phát hiện đã đóng. Khóa, bộ khôi phục, bản gửi khóa, cài đặt và việc xóa bản sao lưu vẫn cần đăng nhập ngay tại máy chủ, còn mọi thứ khác đều trả lời rằng cần đăng nhập đó. Qua relay, danh sách này vẫn áp dụng, kể cả trên máy chủ không có mật khẩu.

Mọi điện thoại mà nhóm đã cho vào đều tự đăng nhập, và không có công tắc nào cho việc này. Việc đặt lại mật khẩu đăng xuất mọi điện thoại, rồi các điện thoại tự đăng nhập lại. Để giữ một điện thoại ở ngoài, hãy xóa nó trên trang Phiên bản.

## Chứng chỉ {#certificates}

Chứng chỉ tự ký được tin cậy một lần theo dấu vân tay SHA-256 của nó. Ứng dụng hỏi bạn khi bạn mở giao diện đầy đủ của máy chủ lần đầu. Nếu sau này máy chủ đưa ra một chứng chỉ khác, ứng dụng sẽ cảnh báo bạn và chỉ mở máy chủ sau khi bạn tin cậy chứng chỉ mới.

## Điện thoại trên trang Phiên bản {#instances}

Điện thoại có thẻ riêng trên trang Phiên bản của mọi máy chủ trong nhóm, được đánh dấu là ứng dụng Android và mang tên của điện thoại trong phần cài đặt Android. Thẻ này không có bảng điểm vì điện thoại giữ các bản sao lưu của mình cho riêng nó. **Xóa** gỡ nó khỏi trang và kết thúc phiên của nó ngay lập tức, giống như khi tắt **Truy vấn phiên bản này** trong **Giám sát** ở phần chi tiết của nó. **Xóa** cũng thu hồi thông tin đăng nhập mà điện thoại đã nhận cho máy chủ nhận của máy chủ này. Các bản sao lưu của nó ở đó vẫn còn, và khi bạn bật lại điện thoại, nó có thể đăng nhập vào máy chủ nhận từ phần tổng quan của nó. Nếu chỉ tắt một điện thoại, nó vẫn giữ thông tin đăng nhập đó. Điện thoại vẫn biết các từ, nên nó xuất hiện lại khi ứng dụng của nó mở ra, nhưng ở trạng thái tắt, và không nhận được phiên nào cho đến khi có người bật nó lên. Với điện thoại bị mất, hãy xóa thẻ của nó trên mọi máy chủ, hoặc cho từng phiên bản chọn **Rời nhóm** rồi ghép nối lại bằng các từ mới. Rời nhóm cũng thu hồi thông tin đăng nhập máy chủ nhận của mọi điện thoại trong nhóm.

Điện thoại đã ghép nối trước 10.0.0 sẽ bắt đầu ký các lệnh gọi của mình ở lần truy cập đầu tiên sau khi cập nhật, và mỗi máy chủ giữ khóa đầu tiên nhận được cho điện thoại đó. Nếu một người khác biết các từ của nhóm đến trước khi điện thoại đang ngoại tuyến, máy chủ đó sẽ từ chối điện thoại kể từ lúc ấy, và ứng dụng không còn mở được nó qua relay. Để khắc phục, hãy đăng nhập vào máy chủ đó bằng trình duyệt, chọn **Quên khóa** trên thẻ của điện thoại ở trang Phiên bản rồi chọn **Xác nhận quên**, sau đó mở lại ứng dụng. Máy chủ sẽ lấy khóa riêng của điện thoại ở lệnh gọi tiếp theo. Nếu điện thoại lại bị từ chối, nghĩa là người khác có các từ: hãy cho từng phiên bản chọn **Rời nhóm** rồi ghép nối lại bằng các từ mới, như với điện thoại bị mất.

## Node {#nodes}

[Node](nodes.md) được chăm sóc trong giao diện web. Phiên của một điện thoại đã ghép nối không tới được chúng, nên ứng dụng không hiện thẻ node trên trang Phiên bản, không có thẻ **Node** trên Tổng quan và không có phần node nào dưới **Bản sao lưu**, còn **Hiện cụm từ** trong cửa sổ **Thêm** trả lời rằng cần đăng nhập ngay tại máy chủ. Hãy mở máy chủ trong trình duyệt và đăng nhập bằng mật khẩu để thêm node, đổi nơi gửi bản sao lưu của nó hoặc khôi phục một mục của nó.

## Cài đặt {#settings}

Biểu tượng bánh răng mở phần cài đặt của ứng dụng. Ngoài nơi lưu trữ, lịch, khóa khôi phục, quyền truy cập và bản cài đặt, ở đó có:

- **Giao diện:** sáng hoặc tối, màu sắc, góc, nhãn, hoạt ảnh và nhiều thứ khác. Giao diện này chỉ thuộc về điện thoại này và giữ nguyên các bản cài đặt của bạn. Những thông báo bạn đã đóng cũng lấy lại được ở đây.
- **Khóa ứng dụng:** hỏi khóa màn hình khi bạn mở ứng dụng, bằng vân tay hoặc khuôn mặt nếu muốn, và hỏi lại sau khoảng thời gian bạn chọn.
- **Ô “Sao lưu ngay”:** thêm ô vào cài đặt nhanh.
- **Sao lưu cài đặt:** lưu các bản cài đặt cùng phần cài đặt của ứng dụng vào một tệp rồi lấy lại được. Khi đặt mật khẩu, toàn bộ tệp được mã hóa và có thể chứa thông tin đăng nhập của bạn. Trước khi thay thế bất cứ thứ gì, ứng dụng cho bạn xem tệp chứa gì. Thẻ **Sao lưu tự động** tự ghi một tệp như vậy vài ngày một lần và giữ lại đúng số bản bạn đặt.
- **Thông tin:** phiên bản, **Có gì mới**, các thành phần và một **Báo cáo lỗi** để lưu thành tệp ZIP khi có trục trặc. Báo cáo không chứa mật khẩu, khóa hay cụm từ nào.

Ứng dụng dùng ngôn ngữ của điện thoại bạn.

## Tải xuống và tải lên {#files}

Phiên của một điện thoại đã ghép nối chỉ lưu một loại tệp: bản dump cơ sở dữ liệu được tải về thư mục Tải xuống của điện thoại khi ứng dụng mở máy chủ ở địa chỉ riêng của nó. Với mọi thứ khác, trước tiên hãy đăng nhập bằng mật khẩu ở địa chỉ riêng của máy chủ. Khi đã đăng nhập như vậy, các bản xuất, bộ khôi phục và tệp ZIP của flash được lưu vào thư mục Tải xuống của điện thoại, giống như khi tải từ trình duyệt, và nhập cài đặt sẽ mở trình chọn tệp của điện thoại. Qua relay, không có tệp nào được lưu.

## Trên màn hình cảm ứng {#touch}

Ngón tay không thể di chuột qua thứ gì, nên một điều khiển sẽ tối đi khi đang được giữ, và nút có logo thương hiệu sẽ sáng lên bằng màu của thương hiệu đó cho đến khi nhấc ngón tay. Nhấn giữ một nút được tính là một lần chạm chậm và không mở menu liên kết. Chạm vào một nút bị làm mờ sẽ hiện lý do nó bị mờ, cho đến khi bạn chạm vào chỗ khác.

## Dùng trong trình duyệt {#browser}

Chrome và Edge có thể cài giao diện web của BombVault thành một ứng dụng chạy trong cửa sổ riêng, trên điện thoại cũng như trên máy tính. Không có gì được lưu vào bộ nhớ đệm, nên bản cập nhật hiện ra ngay.

## Quyền riêng tư {#privacy}

Ứng dụng không có tài khoản, không có quảng cáo, không có phân tích sử dụng. Nó chỉ chạy nền để sao lưu điện thoại, khi bạn đã yêu cầu. [Chính sách quyền riêng tư](https://github.com/junkerderprovinz/bombvault/blob/main/android/PRIVACY.md) của ứng dụng liệt kê những gì nó lưu và những gì nó gửi đi đâu.

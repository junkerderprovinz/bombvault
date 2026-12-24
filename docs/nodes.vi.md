# Node

Node là một BombVault khác đã tham gia vào BombVault của bạn bằng cụm từ mười hai từ, ví dụ trên một VPS, trên một máy chủ nhỏ ở nhà bạn bè hoặc trên một máy tính có [ứng dụng desktop](desktop.md). BombVault mà node tham gia, trong trang này gọi là **phiên bản chủ**, có thể lên kế hoạch sao lưu cho node: sao lưu gì, khi nào và gửi bản sao lưu đi đâu. Bạn chăm sóc node từ giao diện web của phiên bản chủ, ngay cạnh các mục của chính mình.

![Thẻ của node vps-falkenstein trên trang Phiên bản: Đã kết nối, phiên bản phần mềm, bản sao lưu trên máy chủ nhận và thời điểm sao lưu của từng phần.](assets/screenshots/nodes/card-dark.png#only-dark)
![Thẻ của node vps-falkenstein trên trang Phiên bản: Đã kết nối, phiên bản phần mềm, bản sao lưu trên máy chủ nhận và thời điểm sao lưu của từng phần.](assets/screenshots/nodes/card-light.png#only-light)

## Cách hoạt động {#how-it-works}

- **Node tự tạo khóa của mình.** Khi phiên bản chủ nhận node, node tạo khóa mà kết nối và các bản sao lưu của nó được dẫn xuất từ đó, rồi trao cho phiên bản chủ một bản qua nhóm, được niêm phong để chỉ phiên bản chủ mở được. Nhờ bản đó, phiên bản chủ kết nối được tới node và mở được các bản sao lưu của nó.
- **Node không cần mở cổng nào.** Phiên bản chủ và node nói chuyện qua relay bằng một kết nối riêng tư của riêng chúng. Phiên bản chủ bắt đầu và ký mọi lệnh gọi, còn node chỉ gửi cho phiên bản chủ lời chào của nó. Đích duy nhất cần mở cổng là [giữ bản sao lưu trên node](#keep-on-node).
- **Bản sao lưu không bao giờ đi qua relay.** Node gửi chúng thẳng tới nơi bạn chọn: máy chủ nhận của phiên bản chủ, một trong các đích sao lưu của phiên bản chủ, hoặc một rest-server trên chính node.
- **Phiên bản chủ lên kế hoạch sao lưu cho node.** Khi phiên bản chủ lên kế hoạch cho một node, nó bắt đầu các bản sao lưu của node, theo dõi diễn biến và gửi cảnh báo. Khi tắt **Để máy chủ này lên kế hoạch**, node vẫn là thành viên của nhóm và sao lưu theo kế hoạch riêng.
- **Máy chủ sao lưu container và bộ thư mục, máy tính sao lưu thư mục.** VM, ổ flash, tập dữ liệu ZFS và bản tự sao lưu vẫn là việc của bản cài đầy đủ.
- **Node được thêm bằng tệp compose vẫn chạy tiếp.** Một node như vậy giữ `APP_KEY` và `NODE_HOME` của nó, và trang này cũng áp dụng cho nó. Node mới tham gia bằng cụm từ.

Kết nối dùng relay riêng của phiên bản chủ khi nhóm của phiên bản chủ có relay riêng, nếu không thì dùng relay của dự án.

## Trước khi bắt đầu {#before-you-start}

- **Một mật khẩu đăng nhập trên phiên bản chủ.** Mười hai từ chỉ hiện ra sau khi bạn đăng nhập lại bằng mật khẩu, xem [Đăng nhập](configuration.md#login). Giải phóng node và mở các mục của nó cũng cần đăng nhập.
- **BombVault trên phiên bản mới.** Trên máy chủ, hãy cài như [Bắt đầu](getting-started.md#generic-docker-host) hướng dẫn. Trên máy tính Windows hoặc Linux, hãy cài [ứng dụng desktop](desktop.md#install). Một BombVault có node riêng thì không thể tự trở thành node.
- **Một nơi để chứa bản sao lưu**, một trong ba nơi ở [Bản sao lưu đi đâu](#placement). Máy chủ nhận là lựa chọn an toàn nhất, vì node không xóa được gì ở đó.

## Thêm một node {#add}

1. Trên phiên bản chủ, mở **Phiên bản** và chọn **Thêm** ở góc dưới bên phải.
2. **Loại.** Chọn **Máy chủ có BombVault** hoặc **Máy tính** rồi chọn **Tiếp**. Khi phần **Tập dữ liệu ZFS** đang bật, cửa sổ còn có **Máy chủ ZFS**, loại không chạy BombVault và được kết nối qua SSH, xem [Đẩy sang máy chủ ZFS](zfs-datasets.md#replica-push).
3. **Cụm từ.** Chọn **Hiện cụm từ** và đăng nhập lại nếu phiên bản chủ yêu cầu. Mười hai từ hiện ra, và **Sao chép** đưa chúng vào bộ nhớ tạm. Nếu phiên bản chủ chưa ở trong nhóm nào, hãy chọn **Tạo cụm từ** thay vào đó. Sau đó nhập các từ trên phiên bản mới:

    - **Trên máy chủ**, mở giao diện web của BombVault ở đó, vào **Cài đặt, Ghép nối**, chọn **Nhập cụm từ** và nhập mười hai từ.
    - **Trên máy tính**, chọn **Kết nối với máy chủ của tôi** khi ứng dụng desktop khởi động lần đầu, hoặc sau này chọn **Nhập cụm từ** trong **Cài đặt, Ghép nối**, xem [Tham gia một máy chủ](desktop.md#join).

    Cửa sổ chờ với **Đang chờ máy chủ tham gia…** rồi hiện **vps-helsinki đã tham gia máy chủ này.** Chọn **Tiếp**.

4. **Kế hoạch.** **Để máy chủ này lên kế hoạch** đang bật. Chọn nơi gửi bản sao lưu và điền những gì nơi đó cần. **Sao lưu hằng ngày lúc** là giờ cả hai phần bắt đầu. Phiên bản chủ đề xuất nửa giờ sau các bản sao lưu container của chính nó, để hai bên không cùng lúc tranh nhau một ổ đĩa. Sau này bạn có thể đặt kế hoạch riêng cho từng phần trên thẻ.

    ![Bước kế hoạch: đã chọn máy chủ nhận, Địa chỉ cho node được điền một địa chỉ https, và Sao lưu hằng ngày lúc 03:00.](assets/screenshots/nodes/add-placement-dark.png#only-dark)
    ![Bước kế hoạch: đã chọn máy chủ nhận, Địa chỉ cho node được điền một địa chỉ https, và Sao lưu hằng ngày lúc 03:00.](assets/screenshots/nodes/add-placement-light.png#only-light)

5. Chọn **Xong**. Phiên bản chủ lưu kế hoạch, cho node biết gửi bản sao lưu đi đâu, kiểm tra rằng node tới được nơi đó, rồi hiện **Bản sao lưu được gửi tới https://backup.tower.example.org.**

Khi **Để máy chủ này lên kế hoạch** tắt, **Xong** để node lại là thành viên của nhóm và tiếp tục theo kế hoạch riêng. Thẻ của node có cùng công tắc đó để bật việc lên kế hoạch sau này. Trong lúc phiên bản chủ lên kế hoạch cho node, lịch riêng của node bỏ qua container và thư mục của nó, và phiên bản chủ sẽ khởi chạy chúng thay cho node.

Máy tính hoạt động giống vậy, với hai điểm khác: nó chỉ sao lưu thư mục, nên **Sao lưu hằng ngày lúc** là giờ bắt đầu các thư mục của nó, và nó không tự giữ được bản sao lưu. Nếu địa chỉ của máy chủ nhận chỉ dùng được trong mạng gia đình của bạn, bước này sẽ báo. Khi đó một laptop đang ở ngoài sẽ hoãn sao lưu cho đến khi về nhà hoặc kết nối qua VPN.

### Ví dụ: một VPS sao lưu tới máy chủ nhận {#example-vps}

Phiên bản chủ là một máy Unraid tên `tower`, chạy [máy chủ nhận](offsite-recovery.md#receiving-server). Một proxy ngược công bố nó thành `https://backup.tower.example.org`. VPS `vps-helsinki` chạy Nextcloud và Caddy, với dữ liệu nằm dưới `/srv/appdata`.

1. Trên VPS, khởi động BombVault bằng tệp compose thông thường, với volume Host Data và `HOST_SOURCE_ROOT` đặt thành `/srv/appdata` cùng một `APP_KEY` riêng, xem [Cài đặt bắt buộc duy nhất](getting-started.md#the-one-required-setting). Cổng được gắn vào `127.0.0.1`, nên giao diện web không lộ ra internet:

    ```yaml
    services:
      bombvault:
        image: junkerderprovinz/bombvault:latest
        restart: unless-stopped
        hostname: vps-helsinki
        container_name: bombvault
        volumes:
          - ./config:/config
          - /var/run/docker.sock:/var/run/docker.sock
          - /srv/appdata:/host/user
        environment:
          APP_KEY: "<64 hex characters>"
          PLATFORM: generic
          HOST_SOURCE_ROOT: /srv/appdata
        ports:
          - "127.0.0.1:3443:3443"
    ```

2. Chạy `docker compose up -d`, rồi mở một đường hầm bằng `ssh -L 3443:localhost:3443 vps-helsinki` và mở `https://localhost:3443` trên máy tính của bạn.
3. Trên `tower`, vào **Phiên bản**, **Thêm**, **Máy chủ có BombVault**, **Tiếp**, **Hiện cụm từ**. Trên VPS, vào **Cài đặt, Ghép nối**, **Nhập cụm từ**, rồi nhập mười hai từ.
4. Vài giây sau, cửa sổ trên `tower` hiện **vps-helsinki đã tham gia máy chủ này.** Chọn **Tiếp**.
5. Chọn **Máy chủ nhận của phiên bản này** và gõ `https://backup.tower.example.org` vào **Địa chỉ cho node**. Các container của phiên bản chủ sao lưu lúc 02:30, nên cửa sổ đề xuất 03:00. Giữ nguyên và chọn **Xong**.
6. Lúc 03:00 phiên bản chủ bắt đầu sao lưu cho node. Sáng hôm sau, thẻ của `vps-helsinki` trong **Phiên bản** hiện bản sao lưu gần nhất của nó, và **Bản sao lưu** liệt kê các container của nó trong một phần riêng.

Cách tìm dữ liệu của một container trên một host Docker thông thường được mô tả ở [Nhận diện nguồn sao lưu](configuration.md#backup-source-detection).

## Bản sao lưu đi đâu {#placement}

Mỗi node có một đích chung cho cả hai phần của nó. **Đổi đích** trên thẻ đổi được đích khi node đã trực tuyến. Nơi mới sẽ có kho mới, còn các bản sao lưu ở nơi cũ vẫn nằm nguyên đó.

### Máy chủ nhận của phiên bản này {#to-receiver}

Node ghi vào máy chủ nhận của phiên bản chủ ở chế độ append-only: nó thêm được bản sao lưu nhưng không xóa được bản nào. Nó có một thông tin đăng nhập riêng, đặt theo tên node, và mỗi phần một kho trong thư mục riêng của nó ở đó. Phiên bản chủ thêm khóa của chính mình vào từng kho và tự dọn dẹp chúng, vì node không làm được.

Nếu phiên bản chủ chưa chạy máy chủ nhận nào, bước này sẽ nói vậy và đưa ra **Thiết lập máy chủ nhận**. Phiên bản chủ không cần nhóm cho việc này. Chọn một thư mục trên một share và một cổng, chọn **Thiết lập và tiếp tục**, rồi **Xong** khi cửa sổ hiện máy chủ, và bước này tiếp tục với nó. Chi tiết nằm ở [Máy chủ nhận](offsite-recovery.md#receiving-server).

Node tới máy chủ qua **Địa chỉ cho node**, mà bạn đặt ở bước kế hoạch hoặc trong cửa sổ **Máy chủ nhận**. Node thường gửi từ internet, nên địa chỉ phải là một trong hai dạng sau:

- `https://`, ví dụ sau một proxy ngược, Pangolin hoặc một tunnel. Khi máy chủ đưa ra chứng chỉ riêng thay vì chứng chỉ của một tổ chức cấp phát công khai, hãy dán chứng chỉ đó ở dạng PEM vào **Chứng chỉ**.
- `http://` với một địa chỉ IP riêng, như `10.0.0.5` trên một liên kết WireGuard hoặc `100.101.102.103` trên Tailscale.

`http://` thông thường tới một địa chỉ công khai sẽ bị từ chối, vì node sẽ gửi bản sao lưu qua internet mà không mã hóa. Khi bạn đổi địa chỉ, phiên bản chủ báo cho mọi node dùng máy chủ nhận này, và node nào đang vắng mặt sẽ biết khi quay lại.

### Một đích sao lưu {#to-location}

Node ghi vào một trong các đích sao lưu của phiên bản chủ mà nó tự tới được: một dịch vụ S3 hoặc một máy chủ REST, qua `https://` hoặc ở một địa chỉ riêng. Kho của nó nằm ở `bombvault-node-<node id>-containers` và `bombvault-node-<node id>-files` tại đó.

Node đăng nhập bằng một [thông tin đăng nhập đã lưu](offsite-recovery.md#sign-ins) được tạo cho nó, và thông tin này phải khác với thông tin phiên bản chủ dùng để ghi vào đích đó. Nếu cửa sổ báo chưa có, hãy thêm một cái trước. Khác với trên máy chủ nhận, với thông tin đăng nhập này node thường xóa được những gì nằm ở đích, và cửa sổ cũng nói rõ điều đó.

### Giữ trên node {#keep-on-node}

Node tự giữ bản sao lưu của nó, sau một rest-server riêng ở chế độ append-only, và phiên bản chủ lấy một bản sao của từng phần về bộ nhớ của mình. Cách này hợp với máy chủ mà phiên bản chủ không có chỗ nào để cho. Đây là đích duy nhất cần mở cổng, và máy tính không có lựa chọn này.

![Bước kế hoạch với Giữ trên node được chọn, địa chỉ https://203.0.113.7:8443 và ghi chú về cổng cần mở.](assets/screenshots/nodes/add-keep-dark.png#only-dark)
![Bước kế hoạch với Giữ trên node được chọn, địa chỉ https://203.0.113.7:8443 và ghi chú về cổng cần mở.](assets/screenshots/nodes/add-keep-light.png#only-light)

1. Trong **Địa chỉ của node**, gõ nơi phiên bản chủ tới được node: địa chỉ công khai của node và một cổng còn trống, như `https://203.0.113.7:8443`, không có thư mục phía sau. Chỉ dùng `http://` với địa chỉ riêng, như ở trên.
2. Node khởi động container `bombvault-node-rest-server` trên cổng đó, với các kho nằm trong thư mục `bombvault-node` dưới Host Data. Với `https://`, node tạo một chứng chỉ cho địa chỉ đó, và phiên bản chủ ghim chứng chỉ ấy.
3. Cho phép cổng đi qua tường lửa của node, để phiên bản chủ tới được. Một cổng mà container khác trên node đang giữ sẽ bị từ chối kèm tên của container đó.

Phiên bản chủ lấy một phần về ngay khi node sao lưu xong phần đó, và để dự phòng thì lấy thêm mỗi giờ vào phút thứ 15, kể cả khi **Kéo về** đang tắt. Những gì phiên bản chủ đã lấy về ở lại với phiên bản chủ như mọi [bản sao đã kéo về](offsite-recovery.md#receiver), kể cả sau khi node không còn. Node tự dọn dẹp kho của mình khi phiên bản chủ yêu cầu, vì rest-server của nó không nhận lệnh xóa, và các bộ thư mục của node bỏ qua thư mục `bombvault-node`, nên nó không bao giờ sao lưu chính các bản sao lưu của mình.

### Bản sao off-site cùng với của phiên bản chủ {#copy-onward}

Bật **Sao chép ra ngoài cùng các bản sao lưu của phiên bản này** ở bước kế hoạch hoặc dưới **Đổi đích**, và phiên bản chủ sẽ sao chép container và bộ thư mục của node tới các đích sao lưu mà Containers và Thư mục của chính nó sao chép tới, theo cùng kế hoạch. Node không cần thư mục riêng hay kế hoạch sao chép riêng cho việc này.

- Các bản sao nằm trong cùng các kho với bản sao của phiên bản chủ, dưới host của node. Quy tắc của phiên bản chủ ở đích để yên chúng, và phiên bản chủ giữ chúng theo quy tắc của node, cũng là quy tắc nó dùng để [dọn dẹp bản sao lưu của node](#schedule).
- Phiên bản chủ đọc các kho của node bằng khóa của chính nó và ghi bằng thông tin đăng nhập của chính nó cho đích đó. Node không nhận thông tin đăng nhập mới nào, và máy chủ nhận vẫn là append-only. Với một node tự giữ bản sao lưu, phiên bản chủ sao chép những gì nó đã kéo về.
- Các kho của node dùng thiết lập chunker riêng, nên ở đích các bản sao của chúng chia sẻ ít dữ liệu với bản sao của phiên bản chủ.
- Ở một đích append-only không có gì bị dọn theo tuổi, giống như với bản sao của chính phiên bản chủ. Một [kho chung](offsite-recovery.md#shared-repository) không nhận bản sao của node, vì chủ sở hữu dọn nó theo quy tắc của các máy chủ trong nhóm.
- Thẻ hiện **Bản sao được gửi tới** và các đích. Một bản sao thất bại được tính là lỗi trên thẻ và gửi một cảnh báo, xem [Theo dõi các node của bạn](#watch).
- Khi tắt, phiên bản chủ không sao chép gì thêm. Các bản sao đã có vẫn ở lại, và quy tắc của phiên bản chủ vẫn để yên chúng.

#### Ví dụ: một VPS được sao chép lên B2 cùng các container của phiên bản chủ {#example-copy-onward}

`tower` giữ 7 bản sao lưu của mỗi container dưới **Giữ trong bao lâu** và sao chép Containers của mình tới một bucket B2 mỗi đêm lúc 04:00. Bucket giữ 14 bản gần nhất. `vps-helsinki` sao lưu tới máy chủ nhận của tower, nơi các bản sao lưu của nó được dọn theo cùng con số 7. Khi bật công tắc, tower cũng sao chép các container của VPS tới bucket lúc 04:00. Khi đó bucket chứa 14 bản sao lưu của tower cho mỗi container và 7 bản cho mỗi container của VPS.

## Khi nào node sao lưu {#schedule}

Phiên bản chủ nắm lịch của mọi node mà nó lên kế hoạch. Thẻ hiện một kế hoạch cho từng phần, như **Containers** *hằng ngày lúc 2:00* và **Thư mục** *hằng tuần (CN) lúc 4:00*, còn thẻ của máy tính chỉ hiện **Thư mục**. Một cú nhấp mở cùng trình chỉnh sửa như trong [Lịch trình](schedules.md#plans), và thay đổi được lưu ngay.

![Kế hoạch cho container của một node mở từ thẻ của nó, với Tắt, Hằng ngày, Hằng tuần, Mỗi N ngày và Cron.](assets/screenshots/nodes/schedule-dark.png#only-dark)
![Kế hoạch cho container của một node mở từ thẻ của nó, với Tắt, Hằng ngày, Hằng tuần, Mỗi N ngày và Cron.](assets/screenshots/nodes/schedule-light.png#only-light)

- **Một node từng vắng mặt** bắt đầu các bản sao lưu bị lỡ ngay khi quay lại. Phiên bản chủ kiểm tra mỗi năm phút. Máy tính từng tắt hoặc ngủ cũng làm như vậy.
- **Một node đang bận** được hỏi lại sau năm phút.
- **Máy tính hoãn một bản sao lưu đến hạn** khi đang dùng pin, đang ở mạng tính phí theo dung lượng, bị người đang dùng máy tạm dừng, hoặc không tới được nơi nhận bản sao lưu. Khi đó thẻ của nó hiện **Sao lưu đang chờ** kèm lý do, chẳng hạn **Đang dùng pin**, bên cạnh **Bản sao lưu gần nhất**.
- **Trong lúc phiên bản chủ dọn dẹp** các bản sao lưu cũ của một node, node không bắt đầu gì cho đến khi phiên bản chủ xong. Trên máy chủ nhận và trên chính node, khung giờ này mở mỗi Chủ nhật lúc 03:00 và kéo dài tối đa sáu giờ. Ở một đích sao lưu, nó theo kế hoạch sao chép off-site của phiên bản chủ cho đích đó. Phiên bản chủ giữ bản sao lưu theo quy tắc của chính nó cho phần đó trong **Giữ trong bao lâu**, hoặc theo quy tắc của đích nếu đích có quy tắc riêng.
- **Trong danh sách lượt chạy của node**, các bản sao lưu và lần khôi phục do phiên bản chủ bắt đầu hiện là do phiên bản chủ bắt đầu.

## Theo dõi các node của bạn {#watch}

Thẻ **Node** trên Tổng quan tóm tắt các node của bạn: bao nhiêu node đã kết nối, node nào có lỗi hoặc bất thường còn mở, node nào không hoạt động. Thẻ xuất hiện khi bạn đã có một node. Nhấp vào sẽ mở **Phiên bản**, nơi mỗi node có thẻ riêng với bản sao lưu gần nhất và các lỗi của nó.

![Thẻ Node trên Tổng quan: một trong ba node đã kết nối, hai lỗi, một bất thường và một node không hoạt động.](assets/screenshots/nodes/overview-card-dark.png#only-dark)
![Thẻ Node trên Tổng quan: một trong ba node đã kết nối, hai lỗi, một bất thường và một node không hoạt động.](assets/screenshots/nodes/overview-card-light.png#only-light)

Phiên bản chủ gửi một cảnh báo cho mỗi sự cố qua các [kênh thông báo](notifications.md) của nó, và chỉ gửi cảnh báo tiếp theo sau khi sự cố đó đã qua:

- **Một bản sao lưu thất bại**, như *BombVault: vps-helsinki: backup failed*, kèm mục và lý do. Một lần sao lưu sau đó của mục ấy thành công thì sự cố kết thúc.
- **Node ngoài tầm với**, như *BombVault: vps-helsinki is out of reach*. Phiên bản chủ chờ theo công tắc người chết ngắn nhất trên các kho của node, 26 giờ nếu bạn không đổi, hoặc 6 giờ khi node chưa có đích.
- **Một bản sao off-site thất bại**, như *BombVault: vps-helsinki: off-site copy failed*, khi phiên bản chủ không sao chép được bản sao lưu của node tới một trong các đích sao lưu của nó. Lần sao chép tiếp theo thành công thì sự cố kết thúc.

Việc theo dõi của bộ nhận trên phiên bản chủ cũng trông chừng từng kho của node, với một công tắc người chết và một lượt `restic check` hằng ngày lúc 04:00, xem [Bên nhận và bên kéo](offsite-recovery.md#receiver).

## Các mục của một node {#entries}

Trong **Bản sao lưu**, danh sách Containers và Thư mục có một phần cho mỗi node, nằm dưới các mục của chính bạn, còn máy tính chỉ có phần đó trong danh sách Thư mục. Container của chính node không có trong đó. **Sao lưu ngay** trong menu của một mục bắt đầu sao lưu mục đó trên node, còn **Mở** mở trang của nó.

Trong phần của một node ở danh sách Thư mục, **Thêm bộ thư mục** thêm một bộ thư mục trên node, còn **Chỉnh sửa** trong menu của một bộ sẽ thay đổi bộ đó. Cả hai mở cùng cửa sổ như với các bộ của chính bạn. Trình chọn thư mục trong đó duyệt các thư mục của node, nhưng không tạo thư mục mới ở đó.

![Phần của node vps-falkenstein trong danh sách Containers: nextcloud, nextcloud-db, caddy và uptime-kuma.](assets/screenshots/nodes/backups-section-dark.png#only-dark)
![Phần của node vps-falkenstein trong danh sách Containers: nextcloud, nextcloud-db, caddy và uptime-kuma.](assets/screenshots/nodes/backups-section-light.png#only-light)

Trang của một mục trên node ghi tên node, như **Trên vps-falkenstein**, và liệt kê các bản sao lưu của mục. **Khôi phục** trên một bản sẽ khôi phục mục đó trên node và thay thế những gì đang có ở đó. Container được dừng trong lúc này, như ở phiên bản chủ.

![Trang của nextcloud trên vps-falkenstein với các bản sao lưu và một nút Khôi phục bên cạnh mỗi bản.](assets/screenshots/nodes/entry-dark.png#only-dark)
![Trang của nextcloud trên vps-falkenstein với các bản sao lưu và một nút Khôi phục bên cạnh mỗi bản.](assets/screenshots/nodes/entry-light.png#only-light)

Qua phiên bản chủ, bạn tới được một danh sách cố định các route riêng của node: container, bộ thư mục, lượt chạy và bất thường của nó, cùng việc sao lưu và khôi phục chúng. Cài đặt, khóa và bộ nhớ của node nằm ngoài tầm với, và không có gì trong danh sách đó xóa được. Xem [Node trong API](api.md#nodes).

## Kết nối lại và giải phóng {#replace-release}

**Kết nối lại** trên thẻ của node hiện lại mười hai từ, sau khi đăng nhập bằng mật khẩu. Dùng nó khi node được cài lại, trên cùng máy chủ hay trên máy khác: cài BombVault ở đó, nhập các từ trong **Cài đặt, Ghép nối**, và tắt máy chủ cũ nếu nó vẫn chạy. Node lấy lại khóa qua kết nối của nhóm và tìm thấy các bản sao lưu của mình. Phiên bản chủ giữ cho mỗi node các bộ thư mục, các container cùng những gì cần để tạo lại chúng, và các lượt chạy, rồi trả lại tất cả những thứ đó trước lần sao lưu tiếp theo, nhờ vậy node có thể khôi phục một container không còn nữa. Trên một máy chủ mới, node tự giữ bản sao lưu sẽ bắt đầu với các kho trống. Các bản sao lưu trước đó vẫn nằm trong những bản sao mà phiên bản chủ đã lấy về.

Một BombVault từng chạy riêng trước khi thế chỗ node sẽ tiếp tục theo kế hoạch riêng, và thẻ của nó cho biết nó đang chờ được lên kế hoạch. Khi bạn bật **Để máy chủ này lên kế hoạch**, các bản sao lưu của nó sẽ đến nơi các bản sao lưu của node cũ từng đến, và phiên bản chủ trả lại những gì đã giữ.

Node được thêm bằng tệp compose quay lại bằng chính tệp đó: cùng `APP_KEY` và `NODE_HOME` sẽ khiến nó lại là node cũ. Hai máy chủ có cùng `APP_KEY` được tính là một node, nên đừng bao giờ chạy cả hai.

**Giải phóng** để node ra đi. Nó thôi nhận lệnh từ phiên bản chủ và không sao lưu gì cho phiên bản chủ nữa. Các bản sao lưu của nó vẫn ở nguyên chỗ, và mọi bản sao phiên bản chủ đã lấy về cũng vậy. Thông tin đăng nhập của nó trên máy chủ nhận bị gỡ, và phiên bản chủ thôi theo dõi các kho của nó. Một node đang vắng mặt khi bạn giải phóng sẽ giữ thẻ ở trạng thái **Đang giải phóng** cho đến khi nó nhận được tin. Để phiên bản chủ lên kế hoạch cho nó lần nữa, hãy thêm nó như một node mới bằng **Thêm**.

## Bảo mật {#security}

Nếu phiên bản chủ bị chiếm, kẻ tấn công cũng điều khiển được các node của nó, và một node máy chủ nắm Docker trên máy chủ của nó, tức là quyền root ở đó. Hãy bảo vệ phiên bản chủ bằng mật khẩu và đừng để nó lộ ra internet. Nếu một node bị chiếm, kẻ tấn công không có được node khác hay kho của node khác nào, và không xóa được lịch sử trên máy chủ nhận. Chi tiết nằm ở [Node trong mô hình bảo mật](configuration.md#nodes).

[Bộ khôi phục](offsite-recovery.md#recovery-kit) có một chương **Node** với khóa, mật khẩu restic và các kho của từng node, để bạn có thể đưa một node trở lại hoặc khôi phục bản sao lưu của nó bằng restic thuần.

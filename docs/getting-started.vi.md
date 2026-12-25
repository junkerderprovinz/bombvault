# Bắt đầu

Trang này dẫn bạn đi từ một máy Unraid mới tinh đến bản sao lưu đầu tiên của bạn.

## Yêu cầu {#requirements}

| Yêu cầu | Ghi chú |
|---|---|
| **Unraid 6.12+** | Các phiên bản cũ hơn chưa được kiểm thử. Unraid là mục tiêu chính, nhưng BombVault cũng chạy trên một máy chủ Docker thông thường và trên TrueNAS Scale (xem [Máy chủ Docker thông thường](#generic-docker-host) và [TrueNAS SCALE](#truenas)). |
| **Vị trí kho restic** | Một đường dẫn cục bộ (khuyến nghị: mảng hoặc cache của bạn), SMB, NFS, hoặc bất kỳ backend rclone nào. |
| **Docker socket** | Được template gắn kết tự động (`/var/run/docker.sock`). |
| **Unraid flash** (`/boot`) | Được template gắn kết toàn bộ tự động (`/boot` tới `/host/boot`). Nó cấp năng lượng cho việc sao lưu flash và cho phép một container đã khôi phục xuất hiện lại như một ứng dụng Unraid bình thường, có thể chỉnh sửa. |
| **KVM VM** (tùy chọn tham gia) | Sao lưu VM kết nối libvirt qua SSH, không gắn kết libvirt. Hãy thiết lập tại **Cài đặt, Tích hợp, SSH máy chủ** (xem [Cấu hình](configuration.md)). |
| **Tập dữ liệu ZFS** (tùy chọn tham gia) | Cùng liên kết SSH như sao lưu VM, `zfs` trên máy chủ, và Host Data được ánh xạ thành `/mnt` với chế độ truy cập Read/Write - Slave, là mặc định của template. Xem [Tập dữ liệu ZFS](zfs-datasets.md). |
| **Ứng dụng Android** (không bắt buộc) | Android 10 trở lên. Sao lưu điện thoại cần bộ xử lý ARM 64 bit, còn ghép nối cần các máy chủ phiên bản 9.7.0 trở lên. Xem [Ứng dụng Android](android.md). |

## Cài đặt trên Unraid {#install-on-unraid}

Cách dễ nhất là qua **Community Applications**.

1. Mở tab **Apps** trong Unraid.
2. Tìm kiếm **BombVault**.
3. Nhấp **Install**, đặt các biến bắt buộc (bên dưới), rồi áp dụng.

!!! tip "Cài template thủ công"
    Nếu bạn thích thêm template bằng tay:

    1. Vào **Docker, Add Container, Template repositories** và thêm:
       ```
       https://github.com/junkerderprovinz/unraid-apps
       ```
    2. Tìm kiếm **BombVault** trong Templates.
    3. Đặt các biến bắt buộc và nhấp **Apply**.

## Máy chủ Docker thông thường {#generic-docker-host}

Không dùng Unraid? BombVault cũng chạy như một container bình thường trên bất kỳ máy chủ Docker nào. TrueNAS SCALE có các bước riêng trong [TrueNAS SCALE](#truenas).

1. Lấy tệp [`deploy/docker-compose.generic.yml`](https://github.com/junkerderprovinz/bombvault/blob/main/deploy/docker-compose.generic.yml) đã sẵn sàng chỉnh sửa từ kho mã.
2. Trỏ volume Host Data tới gốc dữ liệu thật của bạn. Các ghi chú trong tệp hướng dẫn việc này.
3. `docker compose up -d`, rồi mở `https://<ip-máy-chủ>:3443/`.

Khác gì so với Unraid:

- **Không có phần Flash.** Không có USB khởi động để thu giữ hay khôi phục, nên phần Flash ở đây không có việc gì làm. Thay vào đó, khi Host Data tới được `/etc` của máy chủ, **Thêm** trên trang Bản sao lưu đưa ra **Cấu hình hệ thống** làm gợi ý thư mục: một bộ thư mục `/etc` khởi đầu để bạn xem lại và sửa trước khi lưu.
- **Không có thông báo gốc của Unraid.** Các kênh thông báo riêng của BombVault (webhook, cảnh báo hỏng bản sao ngoại vi và những thứ tương tự) vẫn chạy bình thường. Chỉ việc đẩy sang hệ thống thông báo riêng của Unraid là được bỏ qua, vì ở đây không có hệ thống đó.
- **Sao lưu VM là tùy chọn và cần một máy chủ libvirtd riêng, tới được qua SSH.** Xem khối bị chú thích trong tệp compose. Bản thân một máy chủ Docker thông thường không có sẵn trình quản lý VM.
- **Không có ô trên bảng điều khiển.** TollRoll là một plugin Unraid, nên bước đó cũng được bỏ qua.
- **Tìm dữ liệu của một container.** Không có quy ước `appdata` của Unraid, thư mục dữ liệu của một container được tìm từ các đoạn trong `DATA_ROOT_SEGMENTS`, volume có tên của Docker, thư mục làm việc của một dự án Compose và nhãn `bombvault.data` (xem [Nhận diện nguồn sao lưu](configuration.md#backup-source-detection)). Volume có tên nằm ngoài điểm gắn Host Data được đọc qua một container phụ trợ tạm thời. Bộ định sẵn `/etc` chỉ tới được các đường dẫn bên trong điểm gắn, nên nó cần một Host Data bao gồm `/etc`.
- **`PLATFORM`.** Đặt thành `generic` hoặc `truenas`. Nếu để trống, BombVault nhận ra Unraid nhờ dấu hiệu riêng của Unraid trên điểm gắn flash và coi mọi trường hợp khác là máy chủ thông thường, và các bước chỉ dành cho Unraid được bỏ qua thay vì thử rồi thất bại.

### TrueNAS SCALE {#truenas}

BombVault đã có trong danh mục ứng dụng của TrueNAS: mở **Apps, Discover Apps**, tìm BombVault rồi cài đặt. Ứng dụng từ danh mục không có sao lưu tập dữ liệu ZFS, vì danh mục không cho phép đặt propagation `rslave` cho Host Data mà các bản sao lưu này cần. Nếu cần chúng, hãy cài BombVault theo cách khác, như một ứng dụng tùy chỉnh: **Apps, Discover Apps**, rồi chọn **Install via YAML** trong menu bên cạnh **Custom App**. YAML dưới đây theo mục danh mục trong thư mục `truenas-apps` của kho mã và đặt thêm `rslave`. Thay `tank` bằng pool của bạn.

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    hostname: bombvault
    restart: unless-stopped
    cap_drop: [ALL]
    cap_add: [CHOWN, DAC_OVERRIDE, FOWNER, SETGID, SETPCAP, SETUID, SYS_CHROOT]
    environment:
      PLATFORM: truenas
      HOST_SOURCE_ROOT: /mnt/tank
      HOST_MOUNT_ROOT: /mnt/tank
      # Cho sao lưu VM:
      # LIBVIRT_URI: qemu+ssh://root@<truenas-ip>/system?socket=/run/truenas_libvirt/libvirt-sock
    volumes:
      - /mnt/tank/apps/bombvault:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - type: bind
        source: /mnt/tank
        target: /mnt/tank
        bind:
          propagation: rslave
    ports:
      - "30624:3443"
```

Sau đó mở `https://<truenas-ip>:30624/`. Những gì liệt kê trong [Khác gì so với Unraid](#generic-docker-host) cũng áp dụng ở đây, và trên TrueNAS còn có:

- **Capabilities.** BombVault cần cả bảy capability ở trên. Sao lưu VM sẽ thất bại nếu thiếu `SETPCAP`, và nếu thiếu `SYS_CHROOT` thì mọi container đều bị dừng suốt cả lần sao lưu thay vì được đọc từ ảnh chụp.
- **Host Data** là một đường dẫn máy chủ trên một tập dữ liệu, ở đây là `/mnt/tank`, được gắn kết tại cùng đường dẫn bên trong ứng dụng. Vì vậy `HOST_SOURCE_ROOT` và `HOST_MOUNT_ROOT` đều nêu đường dẫn này. `rslave` chuyển tiếp các lần gắn kết mà máy chủ tạo sau đó, điều mà sao lưu tập dữ liệu ZFS cần.
- **Dữ liệu trong ixVolume không được sao lưu.** Một ứng dụng dùng ixVolume làm nơi lưu trữ sẽ giữ dữ liệu dưới `/mnt/.ix-apps`, bên ngoài Host Data. BombVault chỉ lưu định nghĩa của ứng dụng, và lần chạy nêu tên các thư mục đã bị bỏ ra. Với mọi ứng dụng mà bạn muốn sao lưu dữ liệu, hãy chọn kiểu lưu trữ **Host Path** trên một tập dữ liệu nằm dưới Host Data.
- **Sao lưu VM và tập dữ liệu ZFS** kết nối tới TrueNAS qua SSH với quyền root. Bật dịch vụ SSH trong **System, Services**, và thêm khóa công khai từ **Cài đặt, Tích hợp, SSH máy chủ** cho người dùng root trong **Credentials, Users**. Sao lưu VM còn cần `LIBVIRT_URI` như ở trên, vì libvirtd của TrueNAS lắng nghe trên một socket riêng. Khi cả `LIBVIRT_URI` lẫn `LIBVIRT_HOST` đều chưa được đặt, BombVault dùng cổng mặc định (default gateway) của ứng dụng làm máy chủ, vì `host.docker.internal` không phân giải được trong một ứng dụng TrueNAS. [Hướng dẫn sao lưu VM](vm-backup-ssh-setup.md#truenas-scale) trình bày chi tiết, kể cả VM trên zvol.
- **Bản sao ZFS dùng một khóa khác.** Một bản sao trên máy chủ ZFS thứ hai đăng nhập bằng khóa mà hộp thoại bản sao hiển thị, không phải khóa SSH máy chủ. Hãy thêm khóa đó trên máy chủ nhận.
- **Một ứng dụng đã xóa được đưa lại qua hai bước.** Trước tiên cài lại nó trong TrueNAS với cùng tên, việc này tạo lại mạng của nó, rồi khôi phục dữ liệu của nó trong BombVault. Cho tới lúc đó, kiểm tra trước khi khôi phục báo mạng bị thiếu, và việc khôi phục từ chối trước khi thay đổi bất cứ thứ gì.
- **Bên cạnh bản gốc** tạo một container Docker thông thường. Nó chạy được, nhưng màn hình Apps của TrueNAS không liệt kê nó.
- **Bản kết xuất cơ sở dữ liệu** hoạt động trên các điểm gắn kết tập dữ liệu. Khi nhập vào một thư mục dữ liệu vốn là một tập dữ liệu riêng, nội dung cũ được chuyển vào một thư mục bên cạnh, nên tập dữ liệu phía trên cần đủ chỗ cho chúng.

### ZimaOS, CasaOS và các máy chủ khác {#other-hosts}

- **ZimaOS và CasaOS:** thêm [community store](https://github.com/junkerderprovinz/zimaos-apps#install) và cài BombVault từ đó. Ở đó nó chạy với `PLATFORM=generic` và Host Data trên `/DATA`. ZimaOS giữ dữ liệu ứng dụng trong `/DATA/AppData/<app>`, thư mục mà BombVault tự tìm ra, vì `DATA_ROOT_SEGMENTS` khớp `appdata` ở bất kỳ kiểu chữ nào.
- **MOS:** cài BombVault từ [MOS Hub](https://mos-official.net/apps.html?search=BombVault). Ở đó nó chạy với `PLATFORM=generic` và Host Data trên `/mnt/cache`.
- **Synology:** trong Container Manager, tạo một project từ tệp compose (DSM 7.2 trở lên).
- **Proxmox:** chạy nó trong một VM hoặc một container LXC có Docker.

Bỏ hết chú thích, tệp compose thông thường khá ngắn. Thay `./data` bằng thư mục trên máy chủ chứa dữ liệu các container của bạn và đặt `HOST_SOURCE_ROOT` thành cùng đường dẫn đó:

```yaml
services:
  bombvault:
    image: junkerderprovinz/bombvault:latest
    restart: unless-stopped
    hostname: bombvault
    container_name: bombvault
    volumes:
      - ./config:/config
      - /var/run/docker.sock:/var/run/docker.sock
      - ./data:/host/user
    environment:
      PLATFORM: generic
      HOST_SOURCE_ROOT: /host/user
    ports:
      - "3443:3443"
```

Các volume có tên của Docker nằm ngoài điểm gắn này được sao lưu qua một container phụ trợ tạm thời, nên không cần làm gì ở đây. Container phụ trợ cần capability `SYS_CHROOT`, mà Docker cấp trừ khi máy chủ bỏ nó đi. Trên máy chủ như vậy, hãy gắn một thư mục chứa cả dữ liệu của bạn lẫn gốc dữ liệu của Docker (`docker info -f '{{.DockerRootDir}}'`, thường là `/var/lib/docker`) và đặt `HOST_SOURCE_ROOT` trỏ tới thư mục đó. Trên hầu hết máy chủ, thư mục đó là `/`.

## Cập nhật {#update}

Container không tự thay chính nó, nên bạn cập nhật BombVault ở nơi bạn đã cài. **Cài đặt, Thông tin** cho biết khi có bản phát hành mới hơn, và **Có gì mới** hiện ghi chú của bản đó. Cài đặt của bạn trong `/config` và các bản sao lưu vẫn giữ nguyên. Hãy cập nhật khi không có bản sao lưu hay khôi phục nào đang chạy.

- **Unraid:** trong thẻ **Docker**, chọn **Check for Updates**, rồi **apply update** cạnh BombVault.
- **Docker Compose:** chạy `docker compose pull`, rồi `docker compose up -d`, trong thư mục chứa tệp compose của bạn.
- **TrueNAS SCALE, ZimaOS, CasaOS và MOS:** cập nhật ứng dụng trên trang ứng dụng của máy chủ, trang đó sẽ tải image mới hơn.

## Khóa {#the-one-required-setting}

BombVault không cần cài đặt nào để bắt đầu. Ở lần khởi động đầu, nó tạo một bí mật 32 byte, tức `APP_KEY`, và giữ trong `/config/app.key`, nên volume `/config` phải được giữ lại. Mật khẩu kho restic được dẫn xuất từ nó. `APP_KEY` do bạn tự đặt vẫn dùng được: BombVault tiếp nhận nó vào `/config/app.key` ở lần khởi động đầu và sau đó có thể bỏ biến này đi. Khi bạn đặt mật khẩu đăng nhập, tệp này chỉ mở được trên máy chủ này, xem [Một mật khẩu cho mọi thứ](configuration.md#one-password). Nếu biến và tệp chứa hai khóa khác nhau, BombVault từ chối khởi động và nêu tên cả hai, nên không có gì bị ghi đè.

!!! danger "Đừng đánh mất khóa của bạn"
    Đánh mất khóa khiến các bản sao lưu đã mã hóa của bạn không thể khôi phục được. Khi BombVault đã chạy, hãy đặt mật khẩu đăng nhập và tải **bộ khôi phục** trong **Cài đặt, Khôi phục** (xem [Off-site & khôi phục](offsite-recovery.md#recovery-kit)). Bộ này chứa khóa, mọi đích sao lưu và các lệnh restic. **Cài đặt, Bảo mật** cũng có thể hiện chính khóa.

Template cũng gắn kết Docker socket, flash (`/boot`) và gốc **Host Data** (`/mnt`) cho bạn. Cả *nguồn* và *đích* sao lưu đều nằm dưới Host Data. Để xem tham chiếu biến đầy đủ và thiết lập off-site, xem [Cấu hình](configuration.md).

## Lần chạy đầu tiên {#first-run}

![Trang chào mừng của một bản cài mới, với những gì BombVault tìm thấy trên máy chủ.](assets/screenshots/getting-started/welcome-dark.png#only-dark)
![Trang chào mừng của một bản cài mới, với những gì BombVault tìm thấy trên máy chủ.](assets/screenshots/getting-started/welcome-light.png#only-light)

1. Mở giao diện web tại `https://<your-unraid-ip>:3443` (chứng chỉ tự ký ngay từ đầu). Một bản cài mới mở ra trang **Chào mừng bạn đến với BombVault**, liệt kê những gì BombVault đã tìm thấy trên máy chủ.
2. Chọn **Bắt đầu thôi**. Trang Tổng quan khi đó hiện thẻ **Bước đầu tiên** với ba bước:
    1. **Chọn các mục**: bật những gì BombVault sao lưu (Containers, VMs, Flash, Thư mục, Tập dữ liệu ZFS, Tự sao lưu). **Chọn** mở danh sách các mục của một phần, nơi **Tạm dừng lịch trình** loại một mục ra. Các phần bạn bật ở đây chạy mỗi đêm, và bạn đổi điều đó trong **Cài đặt, Lịch trình**.
    2. **Thêm đích**: một nơi thứ hai cho các bản sao lưu. Mỗi phần đã có một thư mục trên máy chủ này, `/mnt/user/bombvault/{container,vms,flash,config,files,zfs}`, được tạo ở lần sao lưu đầu tiên. An toàn nhất là một đích thứ hai ngoài cơ sở, chẳng hạn Storage Box hoặc Backblaze B2.
    3. **Bản sao lưu đầu tiên**: sau đó nó tự chạy mỗi đêm. Thẻ này ở lại cho đến khi bản sao lưu đầu tiên hoàn tất.
3. Mở **Bản sao lưu** để xem mọi mục trong một danh sách. **Sao lưu tất cả ngay** bắt đầu một lượt chạy trên mọi phần đã bật, còn **Sao lưu ngay** trên trang của một mục chỉ sao lưu riêng mục đó.

![Thẻ Bước đầu tiên với ba bước của nó, bước thứ hai đang mở.](assets/screenshots/getting-started/first-steps-dark.png#only-dark)
![Thẻ Bước đầu tiên với ba bước của nó, bước thứ hai đang mở.](assets/screenshots/getting-started/first-steps-light.png#only-light)

Đã dùng BombVault trước đây? **Tôi đã có bản sao lưu** trên trang chào mở **Trình hướng dẫn khẩn cấp**, công cụ đưa cài đặt, container, VM và thư mục của một máy chủ bị mất trở lại. Xem [Off-site & khôi phục](offsite-recovery.md#emergency).

!!! tip "Tùy chọn: chọn một thứ tự sao lưu"
    Nếu một số container luôn cần được sao lưu trước những cái khác (ví dụ một cơ sở dữ liệu trước ứng dụng dùng nó), hãy mở thẻ **Thứ tự** trong **Cài đặt, Lịch trình** và kéo chúng vào trình tự bạn muốn. Các lần chạy theo lịch và lần sao lưu toàn bộ sau đó sẽ tuân theo thứ tự này. Bất cứ cái nào bạn để không xếp thứ tự thì được sao lưu theo kiểu quá hạn lâu nhất trước.

## Ví dụ: bản sao lưu container đầu tiên của bạn, từ đầu đến cuối {#example-first-backup}

Phần này đi qua một máy Unraid mới với vài container, trong đó có `plex`, cho đến khi bản sao lưu đầu tiên xong và bạn biết tìm nó ở đâu. Mất khoảng mười phút cộng với thời gian của bản sao lưu đầu tiên.

1. **Cài đặt.** Trong tab **Apps** của Unraid, tìm **BombVault** và bấm **Install**.
2. **Mở nó.** Vào `https://<your-unraid-ip>:3443` và chấp nhận chứng chỉ tự ký. **Chào mừng bạn đến với BombVault** liệt kê những gì nó tìm thấy, chẳng hạn 12 container, 2 VM và ổ flash.
3. **Bắt đầu thôi.** Trang tổng quan mở ra với thẻ **Bước đầu tiên**.
4. **Chọn các mục.** **Containers** được bật từ đầu. Hãy bật thêm những gì bạn muốn, chẳng hạn **Flash**. **Chọn** mở danh sách các container mà nó tìm thấy, nơi **Tạm dừng lịch trình** loại một cái ra, ví dụ một container thử nghiệm mà bạn không quan tâm. Các phần đã bật chạy mỗi đêm trong bản sao lưu toàn bộ.
5. **Thêm đích.** Mỗi phần đã có thư mục riêng trên máy chủ này, dưới `/mnt/user/bombvault`, nên bản sao lưu đầu tiên đã có chỗ để đi. Bước này thêm một nơi thứ hai, và nơi an toàn nhất là ngoài cơ sở. Bạn có thể làm ngay bây giờ với [ví dụ S3](offsite-recovery.md#example-s3), hoặc quay lại sau khi bản sao lưu đầu tiên xong. Thẻ này ở lại cho đến lúc đó.
6. **Bản sao lưu đầu tiên.** Mở **Bản sao lưu** và bấm **Sao lưu tất cả ngay**, hoặc chờ đến đêm. Vòng tròn trong phần đầu trạng thái chuyển thành vòng tiến trình và đếm các mục, chẳng hạn **Đang sao lưu: 3 trên 12**. Mỗi container bị dừng trong lúc dữ liệu của nó được đọc và khởi động lại ngay sau đó. Một container có dữ liệu nằm trên ZFS chỉ ngừng trong vài giây của một ảnh chụp. Bản sao lưu đầu tiên đọc mọi thứ nên lâu nhất. Các bản sau chỉ lưu những gì đã đổi.
7. **Kiểm tra.** Khi vòng tròn ghi **Mọi thứ đã được sao lưu**, mở **Lịch sử** trên trang tổng quan: mỗi container có một dòng xanh trong **Các lần chạy**. Mở **Bản sao lưu**, bấm `plex` và xem tab **Bản sao lưu** của nó: snapshot đầu tiên nằm ở đó, với **Cục bộ** là nơi giữ nó. Vài phút sau, tab **Xác minh** của nó hiện phép kiểm tra khôi phục, đã khôi phục một mẫu của bản sao lưu và đọc lại nó.
8. **Bảo vệ khóa.** Mở **Cài đặt, Bảo mật** và đặt mật khẩu đăng nhập. Rồi mở **Cài đặt, Khôi phục** và bấm **Tải bộ khôi phục** trong **Cho trường hợp khẩn cấp**. Cất tệp đó ngoài máy chủ. Lời nhắc **Lưu bộ khôi phục của bạn** trên trang tổng quan biến mất khi bạn bấm **Tôi đã cất giữ an toàn**.

Từ giờ các container được sao lưu mỗi đêm. Những bước tiếp theo nên làm, theo thứ tự này: một [đích sao lưu ngoài cơ sở](offsite-recovery.md#example-s3), để một máy chủ hỏng không kéo theo các bản sao lưu, rồi [thông báo](notifications.md), để lỗi đến được với bạn, rồi xem qua [Lịch trình](schedules.md) nếu 03:00 không hợp với bạn.

![Phần đầu trạng thái trong lúc bản sao lưu đầu tiên chạy, với vòng tiến trình và các trạm của nó.](assets/screenshots/getting-started/status-ring-dark.png#only-dark)
![Phần đầu trạng thái trong lúc bản sao lưu đầu tiên chạy, với vòng tiến trình và các trạm của nó.](assets/screenshots/getting-started/status-ring-light.png#only-light)

!!! note "Kiểm tra tích hợp máy chủ"
    Thẻ **Tích hợp máy chủ** trên Tổng quan kiểm tra mọi điểm gắn kết và CLI (Docker socket, libvirt, restic, qemu-img, rclone) và báo cáo bất kỳ phần nào bị thiếu, để bạn có thể xác nhận container được kết nối đúng cách trước khi tin cậy nó. Thẻ này nằm chờ trong **Tùy chỉnh** cho đến khi bạn thêm nó.

## Sao lưu một VPS dưới dạng node {#node}

Một VPS hoặc một máy chủ nhỏ khác có thể tham gia phiên bản này làm node, và phiên bản này sẽ lên kế hoạch cho các bản sao lưu của nó:

1. Đặt mật khẩu đăng nhập trong **Cài đặt, Bảo mật**, nếu bạn chưa đặt.
2. Cài BombVault trên máy chủ như trong [Máy chủ Docker thông thường](#generic-docker-host).
3. Tại đây, mở **Phiên bản**, chọn **Thêm**, chọn **Máy chủ có BombVault** rồi chọn **Tiếp**. **Hiện cụm từ** hiện mười hai từ sau khi bạn đăng nhập lại.
4. Trên máy chủ, mở **Cài đặt, Ghép nối**, chọn **Nhập cụm từ** và nhập mười hai từ. Cửa sổ ở đây sẽ báo máy chủ đã tham gia. Chọn **Tiếp**.
5. Chọn nơi gửi bản sao lưu của nó, như máy chủ nhận của phiên bản này, và khi nào nó sao lưu, rồi chọn **Xong**.

Khi node trả lời, thẻ của nó hiện **Đã kết nối** và các container của nó xuất hiện dưới **Bản sao lưu**. Một máy tính Windows hoặc Linux tham gia theo cách tương tự bằng [ứng dụng desktop](desktop.md#join). [Node](nodes.md) đi qua từng bước với một ví dụ.

## Tìm đường {#navigation}

![Cài đặt dưới dạng các ô, với các thẻ của ô được chọn bên cạnh. Mỗi thay đổi được ghi ngay khi bạn thực hiện.](assets/screenshots/getting-started/settings-rail-dark.png#only-dark)
![Cài đặt dưới dạng các ô, với các thẻ của ô được chọn bên cạnh. Mỗi thay đổi được ghi ngay khi bạn thực hiện.](assets/screenshots/getting-started/settings-rail-light.png#only-light)

*Cài đặt dưới dạng các ô, với các thẻ của ô được chọn bên cạnh. Mỗi thay đổi được ghi ngay khi bạn thực hiện.*

Thanh bên có **Tổng quan**, **Bất thường** (khi bật phát hiện bất thường), **Bản sao lưu**, **Khôi phục**, **Đích sao lưu** và, bên dưới **Đăng xuất**, **Cài đặt**. **Phiên bản** xuất hiện thêm khi **Nhiều máy chủ** bật một phần của nhóm, còn **Ảnh chụp** xuất hiện khi phần VMs hoặc Tập dữ liệu ZFS đang bật. Hành động chính của một trang nổi ở dưới cùng bên phải, còn **Thêm** chứa những hành động hiếm dùng. Trên điện thoại, thanh chứa Tổng quan, Bản sao lưu, Khôi phục và Đích sao lưu. Biểu tượng bánh răng ở trên cùng bên phải mở phần cài đặt, nơi cũng có **Bất thường** và **Đăng xuất**.

Các trang và phần cài đặt dùng toàn bộ chiều rộng cửa sổ. Một cửa sổ giữ các nút của nó ở chân, nút đi tiếp nằm bên phải. Trên điện thoại, một chân có hơn ba nút giữ lại lối thoát và hành động chính, còn các nút khác nằm dưới **Thêm**.

![Phần cài đặt trên điện thoại, với thanh ở dưới cùng.](assets/screenshots/getting-started/phone-more-dark.png#only-dark)
![Phần cài đặt trên điện thoại, với thanh ở dưới cùng.](assets/screenshots/getting-started/phone-more-light.png#only-light)

- **Tổng quan** cho biết mọi thứ đã được sao lưu chưa và có gì cần bạn xử lý. Xem [Tổng quan](overview.md).
- **Bản sao lưu** liệt kê mọi container, VM, bộ thư mục, ổ flash, mọi tập dữ liệu ZFS và mục tự sao lưu. Các ô phía trên danh sách chọn một loại, còn **Bộ lọc**, **Sắp xếp** và **Tìm kiếm** thu hẹp danh sách. Mỗi mục có một trang riêng với ba tab: **Bản sao lưu**, **Cài đặt** và **Xác minh**. Một nút quay lại ở bên trái biểu tượng của mục dẫn về danh sách. Xem [Bản sao lưu và các mục](backups.md).
- **Khôi phục** là một trang cho mọi thứ: chọn một phần, tìm một mục và chọn một bản sao lưu. Trình hướng dẫn khẩn cấp và các nguồn khác cũng bắt đầu từ đây. Xem [Khôi phục](restore.md).
- **Cài đặt** gồm mười lăm ô: Chung, Giao diện, Thông báo, Lịch trình, Đích sao lưu, Khôi phục, Xác minh, Ảnh chụp, Phiên bản, Bảo mật, Ghép nối, Tích hợp, Ứng dụng, Hệ thống và Thông tin. Xem [Cài đặt](settings.md). Nhấn `/` để tìm trong tất cả, kể cả theo tên mà các trang từng có ở các phiên bản trước. Ctrl+K (Cmd+K trên Mac) mở tìm nhanh trong mọi trang, cài đặt và mục. Kéo các ô vào thứ tự riêng của bạn trong **Giao diện**. Khi một cột ô bên cạnh trang sẽ làm trang quá hẹp, như trong cửa sổ rộng khoảng 1200 pixel, các ô trở thành một dải phía trên trang và cuộn ngang được. Trên điện thoại, các ô là một danh sách và mỗi ô mở một trang riêng.
- **Đích sao lưu**, **Phiên bản** và **Ảnh chụp** là các ô cài đặt có trang riêng. **Hiện cả trong thanh bên** trên ô của chúng quyết định chúng có hiện cả trong thanh bên hay không.

Không có gì có nút Lưu và không có gì bung ra: những thứ hiếm dùng có thẻ riêng hoặc một cửa sổ, và phần giải thích nằm trong các bong bóng (i). Sau một bản cập nhật, một cửa sổ tự mở với một thẻ cho mỗi bản phát hành kể từ phiên bản trước của bạn, và các chấm xanh đánh dấu những gì đã đổi. Một cú nhấp sẽ ẩn chấm. **Có gì mới** trong thẻ Phiên bản dưới **Cài đặt, Thông tin** đếm những gì bạn chưa xem và mở lại cửa sổ đó, với ghi chú phát hành của từng bản và các thay đổi của nó kèm **Đi tới đó**.

## Dựng từ mã nguồn {#build-from-source}

BombVault là một tệp nhị phân Go tĩnh duy nhất phục vụ một JSON API và một giao diện React được nhúng sẵn. Hãy dựng giao diện trước, rồi chạy tệp nhị phân:

```bash
npm --prefix web ci
npm --prefix web run build     # ghi ra web/dist, thứ mà tệp nhị phân nhúng vào
export APP_KEY=$(openssl rand -hex 32)
go test ./...                  # kiểm thử đơn vị và tích hợp, có một vòng restic thật
golangci-lint run ./...
go run ./cmd/bombvault         # phục vụ https://localhost:3443 với chứng chỉ tự ký
```

`go run` cũng cần bản dựng giao diện. Kho mã chỉ theo dõi một tệp đánh dấu rỗng dưới `web/dist`, nên nếu không chạy `npm --prefix web run build` thì tệp nhị phân không nhúng gì và trả lời `500 SPA index not found`, điều này là bình thường. Docker, libvirt và Unraid không thể kiểm thử trong CI, nên trước khi mở pull request, hãy kiểm tra các điểm gắn kết, restic và liên kết SSH của VM trên một máy chủ thật bằng thẻ **Tích hợp máy chủ** của Tổng quan (hoặc `GET /api/spike`).

## Bước tiếp theo {#next-steps}

- Thêm một hoặc nhiều đích sao lưu ngoài cơ sở (mỗi phần có thể sao chép tới nhiều đích cùng lúc) và lưu bộ khôi phục của bạn, như mô tả trong **[Off-site & khôi phục](offsite-recovery.md)**. [Ví dụ S3](offsite-recovery.md#example-s3) đi qua một trường hợp.
- Hãy chắc chắn lỗi đến được với bạn bằng **[Thông báo](notifications.md)**.
- Xem khi nào mọi thứ chạy trong **[Lịch trình](schedules.md)**.
- Sao lưu điện thoại và chăm sóc các máy chủ trong nhóm của bạn ngay từ đó với **[Ứng dụng Android](android.md)**.
- Sao lưu một VPS từ đây bằng một **[node](nodes.md)**.
- Các **[ví dụ thực hành](guides.md)** đi qua những việc thường gặp, và **[Tính năng](features.md)** liệt kê mọi thứ BombVault làm.
- Nhân bản một thiết lập hay chuyển sang một máy mới? Mang toàn bộ cấu hình của bạn theo với thẻ **Sao lưu tự động**. Xem [Cấu hình](configuration.md#portable-settings-export-and-import).
- Gặp trục trặc? Xem **[Khắc phục sự cố](troubleshooting.md)**.

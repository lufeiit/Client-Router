# Router LFExp

路由器透明代理客户端：自带 `mihomo-lfexp` 内核快照，通过 v2board（LFExp 协议）拉取加密订阅，在内存中组装配置并注入内核，配合 FlClash 风格的局域网 Web 管理面板。与桌面/移动端 FlClash 同属一套面板生态（同品牌、同账号体系、同 OSS 配置格式）。

```text
局域网浏览器 → lfrouterd Web API ─→ lfrouterd ─加密 Unix socket→ mihomo-lfexp
                                     │                              （数据面：tproxy/tun/redirect）
                                     ├ 加密状态 state.enc（0600）
                                     └ 面板 API / 订阅下载 / 站点镜像更新
```

---

## 安装

装完只需两件事：打开安装器打印的 Web 地址 → 用面板账号登录。订阅拉取、节点选择、透明代理开关全部在面板完成。

### 1. 一行命令（推荐）

命令里的 `BASE` 是**镜像根**——脚本、内核包、版本号、校验全部基于它，换镜像只改这一处。

```sh
BASE=https://soft.8888885.xyz/lfexp/router
curl -fsSL "$BASE/install-lufeicloud.sh" | CORE_BASE="$BASE" sh -s
```

`install-lufeicloud.sh` 是**品牌固化版**（品牌、服务名、安装目录都已内置），命令里不用再写 `--brand`。换品牌就换文件名：

| 品牌 | 安装器 | 通用写法 |
|---|---|---|
| 路飞Cloud | `install-lufeicloud.sh` | `install.sh` + `--brand lufeicloud` |
| 迷途云 | `install-straycloud.sh` | `install.sh` + `--brand straycloud` |

通用安装器写法（品牌作为参数，便于换镜像/换品牌脚本化）：

```sh
BASE=https://soft.8888885.xyz/lfexp/router
curl -fsSL "$BASE/install.sh" | CORE_BASE="$BASE" sh -s -- --brand lufeicloud
```

### 2. 网络不稳 / 要排障：落盘式

下载与执行分开——卡在哪一步一眼可见，下载失败不会执行空脚本：

```sh
BASE=https://soft.8888885.xyz/lfexp/router
curl -fsSL "$BASE/install.sh" -o /tmp/ri.sh && CORE_BASE="$BASE" sh /tmp/ri.sh --brand lufeicloud
```

没有 `curl` 的设备（OpenWrt 常见）用 `wget`：

```sh
BASE=https://soft.8888885.xyz/lfexp/router
wget -qO /tmp/ri.sh "$BASE/install.sh" && CORE_BASE="$BASE" sh /tmp/ri.sh --brand lufeicloud
```

### 3. 老路由 / 没有 CA 根证书

| 现象 | 原因 | 处理 |
|---|---|---|
| `curl: (60) SSL certificate problem` | 设备没有 CA 根证书 | `curl -k` + `CORE_INSECURE=1` |
| `wget: not an http or ftp url` | 老 BusyBox wget 没编译 HTTPS | 改用 `curl -k`，或用 http 镜像 |

```sh
BASE=https://soft.8888885.xyz/lfexp/router
curl -kfsSL "$BASE/install.sh" | CORE_INSECURE=1 CORE_BASE="$BASE" sh -s -- --brand lufeicloud
```

`CORE_INSECURE=1` 会写进 `runtime.env`，之后运行时的内核更新同样免证书，不会重启后又报错。

### 4. 离线整包（无外网 / 大设备）

Release 页每个架构都有一个整包，解压即自带内核与安装器，安装过程零下载：

```sh
tar -xzf router-lfexp-<版本>-linux-<架构>.tar.gz
cd router-lfexp && sh scripts/install.sh --brand lufeicloud
```

### 5. 局域网暂存（开发/验证用）

改完代码不必先推公网镜像：本地把 `dist/publish` 用 HTTP 暴露出来，设备直连下载，秒级：

```sh
sh scripts/build-release.sh all
sh scripts/stage-server.sh start          # 默认 8098，打印本机 IP
# 设备端：BASE=http://<本机IP>:8098
```

`stage-server.sh` 优先用 busybox httpd（支持 Range，设备侧可续传）；只有 python3 时会退化成不支持续传。

### 6. 只体检、不动系统

任意命令末尾加 `--detect-only`：只打印平台探测结果与安装计划，不修改任何东西。

```sh
BASE=https://soft.8888885.xyz/lfexp/router
curl -fsSL "$BASE/install.sh" -o /tmp/ri.sh && CORE_BASE="$BASE" sh /tmp/ri.sh --brand lufeicloud --detect-only
```

### 支持矩阵

8 个架构交叉编译，同一份源码、同一套安装器：

| 架构 | 包名后缀 | 常见设备 |
|---|---|---|
| `amd64` | `-linux-amd64` | x86_64 软路由、PC、NAS、虚拟机 |
| `386` | `-linux-386` | 32 位 x86 老机器 |
| `arm64` | `-linux-arm64` | ARMv8：树莓派 3/4/5、N1、多数 ARM 软路由 |
| `armv7` | `-linux-armv7` | ARMv7：树莓派 2、部分 ARM 路由 |
| `armv5` | `-linux-armv5` | 老 ARM 设备 |
| `mipsle-softfloat` | `-linux-mipsle-softfloat` | MT7620/7621/7628：小米路由 3G/4A、Newifi、K2P |
| `mipsle-hardfloat` | `-linux-mipsle-hardfloat` | MT7621 硬浮点：K2P、小米 3G |
| `mips-softfloat` | `-linux-mips-softfloat` | 大端 MIPS（少见） |

平台与启动方式：OpenWrt/procd、小米 miwifi、华硕 Merlin、Padavan、NETGEAR、systemd（系统/用户级）、OpenRC、s6、容器、crontab 兜底。只读 rootfs、精简 busybox（无 `install`/`nohup`/`od`/`sha256sum`）、无 CA 证书、老 curl 均有自适应路径。

透明代理模式 `auto` 探测顺序：`tproxy`（TCP+UDP）→ `tun`（只需 `/dev/net/tun`）→ `redirect`（TCP+DNS）→ `off`，结果写入 `runtime.env`。

### 安装之后

- 安装目录 `/opt/router-lfexp`（`current` 原子符号链接指向当前版本）
- 控制命令 `router-lfexp-control start|stop|restart|status`
- 卸载默认**保留**加密账户状态；显式 `--purge-data` 才删除
- 小米等只读 rootfs 设备落在 `/data/router-lfexp*`，内核在 `/tmp`（重启自动重下）

---

## 核心特性

**透明代理**
- 三种拦截模式自动降级：`tproxy`（nftables/iptables TPROXY）→ `tun`（只需 `/dev/net/tun`）→ `redirect`（REDIRECT，仅 TCP+DNS）
- IPv4/IPv6 独立开关；fake-ip 网段守卫；DoH/QUIC 阻断开关（防客户端加密 DNS 绕过内核分流）
- 设备黑白名单（IP/CIDR/MAC，任一命中即生效）与单设备 UDP 并发 P2P 保护（超阈值自动旁路，10 分钟自愈）
- conntrack 自愈守护：上游网关重启导致的连接跟踪表爆满自动扩容/清理

**管理面板（FlClash 风格 Web UI）**
- 仪表盘（实时速率/本次运行累计/流量配额）、商店下单支付、用户中心（订单/工单/邀请/钱包/解锁检测）
- 策略组节点切换（可即时断开该组旧连接）、延时测速、内核内存治理联动（会话共享/配额预览）
- 域名 → 局域网 IP 覆盖表（设备配公共 DNS 也能用域名访问内网服务）

**安全模型**
- 订阅与运行配置只以密文落盘（encrypt-then-MAC，0600），最终 YAML 仅存在于内存
- 配置经加密 Unix socket 注入内核（socket 0600 + 同 UID 校验）；Mihomo 控制器仅监听环回
- 严格模式（可选）：更新/账户操作/登出等敏感端点在会话 + CSRF 之上要求使用者自设的管理验证密码二次验证（10 分钟内免重复输入）
- 更新链路：明文安装脚本 + 镜像地址不固定（多镜像随时增减换域名）；「不让别人用」由面板侧设备组 key 管控——换 key 面板即拒绝节点连接
- `REQUIRE_HTTPS` 开关 + `LF.PEM` 双根信任包：面板/升级地址迁移 https 后打开即强制加密传输。信任包（`config/ca/LF.PEM`：`CN=LF-V1 Root CA` + `CN=LFExp DoT CA`）随包安装进 `<data_dir>/certs/LF.PEM`，且每次启动按内容比对刷新——换根只要更新包内这份，升级/重装都会带上

**设备兼容与资源治理**
- 小闪存设备：内核独立按架构下载（`tar.gz`/`gz`/`raw`/`upx` 四形态），可仅存 `/tmp`、重启重下
- 内核内存治理（配额分层 + 闸门）、Go 堆软上限可调、geo 库 full/lite 双档（lite <1MB）
- 设备硬件绑定：`machine-id` → `product_uuid` → 网卡 MAC 三级兜底（OpenWrt/小米/Padavan 常常前两者都没有），升级/重装不额外占设备数

**多品牌**
- `site_brands.yaml` 单一数据源生成各品牌配置（OSS 地址密文存储），数据目录按品牌隔离；OSS 远程配置支持 Ed25519 签名（`require_sig` 声明时验签失败即拒绝解密）

**诊断上报**
- 面板下发 `diag_report` 开关后，订阅失败时自动上报脱敏诊断（IP 一律打码），7 天租约、失败指数退避封顶 30 分钟；未开启时零上传

---

## 开发

```sh
go test ./cmd/... ./internal/...          # 全量测试（版本一致性守卫也在其中）
sh scripts/build-release.sh amd64         # 单架构发布包；all = 全 8 架构
sh scripts/build-release.sh list          # 支持的架构清单
bash scripts/ci/assert-artifacts.sh 1.0.19 dist   # 产物断言（架构/品牌/ELF/MANIFEST）
```

- 版本号唯一来源是根目录 `VERSION` 文件（路由端与内核端注入同一值，`cmd/lfrouterd/version_test.go` 守卫与 main.go 默认值一致）；必须 x.y.z 纯数字
- 内核快照在 `core/mihomo-lfexp`（独立 go module，路由器默认 `-tags standalone`，不带 gvisor）
- `internal/` 按职责分包：`web`（面板）、`manager`/`orchestrator`（状态与编排）、`v2board`（面板协议）、`firewall`/`netsafe`（拦截与自愈）、`updater`（更新链路）、`brand`/`adminpass`/`trust`（品牌/验证密码/https 信任）、`notice`/`diag`（用户提示与诊断上报）等

---

## 发版与镜像

发版是 CHANGELOG 驱动的，一条命令到底：

```sh
vim CHANGELOG.md            # 新版本章节写在最顶部
sh scripts/release.sh 1.0.19
```

tag 触发 CI（`.gitea/workflows/release.yml`），**全自动**完成：

1. 校验 tag 与 `VERSION` 一致
2. `go test ./cmd/... ./internal/...`
3. `scripts/build-release.sh all` —— 8 架构交叉编译 + 多形态内核
4. 产物断言：架构齐全、**ELF 头核对目标架构**（治 mipsle 编成大端这类静默错配）、每个包内所有品牌齐全、MANIFEST 逐行校验
5. 以 CHANGELOG 章节为描述创建 Gitea Release，上传 8 个架构包 + `SHA256SUMS`
6. **同步站点镜像分支** `release-<slug>`（客户实际下载源），推之前再自检一遍
7. 断言镜像分支的 `version` 已指向本轮

镜像分支就是镜像根，结构固定：

| 路径 | 内容 |
|---|---|
| `install.sh` / `install-<slug>.sh` | 通用 / 品牌固化安装器 |
| `stable/<arch>/` | 内核多形态（当前版本） |
| `full/` | 整包（保留最近 3 个版本，可回滚） |
| `MANIFEST` / `version` / `install-quickstart.md` | 校验、版本、客户文档 |

**公网镜像站**（客户实际下载的那个）是最后一步，一条命令：

```sh
MIRROR_TARGET=cc-lufei:/www/wwwroot/soft/lfexp/router \
BASE_URL=https://soft.8888885.xyz/lfexp/router \
sh scripts/push-mirror.sh
```

它只增不删（镜像站上的 `install-lan.sh` 这类额外文件不会被清掉），`full/` 按
`FULL_KEEP`（默认 3）显式清理旧版本，推完自动 curl 校验线上 `version` 与关键文件。
这一步**不在 CI 里**：镜像站在跳板机后面，runner 到不了，得在能连镜像站的机器上跑。

需要往其它独立下载源分发多形态内核时用 `scripts/upload-release.sh`（rsync/scp/rclone）。
完整流程、版本号四处对账与踩坑记录见 [docs/RELEASE.md](docs/RELEASE.md)。

---

## 文档

| 文档 | 内容 |
|---|---|
| [docs/install-quickstart.md](docs/install-quickstart.md) | 安装命令速查与排障（面向使用者，随镜像分发） |
| [docs/architecture.md](docs/architecture.md) | 进程边界、加密载荷格式、首里程碑非目标 |
| [docs/brand-config.md](docs/brand-config.md) | 品牌配置格式、加密与数据隔离 |
| [docs/brand-oss-setup.md](docs/brand-oss-setup.md) | OSS 地址变更流程（发布端操作手册） |
| [docs/RELEASE.md](docs/RELEASE.md) | 发版指南：流程、版本号对账、CI 说明与踩坑记录 |
| [docs/RELEASE_POLICY.md](docs/RELEASE_POLICY.md) | 发布产物保留约定（stable 只留当前版等） |
| [docs/build-host.md](docs/build-host.md) | 构建机环境手册（runner/token/换机重建清单） |

---

## 安全边界声明

- 订阅仅保留面板返回的加密响应；最终 Mihomo YAML 只在内存中组装，加密认证后送入内核，内核解密后直接解析、不落 `config.yaml`
- 面板密码永不存储；`state.enc` 保留站点元数据、`auth_data`、订阅密钥与订阅密文（全部加密）
- 该模型防止明文订阅/运行配置留在持久存储；不能防御已被攻破的 root 账户或被替换的运行时二进制

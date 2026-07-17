# linux_ntfs — 在 Linux 上写入 Windows Hidden/System 属性（Go Demo）

目标：

```text
Linux (ntfs-3g 挂载的 NTFS)
        │
        │  写入 FILE_ATTRIBUTE_HIDDEN | SYSTEM
        ▼
NTFS 元数据 (DOS attributes)
        │
        ▼
插到 Windows / 挂载该卷 → 仍显示 隐藏 + 系统
```

## 结论

| 做法 | Windows 上是否有效 |
|------|-------------------|
| ext4 上建文件 / 改名 `.xxx` | ❌ |
| WSL `/mnt/c` 写 `user.DOSATTRIB` | ❌（旁路 xattr，不是真 NTFS 属性） |
| **ntfs-3g 挂载 NTFS，写 `system.ntfs_attrib`** | ✅ |
| zip/tar/scp 传文件 | ❌（元数据会丢） |

**没有**发现成熟的“跨平台一键生成 Windows Hidden/System”Go 大项目。可靠组合：

- Go + [`github.com/pkg/xattr`](https://github.com/pkg/xattr)
- Linux **ntfs-3g** 挂载的真实 NTFS 卷/镜像
- xattr 名：`system.ntfs_attrib`（小端 `uint32`，位定义同 Windows `FILE_ATTRIBUTE_*`）

相关：

- [ntfs-3g](https://github.com/tuxera/ntfs-3g)
- [github.com/iwdgo/fileattributes](https://pkg.go.dev/github.com/iwdgo/fileattributes) — 仅 Windows API

## 属性位

```text
READONLY = 0x01
HIDDEN   = 0x02
SYSTEM   = 0x04
ARCHIVE  = 0x20

hidden + system + archive = 0x26
```

ntfs-3g：

```text
system.ntfs_attrib      # LE uint32  ← 本项目使用
system.ntfs_attrib_be   # BE uint32
```

## 依赖

```bash
sudo apt install ntfs-3g attr golang-go
```

## 构建

```bash
cd /root/Work/linux_ntfs
go mod tidy
go build -o bin/winattr ./cmd/winattr
```

## 一键 Demo（已在本机验证通过）

```bash
./scripts/demo.sh
```

会：

1. 创建 32MB NTFS 镜像 `.demo-ntfs/disk.img`
2. `ntfs-3g` 挂载
3. 用 Go 写入 Hidden/System
4. 卸载再只读挂载，确认属性仍在

示例输出：

```text
secret.dll       flags HSA   # 0x26 HIDDEN|SYSTEM|ARCHIVE
only_hidden.txt  flags HA    # 0x22
normal.txt       flags A     # 0x20
OK: NTFS DOS attributes persisted across remount.
```

把镜像挂到 Windows 后：

```bat
attrib X:\secret.dll
REM 期望: A H S
```

## 手动用法

```bash
sudo mkdir -p /mnt/ntfs
sudo ntfs-3g /dev/sdX1 /mnt/ntfs
# 或: sudo ntfs-3g disk.img /mnt/ntfs

./bin/winattr create --hidden --system -c "payload" /mnt/ntfs/secret.dll
./bin/winattr get /mnt/ntfs/secret.dll
./bin/winattr set --hidden --system /mnt/ntfs/foo.txt
```

路径可放在 flag 前或后。

## 项目结构

```text
linux_ntfs/
├── cmd/winattr/main.go           # CLI
├── internal/ntfsattr/ntfsattr.go # 读写 system.ntfs_attrib
├── scripts/demo.sh               # 镜像端到端验证
├── go.mod
└── README.md
```

## 库用法

```go
import "linux_ntfs/internal/ntfsattr"

attr, err := ntfsattr.CreateFile("/mnt/ntfs/a.dll", "data", true, true)
// attr.Hidden && attr.System
```

## 常见坑

1. **必须在 NTFS + ntfs-3g 上操作**（ext4 / WSL `/mnt/c` 无效）
2. **普通传输会丢属性**（zip/tar/scp）
3. **`user.DOSATTRIB` ≠ 真正 Windows DOS attribute**（本 demo 用 `system.ntfs_attrib`）

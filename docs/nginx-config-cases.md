# nginx 配置联动修改案例

本文回答一个具体问题：**联动 nginx 后，不同结构的 nginx 配置分别是怎么被注释和恢复的？**

内容只讲配置文件本身的形态与改法，不展开批次编排流程。所有示例均以 `10.0.0.20:8080`、`10.0.0.11:8080` 等实例地址为例。

---

## 1. 两条总规则

1. Agent 只会修改两类位置：
   - `location` 块
   - `upstream` 块内的 `server` 行
2. 注释方式统一为：在目标范围首尾插入成对标记，并把范围内每个非空行加上一层 `# `；恢复时找到该地址的标记对，去掉一层 `# ` 和标记本身。

标记格式：

```nginx
# >>> nacos-switch disable <地址> >>>
...被注释的内容...
# <<< nacos-switch disable <<<
```

- 标记行固定顶格，不继承原缩进。
- 标记中的地址使用操作时传入的 `IP:端口`，不是配置文件里实际写的地址（回环兜底场景尤其要注意）。
- 兼容旧标记前缀 `# >>> nacos-batch-toggle disable ... >>>`。

---

## 2. 场景总览

| 配置结构 | 修改对象 | 注释范围 | 找不到时 |
| --- | --- | --- | --- |
| 只有 location，直接 `proxy_pass IP:端口` | location | 整个 location 块 | `notFound`，不改文件 |
| 多个 location 指向同一地址 | 每个 location | 每个 location 块各一对标记 | `notFound`，不改文件 |
| upstream 有多个 server + location 引用 upstream | upstream 的 server 行 | 只注释命中的那一行 | `notFound`，不改文件 |
| upstream 只有 1 个 server + location 引用 upstream | location | 所有引用该 upstream 的 location 块 | `notFound`，不改文件 |
| upstream 只有 1 个 server + 无 location 引用 | 无 | 不改文件 | `notFound` |
| 同一地址同时出现在 location 和 upstream | 两类位置 | 分别注释 | `notFound`，不改文件 |
| nginx 写 `127.0.0.1:端口`，Nacos 注册内网 IP | location / upstream | 同上述规则，标记写 Nacos 地址 | 精确地址和回环都未命中时 `notFound` |
| 多文件 / 通配符 | 每个文件分别处理 | 每个文件独立标记 | 任一文件失败则整体回滚 |
| 范围内已有注释、空行、行内块 | 保持原样 | 注释只加一层 `# ` | — |

---

## 3. 例 1：只有 location 块，直接 proxy_pass 实例地址

**原始配置**

```nginx
server {
    listen 80;
    server_name api.example.com;

    location /order/ {
        proxy_set_header Host $host;
        proxy_pass http://10.0.0.20:8080;
    }
}
```

**执行 `disable 10.0.0.20:8080` 后**

```nginx
server {
    listen 80;
    server_name api.example.com;

# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /order/ {
#         proxy_set_header Host $host;
#         proxy_pass http://10.0.0.20:8080;
#     }
# <<< nacos-switch disable <<<
}
```

**恢复**

执行 `enable 10.0.0.20:8080`，逐字符还原为原始配置，包括缩进、CRLF 和文件末尾无换行的情况。

规则：

- 从 `location` 行到配对的 `}`，整块注释。
- 块内 `proxy_set_header`、`proxy_read_timeout` 等所有非空行都会加 `# `。
- 空行保持空行，不加 `#`。

---

## 4. 例 2：同一个文件里多个 location 指向同一地址

**原始配置**

```nginx
server {
    location /order/ {
        proxy_pass http://10.0.0.20:8080;
    }

    location /user/ {
        proxy_pass http://10.0.0.20:8080;
    }
}
```

**执行 `disable 10.0.0.20:8080` 后**

```nginx
server {
# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /order/ {
#         proxy_pass http://10.0.0.20:8080;
#     }
# <<< nacos-switch disable <<<

# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /user/ {
#         proxy_pass http://10.0.0.20:8080;
#     }
# <<< nacos-switch disable <<<
}
```

**恢复**

按地址扫描整个文件，所有该地址的标记对都会还原。

规则：

- 每个命中的 location 各有一对独立标记。
- 多个区间按行号从下往上处理，避免插入标记后上面的行号漂移。
- 最终文件中标记仍按原始从上到下的顺序出现。

---

## 5. 例 3：upstream 有多个 server，location 引用 upstream

**原始配置**

```nginx
upstream order_pool {
    server 10.0.0.11:8080 weight=2;
    server 10.0.0.12:8080;
    server 10.0.0.13:8080 backup;
}

server {
    listen 80;
    location /order/ {
        proxy_pass http://order_pool;
    }
}
```

**执行 `disable 10.0.0.11:8080` 后**

```nginx
upstream order_pool {
# >>> nacos-switch disable 10.0.0.11:8080 >>>
#     server 10.0.0.11:8080 weight=2;
# <<< nacos-switch disable <<<
    server 10.0.0.12:8080;
    server 10.0.0.13:8080 backup;
}

server {
    listen 80;
    location /order/ {
        proxy_pass http://order_pool;
    }
}
```

**恢复**

执行 `enable 10.0.0.11:8080`，只还原这一行。

规则：

- upstream 内 `server` 指令数量大于 1 时，只注释命中的那一行。
- `weight`、`backup`、`max_fails` 等参数原样保留在被注释行里。
- location 完全不动，剩下的 server 继续承载流量。
- 已注释的 `server` 行不计入数量，也不会被再次匹配。

---

## 6. 例 4：upstream 只有 1 个 server，location 引用它

**原始配置**

```nginx
upstream order_pool {
    server 10.0.0.11:8080;
}

server {
    listen 80;
    location /order/ {
        proxy_pass http://order_pool;
        proxy_read_timeout 30s;
    }
}
```

**执行 `disable 10.0.0.11:8080` 后**

```nginx
upstream order_pool {
    server 10.0.0.11:8080;
}

server {
    listen 80;
# >>> nacos-switch disable 10.0.0.11:8080 >>>
#     location /order/ {
#         proxy_pass http://order_pool;
#         proxy_read_timeout 30s;
#     }
# <<< nacos-switch disable <<<
}
```

**恢复**

执行 `enable 10.0.0.11:8080`，还原 location 块，upstream 行始终未动。

注意这里与例 3 相反：

- upstream 里的 `server` 行没有被注释。
- 注释的是引用该 upstream 的 location 块。

原因是：如果直接注释掉 upstream 里唯一的 server，`upstream` 会变成空块，`nginx -t` 会报 `no servers are inside upstream`，配置非法。因此改为摘掉入口 location，upstream 保留但不再被访问。

如果多个 location 都 `proxy_pass http://order_pool`，这些 location 会全部被注释。

---

## 7. 例 5：upstream 只有 1 个 server，但没有任何 location 引用

**原始配置**

```nginx
upstream order_pool {
    server 10.0.0.11:8080;
}
```

执行 `disable 10.0.0.11:8080`：

- 返回 `notFound: true`
- 文件一个字节都不改

这是「单 server upstream 又没有引用时，宁可不改，也不生成空 upstream」的保护逻辑。

同样，如果引用它的 location 写在 `confPath` 未覆盖的另一个文件里，Agent 看不到引用，也会返回 `notFound`。Agent 不会解析 `include`，所以 `confPath` 必须覆盖真正写配置的文件。

---

## 8. 例 6：同一地址同时出现在 location 和 upstream 里

**原始配置**

```nginx
upstream order_pool {
    server 10.0.0.11:8080;
    server 10.0.0.12:8080;
}

server {
    location /health/ {
        proxy_pass http://10.0.0.11:8080/health;
    }

    location /order/ {
        proxy_pass http://order_pool;
    }
}
```

**执行 `disable 10.0.0.11:8080` 后**

```nginx
upstream order_pool {
# >>> nacos-switch disable 10.0.0.11:8080 >>>
#     server 10.0.0.11:8080;
# <<< nacos-switch disable <<<
    server 10.0.0.12:8080;
}

server {
# >>> nacos-switch disable 10.0.0.11:8080 >>>
#     location /health/ {
#         proxy_pass http://10.0.0.11:8080/health;
#     }
# <<< nacos-switch disable <<<
    location /order/ {
        proxy_pass http://order_pool;
    }
}
```

**恢复**

执行 `enable 10.0.0.11:8080`，两处一起还原。

规则：

- 采集阶段会同时得到「location 命中」和「upstream server 行命中」。
- 该 upstream 有 2 个 server，所以 server 行只注释自己。
- `/health/` 直接写了地址，整块注释。
- `/order/` 继续走剩下的 `10.0.0.12:8080`。

---

## 9. 例 7：nginx 写的是 127.0.0.1，Nacos 注册的是内网 IP

**原始配置**

```nginx
server {
    location /order/ {
        proxy_pass http://127.0.0.1:8080;
    }
}
```

**执行 `disable 10.0.0.20:8080` 后**

```nginx
server {
# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /order/ {
#         proxy_pass http://127.0.0.1:8080;
#     }
# <<< nacos-switch disable <<<
}
```

**恢复**

执行 `enable 10.0.0.20:8080`，按标记里的 Nacos 地址恢复。

规则：

- 先按 `10.0.0.20:8080` 精确匹配；该文件里找不到时，再用 `127.0.0.1:8080` 兜底匹配。
- 标记里写的仍然是 Nacos 的原始地址 `10.0.0.20:8080`。
- 兜底按文件生效：某个文件里已有精确命中，就不会再把该文件里的回环地址一起注释。
- 风险：同一台机器上 `127.0.0.1:8080` 同时对应多个业务时会被一起命中，需要人工确认。

---

## 10. 例 8：范围里本来就有注释和空行

**原始配置**

```nginx
location /order/ {

    # 灰度说明
    proxy_pass http://10.0.0.20:8080;

}
```

**执行 `disable 10.0.0.20:8080` 后**

```nginx
# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /order/ {

#     # 灰度说明
#         proxy_pass http://10.0.0.20:8080;

#     }
# <<< nacos-switch disable <<<
```

**恢复**

执行 `enable 10.0.0.20:8080`，原始空行、注释和顺序完全还原。

规则：

- 空行保持空行，不加 `#`。
- 原有注释行会被再加一层 `# `，变成 `#     # 灰度说明`。
- 恢复时只去掉一层 `# `，原来的注释不会变成有效配置。

---

## 11. 例 9：location 写在一行里

**原始配置**

```nginx
server {
    location /api/ { proxy_pass http://10.0.0.20:8080; }
}
```

**执行 `disable 10.0.0.20:8080` 后**

```nginx
server {
# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /api/ { proxy_pass http://10.0.0.20:8080; }
# <<< nacos-switch disable <<<
}
```

**恢复**

执行 `enable 10.0.0.20:8080`，整行还原。

规则：花括号计数在同一行内完成 `{` 和 `}`，范围就是这一行。

---

## 12. 例 10：多个配置文件 / 通配符

假设 `confPath` 配置为：

```text
/etc/nginx/conf.d/order.conf
/etc/nginx/sites-enabled/*.conf
```

匹配到两个文件。

`/etc/nginx/conf.d/order.conf`

```nginx
server {
    location /order/ {
        proxy_pass http://10.0.0.20:8080;
    }
}
```

`/etc/nginx/sites-enabled/api.conf`

```nginx
server {
    location /api/ {
        proxy_pass http://10.0.0.20:8080;
    }
}
```

**执行 `disable 10.0.0.20:8080` 后**

`order.conf`

```nginx
server {
# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /order/ {
#         proxy_pass http://10.0.0.20:8080;
#     }
# <<< nacos-switch disable <<<
}
```

`api.conf`

```nginx
server {
# >>> nacos-switch disable 10.0.0.20:8080 >>>
#     location /api/ {
#         proxy_pass http://10.0.0.20:8080;
#     }
# <<< nacos-switch disable <<<
}
```

规则：

- 多行路径逐行展开，支持 `*`、`?`、`[]` 通配符；只处理普通文件，符号链接会解析到真实路径并去重、排序。
- 每个文件独立备份、独立加锁、独立注释。
- 所有文件改完后只执行一次 `nginx -t` 和一次 reload。
- 任意一个文件写失败，或最终 `nginx -t` / reload 失败，本次已改过的所有文件都会用各自备份整体回滚。
- 恢复时按地址扫描 `confPath` 覆盖的所有文件，把所有匹配的标记对都还原。

---

## 13. 例 11：恢复相关的几种结果

### 13.1 重复下线同一地址

第一次已经生成标记；第二次执行 `disable`：

- 检测到该地址的起始标记已存在
- 返回 `alreadyDisabled: true`
- 文件不再变化，不会出现嵌套标记

### 13.2 恢复一个没有标记的地址

执行 `enable 10.0.0.20:8080`：

- 文件里找不到 `# >>> nacos-switch disable 10.0.0.20:8080 >>>`
- 返回 `notFound: true`
- 文件不变

### 13.3 标记被破坏

只有起始标记、没有结束标记时：

- 返回错误：`地址 10.0.0.20:8080 的注释标记缺少结束行`
- 该文件不会写入

### 13.4 注释范围被手工改过

例如把被注释的 `proxy_pass` 端口改成 `9090`，恢复时会按当前内容去掉一层 `# ` 后生效，也就是恢复成 `9090`，不会回到备份里的 `8080`。按标记恢复只负责「去注释」，不负责「还原历史内容」。

### 13.5 从备份整体恢复

`restore_backup` 与 `enable` 完全不同：

- 要求备份文件名形如 `order.conf.nacos-switch.bak.*`
- 先用当前文件做一份安全备份
- 再用指定备份覆盖整个文件
- 执行 `nginx -t` 和 reload
- 成功删除安全备份；失败用安全备份回滚
- 多文件 `confPath` 时，一次调用只恢复第一个匹配的文件并立即返回

正常成功的批次不会保留备份（成功后备份会被删除），所以「从备份恢复」主要针对失败现场或人工保留的历史备份。

---

## 14. 明确不会处理的配置

| 配置 | 结果 |
| --- | --- |
| `listen 10.0.0.20:8080;` | 不处理（不在 location 块或 upstream server 行） |
| `server_name 10.0.0.20:8080;` | 不处理 |
| `# proxy_pass http://10.0.0.20:8080;` | 不处理（匹配前会剥离注释） |
| `proxy_pass http://backend_var;` 变量转发 | 不处理（无法解析变量） |
| `grpc_pass`、`stream {}`、upstream 之外的 `server ip:端口;` | 不处理 |
| IPv6、域名、非 `IP:端口` 地址 | 不处理（地址正则只认 IPv4:端口） |
| 单 server upstream，引用写在 `confPath` 之外 | `notFound`，不改文件 |
| upstream 里已注释的 server 行 | 不计入 server 数量，也不匹配 |

---

## 15. 通用修改机制

### 15.1 注释粒度

- location：从 `location` 指令行到配对的 `}`，整块注释。
- upstream server 行：只注释该行。
- 非空行加 `# ` 前缀；空行保持空行。
- 标记行固定在范围首尾，顶格写入。

### 15.2 行号与写入

- 多个区间按起始行倒序处理，避免行号漂移。
- 写入采用同目录临时文件、`fsync`、保留原文件权限、`rename` 原子替换。
- 按行保留原换行符（`\n` / `\r\n`），文件末尾无换行也能保持。

### 15.3 校验与回滚

- 所有文件改完后执行 `nginx -t`，通过后执行 `nginx -s reload`。
- `nginx -t` 或 reload 失败，自动用备份回滚本次所有已修改文件。
- 回滚后再执行一次 `nginx -t` 校验，但不会 reload，运行中的 nginx 仍使用旧配置。
- 成功 reload 后删除本次备份；失败或回滚时保留备份，最多保留 `NGINX_BACKUP_KEEP` 个（默认 20，范围 1-200）。

### 15.4 并发控制

- 同一配置文件使用进程内互斥锁 + 同目录锁文件 `<conf>.nacos-switch.lock`。
- 锁文件超过 2 分钟视为陈旧自动清理；获取失败重试约 5 秒后报「配置文件正在被其他任务修改，请稍后重试」。

---

## 16. 任务类型与参数

| taskType | 关键参数 | 作用 |
| --- | --- | --- |
| `disable` | `confPath`、`address`、`backupKeep` | 注释地址对应的 location 或 upstream server 行 |
| `enable` | `confPath`、`address` | 按地址标记恢复注释 |
| `restore_backup` | `confPath`、`backupFile` | 用指定备份整体覆盖配置 |
| `probe` | `confPath` | 检查文件可读写、nginx 可执行文件与 `nginx -t` |
| `scan` | `confPath` | 返回 locations、servers、markers |
| `test` | — | 执行 `nginx -t` |
| `reload` | — | 执行 `nginx -s reload` |
| `list_changes` | `confPath` | 返回当前文件的注释标记 |

参数约束：

- `address` 必须是 `IP:端口` 格式，端口范围 1-65535；当前只支持 IPv4。
- `confPath` 为多行绝对路径，支持 `*`、`?`、`[]` 通配符。
- 多行路径中的空行会被忽略；相对路径会被拒绝。

---

## 17. 关键实现位置

| 职责 | 文件与函数 |
| --- | --- |
| 路径展开、通配符、去重 | `agent/internal/nginx/engine.go` 的 `resolveConfFiles` |
| 地址定位、location / upstream 判定 | `agent/internal/nginx/parser.go` 的 `collectTargets`、`scanLocations`、`upstreamMeta` |
| 注释与恢复 | `agent/internal/nginx/parser.go` 的 `commentRanges`、`uncommentByAddress` |
| 引擎主流程 | `agent/internal/nginx/engine.go` 的 `Disable`、`disableFile`、`Enable`、`enableFile` |
| 回滚与备份恢复 | `agent/internal/nginx/engine.go` 的 `failWithRollback`、`RestoreBackup` |
| 原子写入与换行保持 | `agent/internal/nginx/document.go` 的 `WriteAtomic`、`splitLines` |
| 后端下发与变更记录 | `backend/internal/service/operations.go` 的 `callNginx` |
| 联动结果状态标签 | `backend/internal/service/operations.go` 的 `disableResultLabel`、`enableResultLabel` |
| 手动恢复接口 | `backend/router/nginx.go` 的 `restoreNginx` |

---

## 18. 一句话总结

有多个 server 的 upstream 摘一行；只有一个 server 的 upstream 摘引用它的 location；只有 location 的直接摘 location；找不到安全改法就返回 `notFound` 不动文件。

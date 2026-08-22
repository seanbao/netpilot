# NetPilot 用户反馈与日志排障契约

> 发布阶段：**Preview / 预览发布**。反馈闭环不能替代长期稳定性、设备矩阵、真机数据面或正式发布
> 门禁；当前测试覆盖仍不全面。

## 1. 用户需要提供什么

最少提供以下信息；不确定可写“大约”或 `unknown`，不要猜一个精确值：

1. “设置 -> 关于 NetPilot”显示的版本与构建号，以及安装的 APK 文件名（如已知）；
2. 设备型号与 Android 版本；
3. 发生时间和时区，例如“2026-10-25 14:20 左右，北京时间”；
4. 操作顺序，例如“下拉快捷设置 -> 点 NetPilot -> 返回首页”；
5. 所在页面和实际现象，以及原本期待的结果；
6. 当时的网络与屏幕状态，例如 Wi-Fi/蜂窝/断网、亮屏/锁屏、前台/后台。

建议同时提供：

- App 内“访问 -> 连接与系统诊断 -> 导出日志”的文件；优先选择诊断摘要，只有排查连接明细确有需要时才选择完整连接
  证据；
- 能说明现象的截图或录屏；
- 是否必现、出现次数，以及重试或重启后是否恢复。

不要发送 YAML 原文、节点地址、订阅链接、密码、密钥或 token。若日志可能包含这些内容，只提供文件，
不要把内容直接粘贴到聊天中；处理时先进入 owner-only 隔离区并脱敏。

可直接使用以下模板：

```text
App 版本与构建号（设置 -> 关于 NetPilot）：
APK 文件名（如已知）：
设备型号 / Android 版本：
时间（含时区/大约范围）：
页面：
操作步骤：
实际现象：
预期结果：
网络/屏幕/前后台状态：
是否必现、重试后结果：
诊断日志或截图：
```

## 2. Case 身份与目录

每条反馈分配唯一 `FB-YYYYMMDD-NNN`。证据目录为：

```text
tmp/feedback-cases/<case-id>/
  intake.json                 # 不含秘密的用户描述和时间精度
  source-manifest.txt         # source/AAR/App/Test/fixture/设备/boot 身份
  raw-manifest.sha256         # 用户原始文件的 hash、大小、来源和 mode，不含原文
  sanitized/                  # 脱敏后的工作副本
  correlation.json            # 时间窗口、最近样本、事件和日志命中
  classification.md           # 产品/自动化/环境/未复现/外部矩阵
  failing-test.txt            # 修复前最小复现或明确的证据缺口
  fix-evidence.txt            # 修改和身份
  regression-evidence.txt     # 受影响的验证门禁
  closure.md                  # 结论、残余风险、用户复验建议
```

目录及文件默认 mode 700/600。原始用户日志只读封存；分析使用脱敏副本。不得改写原始文件来制造
“修复后日志”，也不得把不同 source/APK/boot 的片段拼成一个 case。

## 3. 时间关联

以用户给出的时间精度决定窗口：

| 用户时间精度 | 默认关联窗口 |
| --- | --- |
| 精确到秒 | 前后 2 分钟 |
| 精确到分钟 | 前后 5 分钟 |
| “大约某时刻” | 前后 15 分钟 |
| 只有操作顺序 | 从对应 UI/策略事件前 5 分钟到后 10 分钟 |
| 无时间、无事件锚点 | `insufficient_evidence`，请求下一次补充，不伪造关联 |

关联顺序：

1. 校验用户日志 hash、时区、设备时间与主机时间偏差；
2. 绑定当前 candidate 和 boot；
3. 找最近结构化样本及前后样本；
4. 对齐 UI action、策略、Start/Stop、Quick Settings、网络、屏幕和权限事件；
5. 检查 App/Service PID、lifecycle、VPN owner、TUN、Mihomo、heartbeat/watchdog；
6. 检查脱敏 logcat、ANR、Dropbox、tombstone 和未处理异常；
7. 将“用户看到的现象”“日志事实”“当前设备后态”分栏，不用后态覆盖当时现象。

日志没有异常命中只能写“该窗口未发现对应日志”，不能写“用户现象不存在”。

## 4. 分类与修复规则

每个 case 只能有一个主分类，可另列次要因素：

- `product_failed`：生产代码、状态、交互或数据面违反契约；
- `automation_failed`：测试定位、时序、解析或主机采集错误，产品契约仍有独立证据；
- `environment_failed`：USB、系统/OEM、网络或工具链故障，且与产品失败可区分；
- `not_reproduced`：现有证据不足或重复测试未复现；必须写明下一次所需信息；
- `external_matrix_required`：当前 API29/Xiaomi 不能证明的 API/OEM/签名/蜂窝条件。

修复流程固定为：

```text
保留失败现场
  -> 写最小复现或失败测试
  -> 确认 owner/根因
  -> 实施最小范围修复
  -> 重跑定向测试
  -> 重跑受影响的完整 gate
  -> 同源真机复验（产品/设备问题时）
  -> 用户可执行复验说明
  -> closure
```

禁止用增加无界 sleep、忽略异常、放宽断言、清空 App 数据、替换 fixture 或复用其他 APK 证据关闭
case。需要清数据、安装、权限重置、重启或第三方 VPN 接管时，必须获得明确授权并执行精确清理。

## 5. 已知反馈登记与完成边界

`tmp/feedback-cases/feedback-register.csv` 是机械分母。字段至少包括 case ID、报告时间、
时间精度、分类、状态、失败证据、修复证据、回归证据和下一步。`closed` 必须同时具有三类证据引用；
`external_matrix_required` 必须指向已登记的发布矩阵；`not_reproduced` 不是 terminal pass。

`closed` 只适用于失败原因、修复和回归证据都已绑定的 case。固定运行时长、样本数量或一段时间内
没有报错，都不能单独关闭用户反馈。

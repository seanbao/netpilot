# NetPilot 用户反馈与日志排障契约

> 发布阶段：**Preview / 预览发布**。反馈闭环不能替代长期稳定性、设备矩阵、真机数据面或正式发布
> 门禁；当前测试覆盖仍不全面。

## 1. 用户需要提供什么

在 GitHub 提交问题时，请先填写适用于各平台的字段，再补充对应平台的信息。不确定的字段可填「未知」，时间可填大致范围。

```text
操作系统、版本与架构（Android / Ubuntu Linux / Windows）
NetPilot 版本、构建号、来源（GitHub Release 的 Android APK 或自行构建）和文件名
发生时间、时区、所在页面
复现步骤、预期结果、实际结果
当时使用的网络、是否可重复、重试后的结果
已在本地核对并脱敏的诊断摘要（如有）

Android：设备型号、Android API、VPN 授权、屏幕和前后台状态
Ubuntu：桌面环境、本地代理或 TUN、systemd-resolved 显示的状态
Windows：便携或 Program Files 安装、本地代理或 Wintun、当时是否提权
```

如需诊断，可在「访问 → 系统诊断」导出摘要。先在本地阅读，隐去真实主机名、IP、设备标识与其他可识别信息，再提交到 GitHub。请勿粘贴或附上未脱敏的原始日志、YAML、订阅 URL 或二维码、节点凭据、密码、密钥或令牌。截图和录屏也应先检查并遮盖这些内容。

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

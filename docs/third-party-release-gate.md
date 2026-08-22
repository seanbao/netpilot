# NetPilot 第三方与正式发布门禁

> 状态：**blocked / Preview**。此清单未完成前，Debug APK 或技术测试通过不能写成正式 Release。

## 1. 项目许可证

- [x] 采用 `GPL-3.0-only` 并添加完整项目级 `LICENSE`；
- [x] 在 README、LEGAL、App 法律页面和贡献规则中声明适用范围；
- [ ] 确认贡献者、版权归属和第三方代码边界；
- [ ] 由合格法律人员确认项目许可证与目标地区、渠道和实际分发方式兼容。

## 2. 精确制品清单

- [ ] 为冻结 APK/AAB 生成 source、AAR、native library、asset 和 dependency manifest；
- [ ] 生成机器可读 SBOM；
- [ ] 对 APK 内每个 native library、JAR、asset 和 license 文本建立来源映射；
- [ ] 证明生产 APK 不包含私有 YAML、测试数据库、诊断日志或 androidTest 资源。
- [x] 建立 `SOURCE.md` 对应源码合同和已知 `THIRD_PARTY_NOTICES.md`；
- [x] 将 GPL、第三方声明、源码说明和 Preview 隐私说明纳入 APK contract；

## 3. 已知第三方重点

| 组件 | 当前来源 | 已知状态 | 发布动作 |
| --- | --- | --- | --- |
| Mihomo | `third_party/mihomo/`，本地 replace/patch | 包含 GPL-3.0 文本 | 审核修改、对应源码、notices、安装信息和完整义务 |
| MetaCubeX geodata | checksum-pinned `GeoSite.dat`、`GeoIP.dat`、`geoip.metadb` | lock 标记 GPL-3.0-only | 随制品提供准确 license/source 信息并确认分发方式 |
| tcpraw faketcp 派生代码 | `third_party/mihomo/transport/hysteria/conns/faketcp/` | MIT 文本与上游版权已保留 | 在 notices/SBOM 中登记来源和修改状态 |
| Go modules | `go.mod` / `go.sum` | 未生成当前 SBOM/notices | 逐依赖确认许可证与源代码要求 |
| Flutter/Android dependencies | `pubspec.lock`、Gradle dependency graph | 未生成当前 SBOM/notices | 冻结版本、保留 license、检查 store 要求 |

## 4. 隐私与商店

- [x] 提供 Preview 隐私说明，覆盖 Profile、运行记录、DNS、provider、探测和诊断导出；
- [ ] 发布包含运营主体、联系方式、法律依据、保留期和用户权利流程的正式隐私政策；
- [ ] 核对 Android 权限、前台服务、VPN service 和 Quick Settings 声明；
- [ ] 完成 Google Play 或目标渠道的数据安全/网络功能声明；
- [ ] 定义日志留存、用户删除、支持和安全事件处理流程；
- [ ] 禁止使用“完全匿名”“绝不上传”“全面兼容”等未经证明表述。

## 5. 构建与签名

- [ ] 正式 keystore、alias、密码治理和证书 SHA-256 pin；
- [ ] Debug 与 Release artifact 完全分离；
- [ ] 可重复构建或可解释差异；
- [ ] 升级、回滚、密钥轮换、制品保留和撤回演练；
- [ ] 支持矩阵完成 L4/L5 验证。

完成证据必须绑定精确 release source 和 artifact，不能复用其他 hash 的真机结论。

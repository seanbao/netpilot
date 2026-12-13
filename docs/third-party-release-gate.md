# NetPilot 第三方与正式发布门禁

> 状态：**blocked / Preview**。此清单未完成前，Debug APK 或技术测试通过不能写成正式 Release。

## GitHub Releases 附件范围

当前只发布 Android Preview。每次手动上传 **一个标准版 ARM64 签名 APK**，其他平台保留源码和构建说明。
Release 构建使用发布签名，产品仍标为预览版。以下操作不发布文件。

1. 在待发布源码上核对版本。版本名取自 `ui/flutter/pubspec.yaml`，标准包的构建号取自
   `Makefile` 的 `ANDROID_ARM64_RELEASE_BUILD_NUMBER`。每次发布新构建都要递增并一同提交。
   Flutter 会为 ARM64 分包再加 2000。核对最终 APK 的版本号高于上一个公开版本，签名一致。
2. 从仓库外提供签名环境，执行 `make release-apk-arm64`。标准包压缩原生库。
   取 `ui/flutter/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk`，改名后对最终文件执行
   `make verify-release-apk ANDROID_RELEASE_APK="/absolute/path/to/candidate.apk"`。
   验签使用独立保存的证书指纹。核对应用 ID、架构、版本、SHA-256、内置声明和 ELF 对齐。
3. 在发布说明中写明安装条件、升级注意事项、已验证范围、文件名、大小、文件与签名证书各自的 SHA-256。
   链接到对应提交的源码、[隐私说明](../PRIVACY.md)和[第三方声明](../THIRD_PARTY_NOTICES.md)。
   构建含未提交改动时，按[对应源码要求](../SOURCE.md)另提供匹配的源码归档和内容清单链接。
   未核对源码前保留草稿，不能拿构建时的旧提交代替。
4. 只选上述一个文件。不要批量上传输出目录、Debug / AndroidTest APK、临时签名包、AAR、
   桌面安装包、调试归档、日志或测试配置。保留校验和审查记录，发布后重新下载并比对 SHA-256。

下方涉及 Ubuntu 和 Windows 的条目供各平台准备发行时核验。

## 1. 项目许可证

- [x] 采用 `GPL-3.0-only` 并添加完整项目级 `LICENSE`；
- [x] 在 README、LEGAL、App 法律页面和贡献规则中声明适用范围；
- [ ] 确认贡献者、版权归属和第三方代码边界；
- [ ] 由合格法律人员确认项目许可证与目标地区、渠道和实际分发方式兼容。

## 2. 精确制品清单

- [x] 建立 Debug Preview 制品、仓库源码快照和 CycloneDX 1.6 SBOM 的生成入口（`make preview-bundle-arm64`）。签名发布包需要单独核对。
- [ ] 为冻结 APK/AAB 生成 source、AAR、native library、asset 和 dependency manifest；
- [ ] 生成机器可读 SBOM；
- [ ] 对 APK 内每个 native library、JAR、asset 和 license 文本建立来源映射；
- [ ] 证明生产 APK 不包含私有 YAML、测试数据库、诊断日志或 androidTest 资源。
- [x] 建立 `SOURCE.md` 对应源码合同和已知 `THIRD_PARTY_NOTICES.md`；
- [x] 将 GPL、第三方声明、源码说明和 Preview 隐私说明纳入 APK contract；

- [ ] 为 Ubuntu amd64 桌面 bundle 和 `.deb` 记录 Flutter 引擎、守护进程、TUN 启动器、Polkit helper/policy、安装及卸载 hooks 与 SHA-256。
- [ ] 为 Windows x64 ZIP 和从该归档构建的 Inno Setup 安装程序核对守护进程、Flutter 引擎、Wintun DLL 和每个随包分发的 MSVC runtime DLL。绑定对应源码、工具链、版本、哈希与许可。

## 3. 已知第三方重点

| 组件 | 当前来源 | 已知状态 | 发布动作 |
| --- | --- | --- | --- |
| Mihomo | `third_party/mihomo/`，本地 replace/patch | 包含 GPL-3.0 文本 | 审核修改、对应源码、notices、安装信息和完整义务 |
| MetaCubeX geodata | checksum-pinned `GeoSite.dat`、`GeoIP.dat`、`geoip.metadb` | lock 标记 GPL-3.0-only | 随制品提供准确 license/source 信息并确认分发方式 |
| tcpraw faketcp 派生代码 | `third_party/mihomo/transport/hysteria/conns/faketcp/` | MIT 文本与上游版权已保留 | 在 notices/SBOM 中登记来源和修改状态 |
| Go modules | 实际 AAR native buildinfo、`go.mod` / `go.sum` | Preview SBOM 记录实际模块身份，许可证审查未完成 | 逐依赖确认许可证、外部对应源码与分发要求 |
| Flutter/Android dependencies | 实际编译 kernel 输入、`pubspec.lock`、Gradle runtime graph | Preview SBOM 绑定实际输入，完整 notices 未完成 | 冻结版本、保留 license、检查 SDK、asset 与 GitHub 分发要求 |

Windows 的 sing-tun 内嵌 Wintun 0.14.1 签名 DLL。四种架构的 SHA-256、上游 ZIP 来源和 WireGuard 预编译二进制许可见[第三方声明](../THIRD_PARTY_NOTICES.md#desktop-preview-distributions)。Windows x64 使用 amd64 字节。按实际包核对这些条款及 Visual Studio REDIST 授权。

## 4. 隐私与 GitHub 分发

- [x] 提供 Preview 隐私说明，覆盖 Profile、运行记录、DNS、provider、探测和诊断导出；
- [ ] 发布适用于 GitHub Releases 的准确隐私说明，明确维护者、联系入口、保留期和适用的用户权利流程；
- [ ] 发布 `.deb` 前，在源码包和二进制包的 `Maintainer` 字段填写项目实际维护的联系邮箱。Windows 安装程序使用经确认的发布者名称和官方支持地址。
- [ ] 核对 Android 权限、前台服务、VPN service 和 Quick Settings 声明；
- [ ] 在 GitHub Release 说明中列明 APK 架构、Android 支持范围、签名与升级方式和实际验证范围；
- [ ] 定义日志留存、用户删除、支持和安全事件处理流程；
- [ ] 禁止使用“完全匿名”“绝不上传”“全面兼容”等未经证明表述。

## 5. 构建与签名

- [ ] 正式 keystore、alias、密码治理和证书 SHA-256 pin；
- [ ] Debug 与 Release artifact 完全分离；
- [ ] 可重复构建或可解释差异；
- [ ] 升级、回滚、密钥轮换、制品保留和撤回演练；
- [ ] 以实际桌面候选包在 Ubuntu 和 Windows 验证安装、升级、卸载、系统代理恢复、TUN/DNS 和签名状态。

- [ ] 支持矩阵完成 L4/L5 验证。

完成证据必须绑定精确 release source 和 artifact，不能复用其他 hash 的真机结论。

Preview 归档保留完整仓库文件清单，并与现有 v2 build-input 身份分别记录；它不包含所有外部依赖
源码，也不将未审查许可证推定为允许分发。SBOM 的不完整声明和上述未完成项继续有效。

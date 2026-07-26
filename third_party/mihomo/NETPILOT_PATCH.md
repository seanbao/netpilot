# NetPilot embedded Mihomo fork

`third_party/mihomo` 是 Android 生产数据面的源码依赖，不是示例、构建产物或可选开发工具。
根模块通过 `replace github.com/metacubex/mihomo => ./third_party/mihomo` 使用它，Go Mobile AAR
直接编译 `mobile/mihomo` 与该模块。

## Upstream identity

- Module: `github.com/metacubex/mihomo`
- Version: `v1.19.28`
- Commit: `cbd11db1e13a75d8e680e0fe7742c95be4cba2be`
- Module sum: `h1:hRiy/RKZsfXJtj0JnULnMJ1sAvqW9SkUREzjU2JFamU=`
- License: GPL-3.0; full upstream text is retained in `LICENSE`

## NetPilot extension boundaries

### RoutePlan data-plane seam

`constant/metadata.go`、`tunnel/tunnel.go`、`tunnel/route_resolution.go` 和
`tunnel/route_dial.go` 在 Mihomo 完成真实规则匹配后、发送业务数据前消费 NetPilot
RoutePlanSnapshot。它们只允许有界 TCP 竞速/回退，不复制 UDP，也不在发送业务数据后换路重放。

### Provider lifecycle and atomic apply

`adapter/provider/`、`component/resource/`、`hub/executor/`、`hub/hub.go` 和
`hub/route/configs.go` 在发布新 engine/controller 状态前完成 provider 初始化，并在退休时等待
fetch 与 health-check producer 结束。

### Android DNS publication

`dns/patch_android.go` 与 `dns/system_resolver_store.go` 使用带锁不可变快照同步 Android system DNS，
避免网络回调与解析线程并发访问可变切片。

### Runtime observation

`tunnel/statistic/manager.go` 为 Go Mobile 观察者短暂保留已关闭连接，并在 runtime 结束时清空；普通
Mihomo controller 仍只展示活动连接。

### Sensitive URL handling

`component/http/http.go`、`log/log.go` 与 `log/redact.go` 在错误进入 GoLog、Android receipt 或诊断
前移除 URL userinfo、query 和 fragment，同时保留 `url.Error` 的分类语义。

相邻 `*_test.go` 文件是这些扩展的回归合同，不得作为“上游附带测试”删除。

## Repository boundary

保留 Go module、协议实现、运行时资源、测试、上游 README 和许可证。上游项目自身的 GitHub
workflow、issue template、Docker/Nix 打包、独立 CLI 构建脚本、图片和配置示例不进入 NetPilot
仓库，因为它们不参与 AAR/APK、测试或对应源码构建。

升级 Mihomo 时必须重新核对上游 version/commit/sum、逐项验证以上扩展、运行完整主机与真机门禁，
并同步更新第三方许可证和对应源码制品。

# 第三方组件说明

本项目包含以下第三方开源组件，其原始版权声明与许可证均予以保留。

## 传代树页面（zupu-test）

| 项目 | 说明 |
|---|---|
| 组件 | 传代树页面（zupu-test） |
| 作者 | zaxchou |
| 许可证 | MIT |
| 位置 | `frontend/public/zupu-test/` |
| 原始许可证文件 | `frontend/public/zupu-test/LICENSE`（Copyright (c) 2026 zaxchou，MIT 全文，原样保留） |
| 是否修改 | 是 |

### 修改说明

传代树页面基于 zaxchou 的 zupu-test（MIT 许可）修改而来，主要改动：

- 字辈定代改为世系优先（以世系推算为准，字辈与世系冲突时仅提示、不改世代）；
- 性别 `0/1/2` 映射修正；
- 日期 / 时辰 / 历法显示；
- 与族谱后端的数据同步等。

页面的来源与修改说明注释保留在 `frontend/public/zupu-test/index.html` 顶部，
原始版权声明与 MIT 许可全文保留在 `frontend/public/zupu-test/LICENSE`。

> 注：仓库根目录的 `LICENSE` 为本项目自身的 MIT 许可证；
> 第三方组件的许可证为上文所列、位于组件目录内的 `LICENSE`。

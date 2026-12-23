# 参与开发 / Contributing

每次提交聚焦独立变更，说明目的、行为、证据和回退方法。涉及设备协议时注明双方版本并同步更新中英手册。请勿提交实际密钥、`.env`、用户媒体、数据卷、部署地址和未处理的日志。

- 参见[构建与发布](docs/build.md)以及[工作流](.github/workflows/ci.yml)。提交前运行 Go 测试、`go vet ./...` 和 Python 导入测试。资源对照见[实测说明](docs/performance.md)。涉及容器时从全新 ZIP 验证只读挂载、重新扫描和重建后的复用。
- 浏览器测试使用独立测试环境，只放一条测试曲目，不连接真实音箱，不能指向生产。配置 `CT_ADMIN_KEY` 与 `CT_URL` 后使用安装了 Chromium 的 Python Playwright 运行 `python tests/console.py`。操作会改变播放状态。用完关闭容器。
- [部署指南](docs/deploy.md)介绍备份与回退。部署包清单、媒体索引格式或默认目录的调整应在变更说明中标明。

Keep each commit independently reversible. Include test outcomes and rollback steps. Document matching firmware revisions and update both languages. Keep credentials, media, volumes and logs out of Git. Follow the [build guide](docs/build.en.md) and [CI](.github/workflows/ci.yml). Run browser checks only against a disposable, single-track setup without devices. Tests issue control commands. See [deployment](docs/deploy.en.md) for backups and rollback.

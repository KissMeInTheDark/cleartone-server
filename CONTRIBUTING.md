# 参与开发 / Contributing

请拆分可独立审查与回退的提交，说明原因、行为变化和实际验证结果。接口变更注明固件联动范围，更新两种语言的文档。不要提交 `.env`、`media/`、真实密钥、录音、部署地址或未脱敏日志。

1. [部署手册](docs/deploy.md)列出了 Java、Python、Docker 版本与 JAR 测试命令。
2. 对于管理页测试，使用隔离检出，执行 `python tools/setup.py`。确保没有真实设备连入，媒体目录只有一个测试文件。可用 `python -c "from pathlib import Path; Path('media/fixture.ct').write_bytes(bytes(9000))"` 创建普通测试字节。此文件不含可播放的示例内容。
3. 按 [CI](.github/workflows/ci.yml) 启动 Compose，安装 Python Playwright 和 Chromium。仅传入测试用 `CT_ADMIN_KEY` 以及指向测试环境的 `CT_URL`，运行 `python tests/console.py`。测试会改变播放状态，结束后 `docker compose down`。
4. 代码评审时核对设备认证、过期命令、微弱网络、停止语义和前端错误提示。故障报告只附匿名摘要。回退步骤见部署手册。

Keep changes independently reversible. Include purpose, behavior, test outcomes, limitations and paired firmware revisions. Update both languages. Never commit secrets, private addresses, media or raw logs. Follow the [deployment guide](docs/deploy.en.md) for builds and [CI](.github/workflows/ci.yml) for Playwright. Use one disposable test track in an isolated checkout without devices. Set `CT_ADMIN_KEY` and `CT_URL` to the test environment. The test sends control commands. Stop Compose afterwards.

# 安全和隐私 / Security and privacy

不要把安全漏洞、密钥、家庭网络信息、录音、原始日志或调试转储写进公开议题。使用 GitHub 的私密漏洞报告功能（若已启用）。若不可用，先用无敏感细节的议题请求私密渠道。发生泄漏时先更换密钥，重新部署服务并视情况重刷设备。仅删除文件不能清除 Git 历史。

项目用于受信任的单音箱环境。默认凭据由服务端初始化工具在本机创建。管理端和设备必须使用不同密钥。使用 HTTPS 与网络访问限制。隔离局域网测试的明文开关会暴露凭据。任何能读取设备 Flash 或容器配置的人都可能取到相关密钥。设备只上报指标，仍应将电平、唤醒次数与播放状态当作敏感信息保护。提交前检查完整差异和提交身份。

Keep vulnerabilities, credentials, home network details, recordings, unredacted logs and memory dumps out of public issues. Use GitHub private vulnerability reporting if enabled. Otherwise request a private channel with no sensitive details. Rotate exposed keys first, redeploy and reflash as needed. Removing a file does not remove it from history.

This is a trusted single-speaker environment. Setup creates separate local admin and device keys. Use HTTPS and network restrictions. Plaintext tests expose credentials. Flash and container configuration can reveal secrets. Protect levels, wake counts and playback state even though microphone audio is never sent. Review the complete diff and commit identity before publishing.

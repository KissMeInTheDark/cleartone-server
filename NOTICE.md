# 第三方组件 / Third-party software

项目原创代码使用 [0BSD](LICENSE)。Gradle Wrapper 随附 [Gradle 原始许可](https://github.com/gradle/gradle/blob/v9.7.1/LICENSE)。Spring Boot、Kotlin、Swagger、JDK 以及传递依赖和容器基础镜像保留各自许可。构建版本见源码仓库的 `build.gradle.kts` 和 [Dockerfile](Dockerfile)。可用 `./gradlew dependencies --configuration runtimeClasspath` 核对运行时依赖。

FFmpeg、libopus 与 Playwright 为独立安装的工具。仓库不附带这些程序或媒体，使用与再分发时请核对工具实际构建的许可并确保拥有相应媒体权利。

Original code uses [0BSD](LICENSE). The Gradle Wrapper, runtime dependencies, JDK and base images retain their own licenses. For dependency versions, check `build.gradle.kts` in the source repository, the included Dockerfile and the runtime dependency report. FFmpeg, libopus and Playwright are separate tools. No media is bundled. Check terms for the binaries you distribute and use only authorized source material.

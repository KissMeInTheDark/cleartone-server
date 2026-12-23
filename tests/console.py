"""在隔离的单曲目测试服务上运行。会发送播放指令，禁止连接真实设备。"""

import os
import re
from urllib.parse import parse_qs

from playwright.sync_api import Page, expect, sync_playwright


def button(page: Page, name: str):
    """按可访问名称定位按钮。"""
    return page.get_by_role("button", name=name, exact=True)


def check_width(page: Page):
    """页面本身不能依赖横向滚动。"""
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")


def login(page: Page):
    """使用键盘登录，不把密钥放入 URL 或测试输出。"""
    field = page.get_by_label("管理员密钥", exact=True)
    field.fill(os.environ["CT_ADMIN_KEY"])
    field.press("Enter")
    expect(button(page, "退出")).to_be_visible()


def live_console(page: Page):
    """验证真实服务的登录、指令与状态，并归还初始音量。"""
    field = page.get_by_label("管理员密钥", exact=True)
    expect(field).to_have_attribute("type", "password")
    field.fill("invalid")
    with page.expect_response("**/api/state") as denied:
        button(page, "进入控制台").click()
    assert denied.value.status == 401
    expect(page.get_by_role("alert")).to_contain_text("重新输入")
    expect(field).to_be_focused()
    with page.expect_response("**/api/state") as accepted:
        login(page)
    initial = accepted.value.json()
    assert "x-cleartone-catalog" not in accepted.value.request.headers
    version = initial["catalogVersion"]
    assert re.fullmatch("[0-9a-f]{64}", version)
    assert not initial["online"] and initial["device"] is None and not initial["selected"]
    track, = initial["tracks"]
    volume = initial["volume"]
    check_width(page)
    expect(page.get_by_text("音箱离线", exact=True)).to_be_visible()
    expect(page.get_by_text("尚未收到设备回报", exact=True)).to_be_visible()

    # 稳定轮询、切换语言和提交指令都不应重绘列表，只有选中行标记会发生变化。
    page.evaluate("""
        window.trackWrites = [];
        new MutationObserver(changes => {
            for (const change of changes) trackWrites.push(change.attributeName || change.type);
        }).observe(document.querySelector("#tracks"),
            {subtree: true, attributes: true, characterData: true, childList: true});
    """)
    poll = page.wait_for_event("response", predicate=lambda r: r.url.endswith("/api/state"))
    assert poll.request.headers.get("x-cleartone-catalog") == version
    assert poll.json()["catalogVersion"] == version and "tracks" not in poll.json()
    button(page, "English").click()
    expect(button(page, "Play " + track["title"])).to_be_visible()
    button(page, "中文").click()
    assert page.evaluate("trackWrites") == []

    def send(trigger, **params):
        """同时核实请求参数、服务回执和页面渲染。"""
        with page.expect_response("**/api/control") as posted:
            trigger()
        response = posted.value
        assert response.ok
        assert response.request.method == "POST"
        assert parse_qs(response.request.post_data) == {k: [str(v)] for k, v in params.items()}
        result = response.json()
        assert response.request.headers.get("x-cleartone-catalog") == version
        assert result["catalogVersion"] == version and "tracks" not in result
        expect(page.locator("#generation")).to_have_text(f"#{result['generation']}")
        expect(page.get_by_role("slider")).to_be_enabled()
        return result

    if initial.get("scan", {}).get("state") == "done":
        send(button(page, "重新扫描").click, action="scan")
        expect(button(page, "重新扫描")).to_be_enabled()
        expect(page.locator("#scan-status")).to_contain_text("复用 1")
    result = send(button(page, "播放 " + track["title"]).click, action="play", track=track["id"])
    assert result["selected"] == track["id"] and result["playing"]
    expect(button(page, "播放 " + track["title"])).to_have_attribute("aria-current", "true")
    expect(page.get_by_role("heading", name=track["title"], exact=True)).to_be_visible()
    assert not send(button(page, "暂停").click, action="pause")["playing"]
    assert send(button(page, "继续").click, action="resume")["playing"]
    slider = page.get_by_role("slider", name="音量")
    step = 1 if volume < 60 else -1
    for value in (volume + step, volume):
        arrow = "ArrowRight" if value > int(slider.input_value()) else "ArrowLeft"
        assert send(lambda: slider.press(arrow), action="volume", value=value)["volume"] == value
        expect(slider).to_have_value(str(value))
        expect(slider).to_be_focused()
    assert not send(button(page, "停止").click, action="stop")["selected"]
    expect(button(page, "停止")).to_be_disabled()
    assert page.evaluate("trackWrites") == ["aria-current", "aria-current"]
    assert page.evaluate("!localStorage.length && !sessionStorage.length")
    assert not page.locator("audio, video").count()
    button(page, "退出").click()
    expect(field).to_be_focused()
    expect(field).to_be_empty()
    with page.expect_response("**/api/state") as again:
        login(page)
    assert "x-cleartone-catalog" not in again.value.request.headers
    assert again.value.json()["tracks"] == initial["tracks"]
    page.reload()
    expect(field).to_be_visible()
    expect(field).to_be_empty()
    expect(button(page, "退出")).to_be_hidden()


def simulated_catalog(page: Page):
    """验证曲目重排、控制回包换版、异常快照恢复和空曲库。"""
    a = dict(id="a" * 64, title="A", durationMs=3000)
    b = dict(id="b" * 64, title="B", durationMs=6000)
    status = dict(catalogVersion="1" * 64, tracks=[a, b], selected=a["id"], playing=True,
                  volume=5, generation=1, online=False, ageMs=-1, device=None)
    page.route("**/api/*", lambda route: route.fulfill(json=status))
    login(page)
    expect(button(page, "播放 A")).to_have_attribute("aria-current", "true")
    status.update(catalogVersion="2" * 64, tracks=[dict(b, title="B2"), a],
                  selected=b["id"], generation=2)
    with page.expect_response("**/api/control") as changed:
        button(page, "播放 B").click()
    assert changed.value.request.headers["x-cleartone-catalog"] == "1" * 64
    expect(button(page, "播放 B2")).to_have_attribute("aria-current", "true")
    expect(page.locator("#tracks [aria-current]")).to_have_count(1)
    expect(page.locator("#name")).to_have_text("B2")

    # 新版本若缺失曲目，不能覆盖已有列表或污染下一次请求头。
    del status["tracks"]
    status.update(catalogVersion="3" * 64, selected="", playing=False)
    with page.expect_response("**/api/control") as broken:
        button(page, "停止").click()
    assert broken.value.request.headers["x-cleartone-catalog"] == "2" * 64
    expect(page.get_by_role("alert")).to_contain_text("状态数据无效")
    expect(button(page, "播放 B2")).to_have_attribute("aria-current", "true")
    status.update(tracks=[])
    with page.expect_response("**/api/state") as retry:
        expect(page.get_by_text("暂无可播放的曲目。", exact=True)).to_be_visible()
    assert retry.value.request.headers["x-cleartone-catalog"] == "2" * 64
    expect(page.locator("#tracks button")).to_have_count(0)
    expect(button(page, "播放")).to_be_disabled()
    del status["tracks"]
    with page.expect_response("**/api/control") as empty:
        page.get_by_role("slider").press("ArrowRight")
    assert empty.value.request.headers["x-cleartone-catalog"] == "3" * 64
    expect(page.get_by_role("slider")).to_be_enabled()
    expect(page.get_by_role("alert")).to_be_hidden()


def simulated_mobile(page: Page):
    """模拟空目录、设备回报旧播放代号、异常回报及认证失效，无真实设备参与。"""
    status = dict(tracks=[], selected="", playing=False, volume=5, generation=3,
                  online=False, ageMs=-1, device=None)
    page.route("**/api/state", lambda route: route.fulfill(json=status))
    check_width(page)
    login(page)
    expect(page.get_by_text("暂无可播放的曲目。", exact=True)).to_be_visible()
    expect(button(page, "播放")).to_be_disabled()
    button(page, "English").click()
    expect(page.get_by_text("No tracks found.", exact=True)).to_be_visible()
    expect(page.locator("html")).to_have_attribute("lang", "en")
    check_width(page)
    title = "<b>" + "x" * 120 + "</b>"
    status.update(
        tracks=[dict(id="a" * 64, title=title, durationMs=120000)],
        selected="a" * 64, playing=True, online=True, ageMs=800,
        device=dict(generation=2, volume=2, state="error", error="read_error", playedMs=23000,
                    bufferedMs=450, retries=1, underruns=2, mic1=5000, mic2=5100, ref=700,
                    clean=35, clips=0, wakes=1, listening=False),
    )
    expect(page.get_by_text("Online", exact=True)).to_be_visible()
    expect(page.get_by_text("Playback generation differs from the target.")).to_be_visible()
    expect(page.get_by_role("heading", name=title, exact=True)).to_be_visible()
    expect(page.get_by_text("read_error", exact=True)).to_be_visible()
    expect(page.get_by_text("00:23", exact=True)).to_be_visible()
    expect(page.get_by_role("meter")).to_have_count(4)
    check_width(page)
    status["device"].update(generation=3, state="buffering", error="read")
    expect(page.get_by_role("status").filter(has_text="Stream interrupted")).to_be_visible()
    check_width(page)
    page.route("**/api/control", lambda route: route.fulfill(status=503))
    button(page, "Pause").click()
    expect(page.get_by_role("alert")).to_contain_text("Service unavailable")
    page.route("**/api/state", lambda route: route.fulfill(status=401))
    expect(page.get_by_label("Admin key", exact=True)).to_be_focused()
    expect(page.get_by_role("alert")).to_contain_text("re-enter")


def main():
    """分别运行桌面与窄屏场景，收集脚本错误和 CSP 违规。"""
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(channel=os.getenv("CT_CHANNEL") or None)
        try:
            for test, width, scheme in [(live_console, 1280, "light"), (simulated_catalog, 960, "light"),
                                        (simulated_mobile, 320, "dark")]:
                context = browser.new_context(viewport={"width": width, "height": 840}, color_scheme=scheme)
                try:
                    page = context.new_page()
                    errors = []
                    page.on("pageerror", lambda error: errors.append(str(error)))
                    page.add_init_script("""
                        window.violations = [];
                        document.addEventListener('securitypolicyviolation',
                            e => window.violations.push(e.violatedDirective));
                    """)
                    page.goto(os.environ["CT_URL"])
                    test(page)
                    assert not errors, errors
                    assert not page.evaluate("window.violations")
                    print(f"{test.__name__} OK")
                finally:
                    context.close()
        finally:
            browser.close()


if __name__ == "__main__":
    main()

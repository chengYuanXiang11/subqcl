"""No credentials or network. Exercise release ordering and recovery."""
import contextlib
import io
from pathlib import Path
import runpy
import subprocess
import sys
import unittest
from unittest.mock import patch
from zipfile import ZipFile

api = runpy.run_path(str(Path(__file__).with_name("release.py")))
release = api["publish"].__globals__
names = release["PACKAGES"]
version = release["VERSION"]


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        self.pkgs = {name: (None, name, name) for name in names}
        self.live = set()
        self.calls = []
        self.enterContext(contextlib.redirect_stdout(io.StringIO()))
        self.enterContext(patch.dict(release, {
            "publish_one": self.send,
            "verify": lambda name, digest, **kwargs: name in self.live,
        }))
        self.elapsed = 0
        def advance(seconds):
            self.elapsed += seconds
        self.enterContext(patch.object(release["time"], "sleep", advance))
        self.enterContext(patch.object(release["time"], "monotonic", lambda: self.elapsed))

    def send(self, name):
        self.calls.append(name)
        if name == "subqcl":
            self.assertTrue(set(names[:-1]) <= self.live)
        self.live.add(name)

    def test_partial_release_and_idempotency(self):
        release["publish"](self.pkgs)
        release["publish"](self.pkgs)
        self.assertEqual(self.calls, list(names))

    def test_ambiguous_write_is_read_back_only(self):
        def timeout(name):
            self.send(name)
            raise subprocess.TimeoutExpired("npm", 180)
        release["publish_one"] = timeout
        release["publish"](self.pkgs)
        self.assertEqual(self.calls, list(names))

    def test_missing_upload_blocks_launcher(self):
        release["publish_one"] = self.calls.append
        with self.assertRaises(RuntimeError):
            release["publish"](self.pkgs)
        self.assertEqual(self.calls, [names[0]])

    def test_processing_takes_minutes_without_second_publish(self):
        def delayed(name, digest, *, processing=False):
            if not processing:
                return False
            if self.elapsed < 40:
                raise TimeoutError()
            return self.elapsed >= 180
        release["verify"] = delayed
        release["publish"](self.pkgs)
        self.assertGreaterEqual(self.elapsed, 180)
        self.assertEqual(self.calls, list(names))

    def test_preflight_stops_before_writes(self):
        def conflict(name, digest):
            if name == names[-1]:
                raise ValueError("collision")
            return False
        release["verify"] = conflict
        with self.assertRaises(ValueError):
            release["publish"](self.pkgs)
        self.assertFalse(self.calls)

    def test_mirror_sync_is_bounded_and_verifies_all_versions(self):
        import json
        calls = []
        def fake(req, timeout):
            if not isinstance(req, str):
                self.assertEqual(req.get_method(), "PUT")
                self.assertIsNone(req.get_header("Authorization"))
                calls.append(req.full_url)
                return io.BytesIO()
            name = req.split("/")[-2]
            return io.BytesIO(json.dumps({"name": name, "version": version,
                                          "dist": {"integrity": name}}).encode())
        with patch.dict(release, {"urlopen": fake}):
            self.assertFalse(release["sync_mirror"](self.pkgs))
            self.assertEqual(len(set(calls)), len(names))
            self.pkgs[names[0]] = (None, names[0], "different")
            with self.assertRaises(ValueError):
                release["sync_mirror"](self.pkgs)

    def test_metadata_and_download_checks(self):
        verify = api["verify"]
        name = names[0]
        entry = {"integrity": "bad", "tarball": release["REGISTRY"] + name + "/-/" + name + "-" + version + ".tgz"}
        doc = {"dist-tags": {"latest": "999.0.0-beta.0"}, "versions": {}}
        release["read_registry"] = lambda _: doc
        with self.assertRaisesRegex(ValueError, "backwards"):
            verify(name, "expected")
        doc["dist-tags"]["latest"] = version
        doc["versions"][version] = {"dist": entry}
        with self.assertRaisesRegex(ValueError, "digest"):
            verify(name, "expected")
        release["urlopen"] = lambda *args, **kw: io.BytesIO(b"altered bytes")
        with self.assertRaisesRegex(ValueError, "Download mismatch"):
            verify(name, "bad")

    def test_dry_run_and_guards(self):
        with patch.dict(release["os"].environ, {}, clear=True), patch("subprocess.run") as run:
            with patch.object(sys, "argv", ["release.py"]):
                release["main"]()
            with patch.object(sys, "argv", ["release.py", "publish"]), self.assertRaises(ValueError):
                release["main"]()
            with patch.dict(release["os"].environ, {"GITHUB_REF_TYPE": "tag", "GITHUB_REF_NAME": "v0.0.0-beta.0"}):
                with self.assertRaises(ValueError):
                    release["preflight"]()
            run.assert_not_called()
            release["bind"]()
            self.assertEqual([call.args[0][3] for call in run.call_args_list], list(names))
            for call in run.call_args_list:
                self.assertTrue({"--allow-publish", "beta.yml", "npm-beta", release["REPO"]} <= set(call.args[0]))
                self.assertEqual(call.kwargs["env"]["npm_config_registry"], release["REGISTRY"])

    def test_only_stable_tags(self):
        order = api["release_order"]
        self.assertLess(order("0.2.5-beta.0", previous=True), order(version))
        for v in ("0.11.0-beta.0", "0.11.0-rc.1", "00.11.0", "latest"):
            with self.assertRaises(ValueError):
                order(v)

    def test_release_event(self):
        event = dict(created=True, deleted=False, forced=False, ref="refs/tags/" + release["TAG"])
        self.assertTrue(release["release_event"](event))
        for delta in [dict(created=False), dict(deleted=True), dict(forced=True),
                      dict(ref="refs/heads/main"), dict(ref="refs/tags/v1.0.0")]:
            self.assertFalse(release["release_event"](event | delta))

    def test_resume_binding(self):
        with patch("subprocess.run") as run:
            release["bind"](names[-2:])
            self.assertEqual([call.args[0][3] for call in run.call_args_list], list(names[-2:]))
            with self.assertRaises(ValueError):
                release["bind"](["unrelated"])
            self.assertEqual(run.call_count, len(names))

    def test_assistant_rules(self):
        with ZipFile(release["SITE"]) as archive:
            def read(name):
                return archive.read("skills/subqcl/" + name + ".md").decode()
            main = read("SKILL")
            presentation = read("references/presentation")
            recovery = read("references/recovery")
            account = read("references/account")
            billing = read("references/billing")
            self.assertNotIn("管理密钥、账单导出和付费调用", presentation)
            self.assertIn("无需敏感操作", presentation)
            self.assertIn("无需敏感操作", main)
            self.assertIn("内部编号", presentation)
            self.assertIn("runtime_verified", presentation)
            self.assertIn("retry_after_seconds", account)
            self.assertIn("external_read_guard", account)
            self.assertIn("group_info_available=false", account)
            self.assertIn("changes.list 仅查结构化变更", account)
            self.assertNotIn("--billing-type balance", billing)
            self.assertIn("含 0 条", billing)
            self.assertNotIn("展示本次 backup_id", recovery)
            self.assertIn("仅在备份成功", recovery)
            self.assertNotIn("直接执行一次", account)
            for text in ("禁止自行挑选", "禁止同轮写资金", "冻结 ID 集合", "users.partner-preview", "affiliates.overview", "query.order_no"):
                self.assertIn(text, account)
            self.assertIn("out_trade_no", account)
            self.assertIn("users.get 省略用户名", account)
            self.assertNotIn("备注、公告、订单列表", account)
            self.assertIn("勿反复 npx", main)
            self.assertIn("cli_argv", main)
            for item in ("doctor --json", ".npmrc", "dashboard", "operation_unconfirmed", "password_file"):
                self.assertIn(item, main)
            self.assertNotIn("撤销当前授权用 revoke", account)
            self.assertNotIn("初始密码链接", account)
            for text in ("models compare --input-tokens", "--models ID1,ID2", "poll_after_seconds", "billing export --export-id ID --wait"):
                self.assertIn(text, main)
            self.assertIn("balance_visible=false", account)
            for text in ("site list", "site_env", "禁止遍历目录", "update_notice", "本人同意", "subscriptions --include-plans"):
                self.assertIn(text, main)
            for guide in (read("references/account"), archive.read("docs/INSTALL.md").decode()):
                self.assertIn("site list", guide)
                self.assertIn("node ~/.config/subqcl-js/prod/bin/subqcl.cjs doctor --json", guide)
                self.assertNotIn("/dev/bin/subqcl.cjs --env dev doctor --json", guide)
            self.assertIn("tok-local-pre", account)
            self.assertIn("--env pre", account)
            self.assertIn("--env subb", account)
            self.assertIn("tok-local-subb", account)
            self.assertIn("site default clear", account)
            self.assertIn("两个入口均不可用", account)
            self.assertIn("update --check", account)
            self.assertNotIn("/prod/bin/",main)
            self.assertIn("下载目录", billing)
            self.assertIn("退款", main)
            for text in ("orders refund-check", "orders refund-request", "不能报退款成功", "禁止重提"):
                self.assertIn(text, billing)
            for text in ("无需读取个人账单", "不能证明平台不支持退款", "不能直接汇总为已退现金", "不得切换到管理员身份"):
                self.assertIn(text, billing)
            self.assertIn("update notice --action current", account)
            self.assertIn("无法确认宿主是否展示", account)

    def test_skill_lookup_order(self):
        with ZipFile(release["SITE"]) as archive:
            skill = archive.read("skills/subqcl/SKILL.md").decode()
            rules = archive.read("skills/subqcl/references/account.md").decode()
            self.assertLess(skill.index("不预读在线文档"), skill.index("--help"))
            self.assertLess(skill.index("--help"), skill.index("查同站公开文档"))
            self.assertIn("(references/account.md)", skill)
            self.assertLess(len(skill), 1800)
            for text in (skill, rules):
                self.assertIn("https://tok.my/docs/tok", text)
                self.assertIn("不跨站", text)
            for topic in ("优惠码", "充值到账", "接入 Codex", "API 文档", "实时数据", "404"):
                self.assertIn(topic, rules)
            for guide in ("docs/INSTALL.md", "docs/INSTALL.en.md"):
                text = archive.read(guide).decode()
                self.assertLess(len(text), 3000)
                self.assertIn("/docs/tok", text)
                self.assertIn("npx -y --ignore-scripts subqcl@" + release["VERSION"] + " setup --client CLIENT", text)
                self.assertNotIn("npm install -g", text)
                self.assertIn("fallback_argv", text)
            self.assertIn("不要在聊天中展示凭据", skill)
            for feature in ("display_name", "role", "admin_catalog", "admin_execute"):
                self.assertIn(feature, skill)
                self.assertIn(feature, rules)
            for path in ("cli.json", "mcp.json", "openapi.json", "ai.json", "INSTALL.md"):
                self.assertIn("/docs/" + path, rules)
            for guard in ("匿名 GET", "跨站跳转即停", "禁止改用裸 API"):
                self.assertIn(guard, rules)
            with ZipFile(io.BytesIO(archive.read("downloads/subqcl/tok-agent.zip"))) as kit:
                self.assertEqual(kit.read("subqcl/SKILL.md").decode(), skill)
                self.assertEqual(kit.read("subqcl/references/account.md").decode(), rules)

    def test_bundle(self):
        with ZipFile(release["SITE"]) as archive:
            self.assertEqual(archive.read("version.txt").decode(), version)
            expected = {"version.txt", "docs/cli.json", "downloads/subqcl/tok-agent.zip", "docs/INSTALL.md", "docs/INSTALL.en.md",
                        "downloads/subqcl/manifest.json", "downloads/subqcl/SHA256SUMS"}
            expected.add("downloads/subqcl/" + release["TARBALL"].name)
            self.assertEqual(set(api["check_package"]()), {"subqcl"})
            for file in (release["ROOT"] / "skill").rglob("*.md"):
                path = "skills/subqcl/" + str(file.relative_to(release["ROOT"] / "skill"))
                expected.add(path)
                self.assertEqual(archive.read(path), file.read_bytes())
            self.assertCountEqual(archive.namelist(), expected)


if __name__ == "__main__":
    unittest.main()

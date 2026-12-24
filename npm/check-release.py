"""Test the actual release tarballs using a disposable, read-only loopback npm registry."""
import base64
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parent
MAIN = json.loads((ROOT / "package.json").read_text())
VERSION = MAIN["version"]
DIST = ROOT / "dist" / VERSION
TARGETS = ("darwin-arm64", "darwin-x64", "linux-arm64", "linux-x64", "win32-x64")
DEPS = {"subqcl-" + target: VERSION for target in TARGETS}


def check(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def inspect_packages():
    check(MAIN.get("optionalDependencies") == DEPS, "Expected five exact-version optional platform packages")
    check("native/" not in MAIN["files"], "Do not ship all native programs in the launcher")
    index = json.loads((DIST / "manifest.json").read_text())
    check(set(index) == set(DEPS) | {"subqcl"}, "Unexpected release package set")
    pins = json.loads((ROOT / "bin/native-integrity.json").read_text())
    check(set(pins) == set(TARGETS), "Missing target digest")
    packages = {}
    for name in index:
        path = DIST / f"{name}-{VERSION}.tgz"
        integrity = "sha512-" + base64.b64encode(hashlib.sha512(path.read_bytes()).digest()).decode()
        check(index[name] == {"file":path.name, "bytes":path.stat().st_size, "integrity":integrity}, name)
        with tarfile.open(path) as tar:
            meta = json.load(tar.extractfile("package/package.json"))
            check(meta["name"] == name and meta["version"] == VERSION, name)
            check(not any(meta.get(k) for k in ("scripts", "dependencies", "bundledDependencies")), "Unexpected install behavior")
            check(meta["repository"] == MAIN["repository"], "Repository mismatch")
            check(meta["publishConfig"]["tag"] == "latest", "Unexpected tag")
            if name == "subqcl":
                check(meta == MAIN and path.stat().st_size < 50000, "Oversized or stale launcher")
                expected = ["package.json","bin/subqcl.cjs","bin/native-integrity.json","README.md","skill/SKILL.md"]
                expected += [str(file.relative_to(ROOT.parent)) for folder in ("clients","references") for file in (ROOT.parent/"skill"/folder).glob("*.md")]
                for file in expected:
                    check(tar.extractfile("package/"+file).read() == ((ROOT.parent if file.startswith("skill/") else ROOT)/file).read_bytes(), file)
                exe = "bin/subqcl.cjs"
            else:
                target = name.removeprefix("subqcl-")
                system, cpu = target.split("-")
                check(meta["os"] == [system] and meta["cpu"] == [cpu], "Incorrect platform filter")
                check(not meta.get("optionalDependencies"), "Nested platform dependencies")
                exe = "subqcl.exe" if system == "win32" else "subqcl"
                expected = ["package.json","THIRD_PARTY_NOTICES.txt",exe]
                payload = tar.extractfile("package/"+exe).read()
                check(hashlib.sha256(payload).hexdigest() == pins[target], target)
            check(sorted(tar.getnames()) == sorted("package/"+f for f in expected), "Unexpected files in "+name)
            check(all(m.isfile() and m.mode & 4 for m in tar), "Unexpected file permissions")
            check(tar.getmember("package/"+exe).mode & 1, "Executable permission missing")
        packages[name] = (meta, path, integrity)
    return packages


def run_tests(packages, tmp):
    downloaded = []

    class Registry(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            path = urlsplit(self.path).path
            name = path.split("/")[1]
            if name not in packages:
                self.send_error(404)
                return
            meta, tar, integrity = packages[name]
            suffix = f"/{name}/-/{tar.name}"
            if path == "/"+name:
                dist = {"tarball": registry+suffix, "integrity": integrity}
                data = json.dumps({"name":name, "dist-tags":{"latest":VERSION},
                                   "versions":{VERSION:{**meta,"dist":dist}}}).encode()
                mime = "application/json"
            elif path == suffix:
                downloaded.append(name)
                data = tar.read_bytes()
                mime = "application/octet-stream"
            else:
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header("Content-Type",mime)
            self.send_header("Content-Length",str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    with ThreadingHTTPServer(("127.0.0.1",0),Registry) as server:
        registry = "http://127.0.0.1:"+str(server.server_port)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        env = {"PATH":os.environ["PATH"],"HOME":str(tmp),"npm_config_userconfig":os.devnull,
               "npm_config_registry":registry+"/","npm_config_update_notifier":"false",
               "npm_config_fund":"false","npm_config_audit":"false","npm_config_ignore_scripts":"true",
               "npm_config_fetch_retries":"0","npm_config_globalconfig":str(tmp/"globalrc")}

        def run(*args, error=None):
            proc = subprocess.run(args, env=env, cwd=tmp, text=True, capture_output=True, timeout=45)
            if error:
                check(proc.returncode != 0 and error in proc.stderr, f"Expected {error}: {proc.stderr[:200]}")
            else:
                check(proc.returncode == 0, proc.stderr[:350])
            return proc.stdout.strip()

        def fresh(label):
            downloaded.clear()
            env["npm_config_cache"] = str(tmp/("cache-"+label))

        host = run("node","-p","process.platform+'-'+process.arch")
        check(host in TARGETS, "Unsupported test host")
        try:
            for target in TARGETS:
                fresh(target)
                system, cpu = target.split("-")
                prefix = tmp/target
                run("npm","install","--global","--prefix",prefix,"--os="+system,"--cpu="+cpu,"subqcl@latest")
                chosen = "subqcl-"+target
                check(sorted(downloaded) == ["subqcl",chosen], f"{target} fetched {downloaded}")
                print(target, "tarball bytes", sum(packages[n][1].stat().st_size for n in downloaded))
            fresh("npx")
            check(run("npx","--yes","subqcl@latest","--version") == VERSION, "npx failed")
            check(sorted(downloaded) == ["subqcl","subqcl-"+host], "Unexpected npx downloads")
            check(json.loads(run("npx","--yes","subqcl@latest","status"))["state"] == "not_authorized","npx status")
            # Bootstrap without a global installation or any real device traffic.
            # A synthetic pending grant is not due to poll during this test.
            fresh("setup")
            saved = env.copy()
            home = tmp / "new user"
            state = home / ".config/subqcl"
            state.mkdir(parents=True, mode=0o700)
            pending = state / "session.json"
            pending.write_text(json.dumps({"Site":"https://subaihubda.koudingvip.com",
                "verification_uri":"https://subaihubda.koudingvip.com/devices",
                "device_code":"a"*32+"."+"d"*43,"user_code":"ABCD-EFGH-2345",
                "interval":5,"next":4102444800,"expires_at":4102445800}))
            pending.chmod(0o600)
            prefix = tmp / "no-global"
            env.update(HOME=str(home), npm_config_prefix=str(prefix), npm_config_omit="optional")
            launch = ["npx","-y","--include=optional","--ignore-scripts","subqcl@"+VERSION]
            setup = [*launch,"--env","dev","setup","--client","workbuddy"]
            result = json.loads(run(*setup))
            check(result["next_action"] == "show_authorization" and
                  result["connection"]["user_code"] == "ABCD-EFGH-2345", "Pairing was not reused")
            check(not (prefix/"bin/subqcl").exists() and not (prefix/"lib/node_modules/subqcl").exists(), "Unexpected global install")
            executable = Path(result["executable"])
            check(executable.is_file() and executable.resolve().parent == (state/"bin").resolve(), "Transient MCP path")
            check(result["fallback_argv"] == [str(executable),"--env","dev","account","overview"], "Unscoped fallback")
            config = json.loads((home/".workbuddy/mcp.json").read_text())
            check(config["mcpServers"]["tok-local-dev"] == {"command":str(executable),"args":["--env","dev","mcp"]}, "Transient MCP registration")
            reference = home / ".workbuddy/skills/subqcl/references/account.md"
            reference.rename(home/"missing-reference")
            check(json.loads(run(*setup))["skill"] == "saved" and reference.is_file(), "Missing Skill references not repaired")
            check(not json.loads(run(*setup))["changed"], "Repeated setup changed files")
            Path(env["npm_config_cache"]).rename(tmp/"detached-npx-cache")
            env["PATH"] = str(home / "empty-path")
            check(json.loads(run(*result["cli_argv"],"mcp","check","--client","workbuddy"))["tools"] == 41, "MCP depended on npm cache or PATH")
            pending.rename(home/"expired-fixture")
            run(*result["fallback_argv"],error="login_required")
            env = saved
            print("Pinned npx setup, pending reuse, missing reference repair and cache-free MCP passed")
            cli = tmp/host/"bin/subqcl"
            check(run(cli,"--version")==VERSION,"npm version")
            info=json.loads(run(cli,"--help"))
            check(info["site"]=="https://tok.my" and info["version"]==VERSION.split("-")[0] and "login --wait" in info["commands"],"Native help")
            check(json.loads(run(cli,"status"))["state"]=="not_authorized","Unexpected identity")
            # Run the exact launcher users install in a disposable HOME.
            for name, site in (("dev","subaihubda.koudingvip.com"),("pre","tokenpre.koudingvip.com"),("prod","tok.my")):
                check(json.loads(run(cli,"--env",name,"--help"))["site"]=="https://"+site,"wrong host")
            run(cli,"--env","bad","status",error="invalid_environment")
            for host_client in ("codex","claude","workbuddy","gemini","cursor","opencode","codex-desktop","claude-desktop","vscode","openclaw","windsurf","qoder-cli","codebuddy-cli"):
                installed=json.loads(run(cli,"install","--client",host_client))
                check(installed.get("changed") and installed["session_tools"]=="unknown", "host state was overstated")
                check(json.loads(run(cli,"mcp","check","--client",host_client))["tools"]==41,"MCP discovery")
                check(not json.loads(run(cli,"install","--client",host_client))["changed"],"installer not idempotent")
                check(json.loads(run(cli,"rollback","--id",installed["backup_id"]))["state"]=="restored","rollback")
            print("Thirteen client profiles installed, probed and rolled back")
            # Send only offline requests. Stdio must stay free of wrapper output.
            messages = [
                {"id":1, "method":"initialize", "params":{"protocolVersion":"2025-03-26",
                    "clientInfo":{"name":"npm-check","version":"1"},"capabilities":{}}},
                {"method":"notifications/initialized"},
                {"id":2, "method":"tools/list","params":{}},
            ]
            with subprocess.Popen([cli, "mcp"], cwd=tmp, env=env, text=True,
                                  stdin=subprocess.PIPE,stdout=subprocess.PIPE) as proc:
                import select
                try:
                    for message in messages:
                        proc.stdin.write(json.dumps({"jsonrpc":"2.0",**message})+"\n")
                        proc.stdin.flush()
                        if "id" not in message:
                            continue
                        check(select.select([proc.stdout],[],[],10)[0], "MCP response timed out")
                        reply = json.loads(proc.stdout.readline())
                        check(reply.get("id")==message["id"] and "result" in reply, "MCP handshake failed")
                    names = {tool["name"] for tool in reply["result"]["tools"]}
                    check({"login_start","login_resume","usage","status","me","model_capabilities","gateway_check","gateway_status","gateway_diagnose","gateway_probe","gateway_rotate","model_probe"} <= names, "MCP tools missing")
                    check(not any(n.startswith("admin_") for n in names), "Unexpected administrative tools")
                    check(not any(n.startswith("admin") for n in info["commands"]), "Unexpected admin help")
                    print("Public MCP tools",len(names))
                    proc.stdin.close()
                    check(proc.wait(timeout=10)==0, "MCP failed on EOF")
                finally:
                    if proc.poll() is None:
                        proc.kill()
            native = tmp/host/"lib/node_modules/subqcl/node_modules"/("subqcl-"+host)
            (native/"subqcl").write_bytes(b"corrupted fixture")
            run(cli,"status",error="native_integrity_mismatch")
            pkg = json.loads((native/"package.json").read_text())
            (native/"package.json").write_text(json.dumps({**pkg,"version":"0.0.0"}))
            run(cli,"status",error="native_version_mismatch")
            # npm 11 may install optional packages in global mode even with
            # --omit=optional. Check a missing global package independently.
            native.rename(tmp/"detached")
            run(cli,"--help",error="native_package_missing")
            fresh("omit")
            project = tmp/"omit"
            project.mkdir()
            (project/"package.json").write_text('{"name":"omit-test","private":true}')
            run("npm","install","--prefix",project,"--omit=optional","subqcl@latest")
            run(project/"node_modules/.bin/subqcl","--help",error="native_package_missing")
            check(downloaded==["subqcl"],"Unexpected native fetch with --omit=optional")
            # Only the active temporary npm prefix can be detached.
            fresh("uninstallation")
            uninstall_prefix = tmp / "uninstall-only"
            run("npm","install","--global","--prefix",uninstall_prefix,"subqcl@latest")
            env["npm_config_prefix"] = str(uninstall_prefix)
            cli = uninstall_prefix/"bin/subqcl"
            scope = ("uninstall", "--client", "workbuddy", "--npm-global")
            check(json.loads(run(cli,*scope))["changed"] is False and cli.exists(), "Uninstall preview changed CLI")
            check(json.loads(run(cli,*scope,"--confirm"))["state"]=="uninstalled", "Uninstall did not remove current package")
            check(not cli.exists() and (tmp/host/"bin/subqcl").exists(), "Uninstall touched another prefix or left a stale entry")
            print("Global CLI, npx, missing dependency, version, digest and scoped uninstall passed")
        finally:
            server.shutdown()


if __name__ == "__main__":
    packages = inspect_packages()
    with tempfile.TemporaryDirectory(prefix="subqcl-npm-") as tmp:
        run_tests(packages, Path(tmp))

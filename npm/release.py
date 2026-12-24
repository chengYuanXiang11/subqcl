"""Stable releases only. The default command never changes GitHub or npm."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import subprocess
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen
from zipfile import ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parent.parent
REPO = "chengYuanXiang11/subqcl"
REGISTRY = "https://registry.npmjs.org/"
PACKAGES = ("subqcl-darwin-arm64", "subqcl-darwin-x64", "subqcl-linux-arm64",
            "subqcl-linux-x64", "subqcl-win32-x64", "subqcl")
MAIN = json.loads((ROOT / "npm/package.json").read_text())
VERSION = MAIN["version"]
TAG = "v" + VERSION
CORE = VERSION.split("-")[0]
NATIVE = ROOT / "release" / CORE
SITE = ROOT / "release/subqcl-site.zip"


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def release_order(version, *, previous=False):
    # The historical latest tag can still point at a pre-release.
    suffix = r"(?:-beta\.([0-9]+))?" if previous else ""
    match = re.fullmatch(r"(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})" + suffix, version)
    require(match, "Expected X.Y.Z")
    parts = match.groups()
    return (*map(int, parts[:3]), len(parts) == 3 or parts[3] is None)


def preflight():
    release_order(VERSION)
    require(MAIN["name"] == "subqcl" and MAIN["optionalDependencies"] ==
            dict.fromkeys(PACKAGES[:-1], VERSION), "Unexpected packages")
    require(MAIN["repository"]["url"] == "git+https://github.com/" + REPO + ".git", "Repository mismatch")
    require(MAIN["publishConfig"] == {"tag": "latest", "access": "public", "registry": REGISTRY},
            "Unexpected publish configuration")
    require(f'const version = "{CORE}"' in (ROOT / "main.go").read_text(), "Native version mismatch")
    for file in ("INSTALL.md", "INSTALL.en.md", "README.md", "npm/README.md"):
        require("subqcl@" + VERSION in (ROOT / file).read_text(), "Version mismatch in " + file)
    if os.getenv("GITHUB_REF_TYPE") == "tag":
        require(os.getenv("GITHUB_REF_NAME") == TAG, "Tag does not match package version")


def site_bundle():
    files = {"docs/" + f: ROOT / f for f in ("INSTALL.md", "INSTALL.en.md")}
    for file in (ROOT / "skill").rglob("*.md"):
        files["skills/subqcl/" + file.relative_to(ROOT / "skill").as_posix()] = file
    cli = subprocess.check_output(["go", "run", ".", "docs", "--json"], cwd=ROOT)
    require(json.loads(cli)["version"] == CORE, "CLI reference version mismatch")
    import io
    skill_zip = io.BytesIO()
    with ZipFile(skill_zip, "w") as kit:
        for name, path in sorted(files.items()):
            if name.startswith("skills/subqcl/"):
                kit.writestr(ZipInfo(name.removeprefix("skills/")), path.read_bytes())
        for doc in ("INSTALL.md", "INSTALL.en.md"):
            kit.writestr(ZipInfo(doc), (ROOT / doc).read_bytes())
    manifest = json.loads((NATIVE / "manifest.json").read_text())
    require(manifest["version"] == CORE and len(manifest["files"]) == 5, "Native manifest mismatch")
    for row in manifest["files"]:
        file = row["file"]
        require(Path(file).name == file and hashlib.sha256((NATIVE / file).read_bytes()).hexdigest()
                == row["sha256"], "Invalid native archive")
        files["downloads/subqcl/" + file] = NATIVE / file
    for file in ("manifest.json", "SHA256SUMS"):
        files["downloads/subqcl/" + file] = NATIVE / file
    with ZipFile(SITE, "w") as archive:
        archive.writestr(ZipInfo("version.txt"), VERSION)
        archive.writestr(ZipInfo("docs/cli.json"), cli)
        archive.writestr(ZipInfo("downloads/subqcl/tok-agent.zip"), skill_zip.getvalue())
        for key, path in sorted(files.items()):
            archive.writestr(ZipInfo(key), path.read_bytes())
    print(SITE.name, hashlib.sha256(SITE.read_bytes()).hexdigest())


def bind(names=PACKAGES):
    # Explicit one-time interactive enrollment. Never revoke or replace another workflow.
    env = dict(os.environ, npm_config_registry=REGISTRY)
    require(set(names) <= set(PACKAGES) and len(set(names)) == len(names), "Invalid selection")
    for name in names:
        print("Configuring", name, flush=True)
        subprocess.run(["npm", "trust", "github", name, "--repo", REPO, "--file", "beta.yml",
                        "--env", "npm-beta", "--allow-publish", "--yes"], check=True, env=env)


def read_registry(name):
    with urlopen(REGISTRY + name, timeout=25) as response:
        doc = json.load(response)
    require(doc["name"] == name, "Unexpected registry response")
    return doc


def verify(name, expected, *, processing=False):
    doc = read_registry(name)
    tags = doc["dist-tags"]
    if "latest" in tags:
        require(release_order(tags["latest"], previous=True) <= release_order(VERSION), "Refusing to move latest backwards: " + name)
    if VERSION not in doc["versions"]:
        require(tags.get("latest") != VERSION, "Inconsistent registry state")
        return False
    dist = doc["versions"][VERSION]["dist"]
    require(dist["integrity"] == expected, "Existing package has different digest: " + name)
    if processing and tags.get("latest") != VERSION:
        return False
    require(tags.get("latest") == VERSION, "Existing package has different tag: " + name)
    url = REGISTRY + name + "/-/" + name + "-" + VERSION + ".tgz"
    require(dist["tarball"] == url, "Unexpected download URL")
    with urlopen(url, timeout=35) as response:
        digest = hashlib.sha512(response.read(12 << 20)).digest()
    require("sha512-" + base64.b64encode(digest).decode() == expected, "Download mismatch: " + name)
    return True


def publish_one(path):
    subprocess.run(["npm", "publish", str(path), "--access=public", "--tag=latest",
                    "--ignore-scripts", "--registry=" + REGISTRY, "--fetch-retries=0"],
                   cwd=ROOT / "npm", check=True, timeout=180)


def wait_for_publication(name, digest):
    # The registry may accept a PUT while the package is still being processed.
    # Only GET requests are retried. Never issue a second publish in this job.
    deadline = time.monotonic() + 600
    delay = 2
    while time.monotonic() < deadline:
        time.sleep(min(delay, max(0, deadline - time.monotonic())))
        try:
            if verify(name, digest, processing=True):
                return
        except HTTPError as exc:
            if exc.code not in (404, 408, 429, 500, 502, 503, 504):
                raise
        except (URLError, TimeoutError, ConnectionError):
            pass
        delay = min(delay * 2, 30)
        print("Awaiting registry visibility:", name, VERSION, flush=True)
    raise RuntimeError("Unverified publication: " + name)


def publish(packages):
    # Check all six before the first write. A network or permission error never means absent.
    present = {name: verify(name, packages[name][2]) for name in PACKAGES}
    for name in PACKAGES:
        _, path, digest = packages[name]
        if not present[name]:
            try:
                publish_one(path)
            except (subprocess.CalledProcessError, subprocess.TimeoutExpired):
                print("Publish result unclear, checking registry without replay:", name)
            wait_for_publication(name, digest)
        print("Verified", name, VERSION)


def sync_mirror(packages):
    """Only published packages, never npm credentials. Do not retry a PUT."""
    registry = "https://registry.npmmirror.com/"
    pending = set(PACKAGES)
    for name in PACKAGES:
        try:
            request = Request(f"{registry}-/package/{name}/syncs", method="PUT",
                              headers={"Content-Type": "application/json"}, data=b"{}")
            with urlopen(request, timeout=6):
                pass
        except (OSError, URLError):
            print("Mirror trigger unavailable:", name)
    for delay in (0, 3, 8):
        if not pending:
            break
        time.sleep(delay)
        for name in sorted(pending):
            try:
                with urlopen(f"{registry}{name}/{VERSION}", timeout=5) as response:
                    info = json.load(response)
            except (OSError, URLError, ValueError):
                continue
            if info.get("name") != name or info.get("version") != VERSION:
                continue
            require(info.get("dist", {}).get("integrity") == packages[name][2],
                    "Mirror integrity mismatch: " + name)
            pending.remove(name)
    if pending:
        print("::warning::Mirror not yet verified. Use the official registry for", *sorted(pending))
    return pending


def smoke():
    # Never execute an install script or use a developer's local npm cache.
    with tempfile.TemporaryDirectory() as tmp:
        env = {"HOME": tmp, "PATH": os.environ["PATH"], "npm_config_registry": REGISTRY,
               "npm_config_cache": tmp + "/cache", "npm_config_ignore_scripts": "true",
               "npm_config_userconfig": os.devnull, "npm_config_audit": "false"}
        subprocess.run(["npm", "install", "--global", "--prefix", tmp, "--include=optional",
                        "subqcl@latest"], check=True, cwd=tmp, env=env, timeout=180)
        exe = Path(tmp) / "bin/subqcl"
        for args, expected in [([exe, "--version"], VERSION),
                               (["npx", "--yes", "subqcl@latest", "--version"], VERSION)]:
            got = subprocess.check_output(args, cwd=tmp, env=env, text=True, timeout=90)
            require(got.strip() == expected, "Wrong installed version")
        status = subprocess.check_output([exe, "status"], cwd=tmp, env=env, text=True, timeout=30)
        require(json.loads(status)["state"] == "not_authorized", "Unexpected session")


def release_event(event):
    return (event.get("ref") == "refs/tags/" + TAG and event.get("created") is True
            and event.get("deleted") is False and event.get("forced") is False)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", nargs="?", default="plan", choices=["plan", "bind", "bundle", "publish"])
    parser.add_argument("--only", nargs="+", choices=PACKAGES, help="Bind only these unconfigured packages")
    options = parser.parse_args()
    action = options.action
    if options.only and action != "bind":
        parser.error("--only is for bind")
    preflight()
    print(REPO, TAG, "beta.yml", "npm-beta", *PACKAGES, flush=True)
    if action == "bind":
        bind(options.only or PACKAGES)
    elif action == "bundle":
        site_bundle()
    elif action == "publish":
        require(os.getenv("GITHUB_ACTIONS") == "true" and os.getenv("GITHUB_REPOSITORY") == REPO
                and os.getenv("GITHUB_EVENT_NAME") == "push" and os.getenv("GITHUB_REF") == "refs/tags/" + TAG
                and os.getenv("ACTIONS_ID_TOKEN_REQUEST_URL") and os.getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN"),
                "Requires a GitHub tag push and OIDC")
        require(release_event(json.loads(Path(os.environ["GITHUB_EVENT_PATH"]).read_text())),
                "Only a newly created version tag may publish")
        packages = runpy.run_path(str(ROOT / "npm/check-release.py"))["inspect_packages"]()
        publish(packages)
        smoke()
        sync_mirror(packages)


if __name__ == "__main__":
    main()

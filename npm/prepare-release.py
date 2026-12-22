"""Create a small launcher and exact-version platform tarballs, without publishing."""
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
from tempfile import TemporaryDirectory
import zipfile

ROOT = Path(__file__).resolve().parent
MAIN = json.loads((ROOT / "package.json").read_text())
VERSION = MAIN["version"]
NATIVE = VERSION.split("-")[0]
RELEASE = ROOT.parent / "release" / NATIVE
OUTPUT = ROOT / "dist" / VERSION
TARGETS = ("darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64", "windows-amd64")


def write_json(path, obj):
    path.write_text(json.dumps(obj, indent=2) + "\n")
    path.chmod(0o644)


def notices():
    def go(*args):
        return subprocess.check_output(["go", *args], cwd=ROOT.parent, text=True).strip()

    cache = Path(go("env", "GOMODCACHE"))
    modules = [("Go", Path(go("env", "GOROOT")))]
    for mod in json.loads(go("mod", "edit", "-json"))["Require"]:
        rel = mod["Path"] + "@" + mod["Version"]
        modules.append((rel, cache / re.sub("[A-Z]", lambda m: "!"+m[0].lower(), rel)))
    text = []
    for name, path in modules:
        text.extend([name, (path / "LICENSE").read_text()])
        if (path / "NOTICE").is_file():
            text.append((path / "NOTICE").read_text())
    return "\n\n".join(text) + "\n"


def pack(folder, dest, env):
    result = subprocess.check_output(
        ["npm", "pack", "--offline", "--ignore-scripts", "--json", "--pack-destination", dest],
        cwd=folder, env=env, text=True,
    )
    row, = json.loads(result)
    tar = dest / row["filename"]
    integrity = "sha512-" + base64.b64encode(hashlib.sha512(tar.read_bytes()).digest()).decode()
    if integrity != row["integrity"]:
        raise ValueError("npm pack checksum mismatch")
    print(row["name"], tar.stat().st_size)
    return {"file": tar.name, "bytes": tar.stat().st_size, "integrity": integrity}


def build(stage):
    env = {"PATH":os.environ["PATH"], "HOME":str(stage), "npm_config_userconfig":os.devnull,
           "npm_config_cache":str(stage/"cache"), "npm_config_update_notifier":"false"}
    manifest = json.loads((RELEASE/"manifest.json").read_text())
    checks = {row["file"]:row["sha256"] for row in manifest["files"]}
    if manifest["version"] != NATIVE or not re.fullmatch(r"\d+\.\d+\.\d+-beta\.\d+", VERSION):
        raise ValueError("Invalid native or npm version")
    pins, packages = {}, {}
    licenses = notices()
    dest = stage/"tarballs"
    dest.mkdir()
    for target in TARGETS:
        system, arch = target.split("-")
        win = system == "windows"
        platform = "win32" if win else system
        cpu = "x64" if arch == "amd64" else arch
        key = platform + "-" + cpu
        name = "subqcl-" + key
        filename = "subqcl-" + target + (".zip" if win else ".tar.gz")
        archive = RELEASE/filename
        if hashlib.sha256(archive.read_bytes()).hexdigest() != checks[filename]:
            raise ValueError("Native archive checksum mismatch: " + target)
        exe = "subqcl.exe" if win else "subqcl"
        docs = ["README.md", "skill/SKILL.md"]
        docs.extend(str(f.relative_to(ROOT.parent)) for folder in ("clients", "references")
                    for f in (ROOT.parent/"skill"/folder).glob("*.md"))
        with (zipfile.ZipFile(archive) if win else tarfile.open(archive, "r:gz")) as z:
            entries = z.namelist() if win else z.getnames()
            if sorted(entries) != sorted([exe, "THIRD_PARTY_NOTICES.txt", *docs]):
                raise ValueError("Unexpected native archive contents: " + target)
            for file in docs:
                content = z.read(file) if win else z.extractfile(file).read()
                if content != (ROOT.parent/file).read_bytes():
                    raise ValueError("Stale native documentation: " + file)
            data = z.read(exe) if win else z.extractfile(exe).read()
        pins[key] = hashlib.sha256(data).hexdigest()
        folder = stage/key
        folder.mkdir()
        (folder/exe).write_bytes(data)
        (folder/exe).chmod(0o755)
        (folder/"THIRD_PARTY_NOTICES.txt").write_text(licenses)
        (folder/"THIRD_PARTY_NOTICES.txt").chmod(0o644)
        write_json(folder/"package.json", {
            "name":name, "version":VERSION, "description":f"Native subqcl binary for {key}",
            "repository":MAIN["repository"], "homepage":MAIN["homepage"],
            "os":[platform], "cpu":[cpu], "license":MAIN["license"],
            "files":[exe,"THIRD_PARTY_NOTICES.txt"], "publishConfig":MAIN["publishConfig"],
        })
        packages[name] = pack(folder, dest, env)
    if MAIN.get("optionalDependencies") != {name:VERSION for name in packages}:
        raise ValueError("Pin every platform package to the launcher version")
    # Use an isolated staging directory so old archives and working files cannot leak.
    launcher = stage/"launcher"
    (launcher/"bin").mkdir(parents=True)
    for f in ("package.json","README.md","bin/subqcl.cjs"):
        shutil.copyfile(ROOT/f,launcher/f)
        (launcher/f).chmod(0o755 if f.endswith(".cjs") else 0o644)
    (launcher/"skill").mkdir()
    shutil.copyfile(ROOT.parent/"skill/SKILL.md", launcher/"skill/SKILL.md")
    (launcher/"skill/SKILL.md").chmod(0o644)
    for folder in ("references","clients"):
        (launcher/"skill"/folder).mkdir()
        for src in (ROOT.parent/"skill"/folder).glob("*.md"):
            target=launcher/"skill"/folder/src.name
            shutil.copyfile(src,target)
            target.chmod(0o644)
    write_json(launcher/"bin/native-integrity.json",pins)
    packages["subqcl"] = pack(launcher,dest,env)
    write_json(dest/"manifest.json",packages)
    OUTPUT.mkdir(parents=True,exist_ok=True)
    for item in dest.glob("*.tgz"):
        item.replace(OUTPUT/item.name)
    (dest/"manifest.json").replace(OUTPUT/"manifest.json")
    write_json(ROOT/"bin/native-integrity.json",pins)


if __name__ == "__main__":
    if sys.argv[1:] == ["--notices"]:
        print(notices(), end="")
        sys.exit(0)
    with TemporaryDirectory(prefix=".staging-",dir=ROOT) as tmp:
        build(Path(tmp))

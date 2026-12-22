#!/usr/bin/env python3
"""Plugento 插件脚手架：生成一个可直接加载的 Python MCP stdio 工具插件目录。

用法:
    python plugento_init.py my-plugin --name "我的插件" --description "插件说明" --dir plugins/my-plugin
"""
from __future__ import annotations

import argparse
import json
import re
import shutil
import sys
from pathlib import Path

PLUGIN_ID = re.compile(r"^[a-z0-9][a-z0-9-]*$")


def _template_dir() -> Path:
    return Path(__file__).resolve().parents[2] / "plugins" / "_template"


def scaffold(plugin_id: str, target: Path, name: str | None = None,
             description: str | None = None, force: bool = False) -> Path:
    if not PLUGIN_ID.match(plugin_id):
        raise ValueError("plugin id 必须匹配 ^[a-z0-9][a-z0-9-]*$")
    has_contents = target.exists() and (not target.is_dir() or any(target.iterdir()))
    if has_contents and not force:
        raise FileExistsError("目标目录非空：%s（使用 --force 覆盖）" % target)
    template = _template_dir()
    if not template.is_dir():
        raise FileNotFoundError("找不到模板目录：%s" % template)
    target.mkdir(parents=True, exist_ok=True)
    for src in template.rglob("*"):
        if src.is_dir() or src.name == "README.md":
            continue
        rel = src.relative_to(template)
        dst = target / rel
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)
    manifest_path = target / "plugin.json"
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    manifest["id"] = plugin_id
    manifest["name"] = name or plugin_id
    manifest["description"] = description or "由 plugento_init 生成的工具插件"
    manifest_path.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    server = target / "server.py"
    server_text = server.read_text(encoding="utf-8")
    server_text = server_text.replace(
        'sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", "sdk", "plugin-sdk-python"))',
        "sys.path.insert(0, %s)" % json.dumps(str(Path(__file__).resolve().parent)),
    )
    server_text = server_text.replace('Plugin(name="my-plugin"', 'Plugin(name="%s"' % plugin_id)
    server.write_text(server_text, encoding="utf-8")
    return target


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="生成 Plugento Python 工具插件脚手架")
    parser.add_argument("plugin_id")
    parser.add_argument("--name")
    parser.add_argument("--description")
    parser.add_argument("--dir", dest="target")
    parser.add_argument("--force", action="store_true")
    args = parser.parse_args(argv)
    target = Path(args.target) if args.target else Path("plugins") / args.plugin_id
    try:
        out = scaffold(args.plugin_id, target, args.name, args.description, args.force)
    except (ValueError, FileExistsError, FileNotFoundError) as exc:
        print("错误：%s" % exc, file=sys.stderr)
        return 2
    print("已生成插件脚手架：%s" % out)
    print("下一步：cd %s && python server.py" % out)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

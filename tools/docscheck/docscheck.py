"""Check Zensical page metadata, navigation, and local links."""

import argparse
from html.parser import HTMLParser
from pathlib import Path
import re
import sys
import tomllib
from urllib.parse import unquote, urlsplit

import markdown
import yaml


class PageHTML(HTMLParser):
    def __init__(self, html):
        super().__init__()
        self.headings = 0
        self.ids = set()
        self.links = []
        self.feed(html)
        self.close()

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "h1":
            self.headings += 1
        if attrs.get("id"):
            self.ids.add(attrs["id"])
        if tag == "a" and attrs.get("name"):
            self.ids.add(attrs["name"])
        for attr in ("href", "src"):
            if attrs.get(attr):
                self.links.append(attrs[attr])


def nav_pages(entries):
    for entry in entries:
        if isinstance(entry, str):
            target = urlsplit(entry)
            if not (target.scheme or target.netloc) and target.path.endswith(".md"):
                yield unquote(target.path).lstrip("/")
        elif isinstance(entry, list):
            yield from nav_pages(entry)
        elif isinstance(entry, dict):
            yield from nav_pages(entry.values())


def page_content(path):
    lines = path.read_text(encoding="utf-8").splitlines()
    if not lines or lines[0] != "---":
        return {}, "\n".join(lines)
    try:
        end = lines.index("---", 1)
    except ValueError as exc:
        raise ValueError(f"{path}: unterminated frontmatter") from exc
    meta = yaml.safe_load("\n".join(lines[1:end]))
    if not isinstance(meta, dict):
        raise ValueError(f"{path}: frontmatter must be a mapping")
    return meta, "\n".join(lines[end + 1:])


FENCE = re.compile(r"^ {0,3}(`{3,}|~{3,})(.*)$")


def fenced_languages(body):
    languages = []
    fence = None
    for line in body.splitlines():
        match = FENCE.match(line)
        if fence is None:
            if not match:
                continue
            marker, info = match.groups()
            if marker[0] == "`" and "`" in info:
                continue
            fence = (marker[0], len(marker))
            parts = info.strip().split(maxsplit=1)
            if parts:
                languages.append(parts[0])
        elif match:
            marker, info = match.groups()
            if marker[0] == fence[0] and len(marker) >= fence[1] and not info.strip():
                fence = None
    return languages


def custom_fence_names(project):
    extensions = project.get("markdown_extensions", {})
    superfences = extensions.get("pymdownx", {}).get("superfences", {})
    fences = superfences.get("custom_fences", [])
    return {
        fence["name"]
        for fence in fences
        if isinstance(fence, dict) and fence.get("name")
    }


def link_exists(docs, current, link, rendered):
    target = urlsplit(link)
    if target.scheme or target.netloc:
        return True
    name = unquote(target.path)
    if not name:
        path = current
    elif name.startswith("/"):
        path = docs / name.lstrip("/")
    else:
        path = current.parent / name
    path = path.resolve()
    if not path.is_relative_to(docs):
        return False

    candidates = (path, path / "index.md", path.with_suffix(".md")) if path != docs else (
        path / "index.md",
    )
    for candidate in candidates:
        page = rendered.get(candidate)
        if page is not None:
            return not target.fragment or unquote(target.fragment) in page.ids
        if candidate == path and candidate.is_file():
            return candidate.suffix != ".md"
    return False


LLMS_URL = re.compile(r"https?://[^\s<>`'\)]+")


def strip_code_fences(text):
    kept = []
    fence = None
    for line in text.splitlines():
        match = FENCE.match(line)
        if fence is None:
            if match:
                marker, info = match.groups()
                if marker[0] == "`" and "`" in info:
                    kept.append(line)
                    continue
                fence = (marker[0], len(marker))
                continue
        else:
            if match and match.group(1)[0] == fence[0] and len(match.group(1)) >= fence[1] and not match.group(2).strip():
                fence = None
            continue
        kept.append(line)
    return "\n".join(kept)


def site_url_base(site_url):
    base = urlsplit(site_url)
    base_path = base.path if base.path.endswith("/") else base.path + "/"
    return base, base_path


def is_site_url(raw_url, site_url):
    base, base_path = site_url_base(site_url)
    target = urlsplit(raw_url)
    if target.scheme not in ("http", "https") or target.netloc != base.netloc:
        return False
    return target.path == base_path.rstrip("/") or target.path.startswith(base_path)


def llms_url_page(docs, site_url, raw_url):
    base, base_path = site_url_base(site_url)
    target = urlsplit(raw_url)
    if target.scheme not in ("http", "https") or target.netloc != base.netloc:
        return None
    if target.path == base_path.rstrip("/"):
        rel = ""
    elif target.path.startswith(base_path):
        rel = unquote(target.path[len(base_path):])
    else:
        return None
    trimmed = rel.rstrip("/")
    if not trimmed:
        candidate = docs / "index.md"
        return candidate if candidate.is_file() else None
    for relative in (trimmed, trimmed + ".md", trimmed + "/index.md"):
        candidate = (docs / relative).resolve()
        if candidate.is_relative_to(docs) and candidate.is_file():
            return candidate
    return None


def docs_map_section(text):
    lines = text.splitlines()
    start = None
    for index, line in enumerate(lines):
        if line.strip().lower() == "## docs":
            start = index + 1
            break
    if start is None:
        return None
    section = []
    for line in lines[start:]:
        if line.startswith("#"):
            break
        section.append(line)
    return "\n".join(section)


def llms_findings(docs, site_url, nav):
    llms = docs / "llms.txt"
    if not llms.is_file():
        return ["docs/llms.txt: file does not exist"]
    text = llms.read_text(encoding="utf-8")
    findings = []
    active = strip_code_fences(text)
    for match in LLMS_URL.finditer(active):
        url = match.group(0).rstrip(".,;:")
        if is_site_url(url, site_url) and llms_url_page(docs, site_url, url) is None:
            findings.append(f"docs/llms.txt: listed URL has no page: {url}")
    section = docs_map_section(text)
    if section is None:
        findings.append("docs/llms.txt: missing Docs section")
        return findings
    listed = set()
    for match in LLMS_URL.finditer(section):
        url = match.group(0).rstrip(".,;:")
        if is_site_url(url, site_url):
            page = llms_url_page(docs, site_url, url)
            if page is not None:
                listed.add(page)
    for name in sorted(nav):
        if (docs / name).resolve() not in listed:
            findings.append(f"docs/llms.txt: nav page {name} is missing from Docs")
    return findings


def check_docs(root):
    with (root / "zensical.toml").open("rb") as config:
        project = tomllib.load(config)["project"]

    docs = (root / project.get("docs_dir", "docs")).resolve()
    if not docs.is_dir():
        raise ValueError(f"docs directory does not exist: {docs}")

    site_url = project.get("site_url")
    if not isinstance(site_url, str) or not site_url.strip():
        raise ValueError("zensical.toml needs site_url for llms.txt checks")

    configured_fences = custom_fence_names(project)
    pinned = set(nav_pages(project["nav"]))
    pages = {
        file.relative_to(docs).as_posix(): file
        for file in sorted(docs.rglob("*.md"))
        if not any(part.startswith(".") for part in file.relative_to(docs).parts)
    }
    findings = [
        f"{name}: nav entry does not name a page" for name in sorted(pinned - pages.keys())
    ]
    findings.extend(llms_findings(docs, site_url, pinned))
    converter = markdown.Markdown(
        extensions=["toc", "attr_list", "tables", "footnotes", "pymdownx.superfences"]
    )
    rendered = {}
    for name, file in pages.items():
        if name not in pinned:
            findings.append(f"{name}: page is missing from nav")
        meta, body = page_content(file)
        description = meta.get("description")
        if not isinstance(description, str) or not description.strip():
            findings.append(f"{name}: page needs a frontmatter description")
        page = PageHTML(converter.reset().convert(body))
        if page.headings != 1:
            findings.append(f"{name}: expected one H1, found {page.headings}")
        for language in fenced_languages(body):
            if language not in configured_fences:
                findings.append(
                    f"{name}: fenced language {language!r} has no configured custom fence"
                )
        rendered[file] = page
    for name, file in pages.items():
        for link in sorted(set(rendered[file].links)):
            if not link_exists(docs, file, link, rendered):
                findings.append(f"{name}: broken internal link {link!r}")
    return findings


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path.cwd())
    args = parser.parse_args()
    try:
        findings = check_docs(args.root)
    except (OSError, ValueError, KeyError, yaml.YAMLError) as exc:
        print(f"docscheck: {exc}", file=sys.stderr)
        return 2
    for finding in findings:
        print(finding, file=sys.stderr)
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())

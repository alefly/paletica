#!/usr/bin/env python3
"""Build/test and package a self-contained Linux release with its full source."""
import argparse
import hashlib
import os
from pathlib import Path
import re
import subprocess
import tarfile


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--arch', choices=['amd64', 'arm64'], default='amd64')
    parser.add_argument('--version', default='1.0.0')
    args = parser.parse_args()
    if not re.fullmatch(r'[A-Za-z0-9._+-]+', args.version):
        parser.error('version may contain only letters, digits, dot, underscore, + and -')
    root = Path(__file__).resolve().parent.parent
    subprocess.run(['go', 'test', './...'], cwd=root, check=True)
    subprocess.run(['go', 'vet', './...'], cwd=root, check=True)
    binary = root / 'bin' / ('paletica-linux-' + args.arch)
    binary.parent.mkdir(exist_ok=True)
    env = dict(os.environ, GOOS='linux', GOARCH=args.arch, CGO_ENABLED='0')
    subprocess.run(['go', 'build', '-trimpath', '-ldflags',
                    '-s -w -X main.version=' + args.version,
                    '-o', str(binary), './cmd/paletica'], cwd=root, env=env, check=True)
    dist = root / 'dist'
    dist.mkdir(exist_ok=True)
    archive = dist / ('paletica-linux-' + args.arch + '.tar.gz')
    include = ['README.md', 'AGENTS.md', 'go.mod', 'go.sum', '.gitignore', '.gitattributes',
               'cmd', 'internal', 'resources', 'examples', 'deploy', 'docs', 'scripts', 'authoring', 'reports']

    def mode(info):
        info.uid = info.gid = 0
        info.uname = info.gname = 'root'
        info.mode = 0o755 if info.isdir() or info.name.endswith('.sh') or info.name == 'paletica/bin/paletica' else 0o644
        return info

    with tarfile.open(archive, 'w:gz') as tar:
        top = tarfile.TarInfo('paletica')
        top.type = tarfile.DIRTYPE
        top.mode = 0o755
        tar.addfile(top)
        for item in include:
            path = root / item
            if path.is_dir():
                tar.add(path, arcname='paletica/' + item, recursive=False, filter=mode)
                for entry in sorted(path.rglob('*')):
                    if '__pycache__' not in entry.parts:
                        tar.add(entry, arcname='paletica/' + entry.relative_to(root).as_posix(), recursive=False, filter=mode)
            else:
                tar.add(path, arcname='paletica/' + item, filter=mode)
        bindir = tarfile.TarInfo('paletica/bin')
        bindir.type = tarfile.DIRTYPE
        bindir.mode = 0o755
        tar.addfile(bindir)
        tar.add(binary, arcname='paletica/bin/paletica', filter=mode)
    digest = hashlib.sha256(archive.read_bytes()).hexdigest()
    checksum = archive.with_name(archive.name + '.sha256')
    checksum.write_text(digest + '  ' + archive.name + '\n', encoding='ascii')
    print(str(archive))
    print(digest)


if __name__ == '__main__':
    main()

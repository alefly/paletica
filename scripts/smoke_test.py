#!/usr/bin/env python3
"""Exercise the actual CLI, process, HTTP responses and live publication."""
import argparse
import copy
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import urllib.error
import urllib.request


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--binary', default='bin/paletica.exe' if os.name == 'nt' else 'bin/paletica')
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    binary = (root / args.binary).resolve()
    if not binary.is_file():
        parser.error('build the binary first: go build -o ' + args.binary + ' ./cmd/paletica')
    with tempfile.TemporaryDirectory(prefix='paletica-smoke-') as temp:
        content = Path(temp) / 'content'

        def publish(source, success=True):
            result = subprocess.run([str(binary), 'publish', '--source', str(source),
                                     '--resources', str(content)], capture_output=True, text=True)
            if (result.returncode == 0) != success:
                raise AssertionError(result.stdout + result.stderr)

        empty_source = Path(temp) / 'empty-source'
        empty_source.mkdir()
        (empty_source / 'levels.json').write_text('{"schema":1,"levels":[]}\n', encoding='utf-8')
        publish(empty_source)
        creationflags = subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0
        process = subprocess.Popen([str(binary), 'serve', '--listen', '127.0.0.1:0',
                                    '--resources', str(content)], stdout=subprocess.PIPE,
                                   stderr=subprocess.STDOUT, text=True, creationflags=creationflags)
        try:
            startup = process.stdout.readline()
            record = json.loads(startup)
            base = 'http://' + record['listen']

            def get(path, status=200, method='GET', headers=None, data=None):
                request = urllib.request.Request(base + path, method=method, headers=headers or {}, data=data)
                try:
                    response = urllib.request.urlopen(request, timeout=5)
                except urllib.error.HTTPError as error:
                    response = error
                with response:
                    body = response.read()
                    assert response.status == status, (path, response.status, body)
                    return body, response.headers

            body, _ = get('/v1/events', status=204, method='POST', headers={'Content-Type':'application/json'}, data=b'{"schema":1,"events":[{"type":"app_open"}]}')
            assert body == b''
            body, _ = get('/v1/players/0b8f6c1e-5d0a-4f0e-9a53-3c1d5a7e2f10', status=204, method='DELETE')
            assert body == b''
            for path in ['/', '/support', '/privacy-policy', '/legal/paletica.css', '/legal/paletica.js']:
                body, headers = get(path)
                assert body and headers['Content-Length'] == str(len(body))
            body, _ = get('/app-ads.txt')
            assert body == (root / 'internal/web/assets/app-ads.txt').read_bytes()
            body, _ = get('/v1/levels?schema=1')
            assert json.loads(body) == {'schema': 1, 'nextCursor': None, 'levels': []}
            publish(root / 'examples/demo')
            body, _ = get('/v1/levels?schema=1&limit=1')
            level = json.loads(body)['levels'][0]
            image, headers = get(level['image']['url'])
            assert hashlib.sha256(image).hexdigest() == level['image']['sha256']
            assert len(image) == level['image']['bytes']
            head, _ = get(level['image']['url'], method='HEAD')
            assert head == b''
            get(level['image']['url'], status=304, headers={'If-None-Match': headers['ETag']})
            candidate = Path(temp) / 'candidate'
            shutil.copytree(root / 'examples/demo', candidate)
            manifest = json.loads((candidate / 'levels.json').read_text())
            first = copy.deepcopy(manifest['levels'][0])
            for number in range(2, 13):
                extra = copy.deepcopy(first)
                extra.update(id='smoke_' + str(number), number=number)
                manifest['levels'].append(extra)
            (candidate / 'levels.json').write_text(json.dumps(manifest), encoding='utf-8')
            publish(candidate)
            body, _ = get('/v1/levels?schema=1&limit=10')
            page = json.loads(body)
            assert len(page['levels']) == 10 and page['nextCursor']
            body, _ = get('/v1/levels?schema=1&cursor=' + page['nextCursor'])
            page = json.loads(body)
            assert [item['number'] for item in page['levels']] == [11, 12]
            assert page['nextCursor'] is None
            manifest['levels'][0]['colors'][0]['recipe'] = [1, 1]
            (candidate / 'levels.json').write_text(json.dumps(manifest), encoding='utf-8')
            publish(candidate, success=False)
            body, _ = get('/healthz')
            assert json.loads(body)['levels'] == 12
            get('/v1/levels?schema=2', status=400)
            get('/v1/images/missing.json', status=404)
            assert get(level['image']['url'])[0] == image
            print('PASS: real process, website, app-ads, exact hashes/bytes, pagination, live publication, immutable levels and stats 204 mocks')
        finally:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
            process.stdout.close()


if __name__ == '__main__':
    main()

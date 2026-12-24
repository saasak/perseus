"""Exercise the installed command shape with a pseudo-terminal and real local IAM."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import pty
import secrets
import select
import sqlite3
import subprocess
import tempfile
import termios
import time
from urllib.parse import urlencode

ROOT = Path(__file__).resolve().parents[1]
IAM = ROOT / 'apps/iam'
PK = [str(ROOT / 'cli/bin/pk'), '-c', 'lab', 'perseus']
HOST = 'iam.lab.test'
EMAIL = 'admin@example.test'
APP = 'stats.lab.test'

# Only the network boundary is simulated. Execute the actual admin and
# recovery code in the local app directory against a disposable SQLite DB.
UC = """#!/bin/sh
set -eu
[ "$*" != 'version -o json' ] || { echo '{"Version":"0.22.0"}'; exit 0; }
[ "$1 $2" = '-c lab' ] || exit 81
shift 2
cd "$TEST_IAM"
case "$1 $2" in
  'machine init'|'caddy deploy'|'volume create'|'deploy -f') exit 0 ;;
  'machine ls') echo '[{"Name":"first","State":"Up"}]' ;;
  'volume ls') echo perseus-iam-data ;;
  'service inspect')
    echo 'CONTAINER ID IMAGE CREATED STATUS IP ADDRESS MACHINE'
    echo 'abcdef123456 v1/perseus-iam:test now Up (healthy) 127.0.0.1 first' ;;
  'exec -T')
    [ "$3" = perseus-iam ] || exit 82
    shift 3
    if [ "$*" = "node health.js" ]; then
      exec node -e "fetch('http://127.0.0.1:'+process.env.TEST_PORT+'/health').then(r=>process.exit(r.status===204?0:1))"
    fi
    exec "$@" ;;
  *) exit 83 ;;
esac
"""


def interactive(env, args, prompts, success=True):
    master, slave = pty.openpty()
    try:
        with subprocess.Popen(PK + args, env=env, stdin=slave, stdout=slave,
                              stderr=slave, cwd=ROOT) as p:
            try:
                output = b''
                for label, value in prompts:
                    while label not in output:
                        assert select.select([master], [], [], 10)[0], output
                        output += os.read(master, 4096)
                    if label != b'Email: ':
                        # Give ReadPassword time to turn off echo after printing.
                        for _ in range(100):
                            if not termios.tcgetattr(slave)[3] & termios.ECHO:
                                break
                            time.sleep(.01)
                        assert not termios.tcgetattr(slave)[3] & termios.ECHO
                    os.write(master, value.encode() + b'\n')
                assert (p.wait(timeout=10) == 0) == success, output
                while select.select([master], [], [], 0)[0]:
                    output += os.read(master, 4096)
                assert termios.tcgetattr(slave)[3] & termios.ECHO
                for label, value in prompts:
                    if label != b'Email: ':
                        assert value.encode() not in output
            finally:
                if p.poll() is None:
                    p.kill()
    finally:
        os.close(master)
        os.close(slave)


def exercise(root, env):
    def pk(*args, ok=True, data=b''):
        result = subprocess.run(PK + list(map(str, args)), env=env, cwd=ROOT,
                                input=data, capture_output=True, timeout=15)
        assert (result.returncode == 0) == ok, result.stderr
        return result.stdout

    def request(path, password=None, cookie=''):
        conn = http.client.HTTPConnection('127.0.0.1', int(env['TEST_PORT']), timeout=5)
        headers = {'Origin': env['ORIGIN'], 'Cookie': cookie,
                   'Content-Type': 'application/x-www-form-urlencoded'}
        body = urlencode(dict(email=EMAIL, password=password)) if password else None
        conn.request('POST' if body else 'GET', path, body, headers)
        res = conn.getresponse()
        res.read()
        conn.close()
        return res.status, res.getheader('set-cookie', '').split(';')[0]

    password = '  ' + secrets.token_hex(12) + '  '
    new = secrets.token_hex(12)
    prompts = [(b'Password (', password), (b'Confirm password:', password)]
    interactive(env, ['init', 'root@host', 'first', 'lab.test'],
                [(b'Email: ', EMAIL)] + prompts)
    interactive(env, ['admin', 'reset', EMAIL], [prompts[0], (prompts[1][0], new)], False)
    pk('admin', 'bootstrap', EMAIL, data=new.encode())  # retry must preserve password
    _, old = request('/login', password)
    assert old
    pk('protect', APP)
    pk('admin', 'grant', EMAIL, APP)
    pk('admin', 'listing', APP, 'show', 'Reports')
    archive = root / 'my backup.pk'
    with sqlite3.connect(env['PK_DATABASE']) as db:
        secret = db.execute("SELECT value FROM settings WHERE key='secret'").fetchone()[0]
        token = db.execute("SELECT token FROM session").fetchone()[0]
    pk('backup', archive)
    for value in (secret, token, password):
        assert value.encode() not in archive.read_bytes()
    assert request('/manage', cookie=old)[0] == 200
    assert archive.stat().st_mode & 0o777 == 0o600
    pk('allow', APP)
    pk('admin', 'revoke', EMAIL, APP)
    pk('admin', 'reset', EMAIL, data=new.encode())
    _, active = request('/login', new)
    assert active
    pk('backup', archive, ok=False)
    pk('restore', archive, ok=False)
    pk('restore', archive, '--confirm', 'iam.other.test', ok=False)
    damaged = root / 'damaged.pk'
    damaged.write_bytes(archive.read_bytes()[:-1])
    pk('restore', damaged, '--confirm', HOST, ok=False)
    # A backup from another origin must fail even with a valid checksum.
    _, body = archive.read_bytes().split(b'\n', 1)
    assert HOST.encode() in body
    body = body.replace(HOST.encode(), b'iam.alt.test')
    damaged.write_bytes(b'PK-IAM-1 ' + hashlib.sha256(body).hexdigest().encode() + b'\n' + body)
    pk('restore', damaged, '--confirm', HOST, ok=False)
    pk('protect', 'new.lab.test')
    pk('restore', archive, '--confirm', HOST, ok=False)
    assert request('/manage', cookie=active)[0] == 200
    assert not list(root.glob('pre-restore-*'))
    pk('allow', 'new.lab.test')
    with sqlite3.connect(env['PK_DATABASE']) as db:
        # Force failure after deletion to exercise transaction rollback.
        db.execute("CREATE TRIGGER reject BEFORE INSERT ON user BEGIN SELECT RAISE(ABORT,'test'); END")
        pk('restore', archive, '--confirm', HOST, ok=False)
        assert request('/manage', cookie=active)[0] == 200
        db.execute('DROP TRIGGER reject')
        pk('restore', archive, '--confirm', HOST)
        assert db.execute('SELECT service FROM grants').fetchall() == [(APP,)]
        assert db.execute('PRAGMA integrity_check').fetchone() == ('ok',)
    assert len(list(root.glob('pre-restore-*.pk'))) == 2
    for rescue in root.glob('pre-restore-*.pk'):
        assert secret.encode() not in rescue.read_bytes()
    assert request('/manage', cookie=old)[0] == 401
    assert request('/manage', cookie=active)[0] == 401
    assert not request('/login', new)[1]
    assert request('/login', password)[1]
    assert json.loads(pk('apps')) == [dict(service=APP, host=APP, name='Reports',
                                            mode='protected', visible=True)]
    print('Interactive init, backup, rollback and live IAM restore passed')


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    (root / 'uc').write_text(UC)
    (root / 'uc').chmod(0o700)
    env = dict(os.environ, PATH=tmp + os.pathsep + os.environ['PATH'], TEST_IAM=str(IAM),
               PK_DATABASE=str(root / 'iam.sqlite'), ORIGIN='https://' + HOST)
    server = """
      import { handler } from './build/handler.js';
      import { createServer } from 'node:http';
      const s=createServer(handler);
      s.listen(0,'127.0.0.1',()=>console.log(s.address().port));
    """
    with subprocess.Popen(['node', '--input-type=module', '-e', server], env=env,
                          cwd=IAM, stdout=subprocess.PIPE) as app:
        try:
            env['TEST_PORT'] = str(int(app.stdout.readline()))
            exercise(root, env)
        finally:
            app.terminate()
